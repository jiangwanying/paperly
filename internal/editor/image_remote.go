package editor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

const (
	remoteBytes  = 16 << 20
	remotePixels = 24 << 20
)

var remoteImageSlots = make(chan struct{}, 4)

var remoteImageHTTP = &http.Client{
	Timeout: 8 * time.Second,
	CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if !remoteImageURL(r.URL.String()) || len(via) >= 5 {
			return errors.New("unsupported image redirect")
		}
		return nil
	},
}

func remoteImageURL(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.Hostname() != "" && u.User == nil &&
		(strings.EqualFold(u.Scheme, "https") || strings.EqualFold(u.Scheme, "http"))
}

func fetchRemoteImage(client *http.Client, address string) (ui.ImageSource, error) {
	if !remoteImageURL(address) {
		return nil, errors.New("unsupported image address")
	}
	req, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "image/*")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	if res.ContentLength > remoteBytes {
		return nil, errors.New("image response too large")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, remoteBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > remoteBytes {
		return nil, errors.New("image response too large")
	}

	if config, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		if config.Width <= 0 || config.Height <= 0 || config.Width > remotePixels/config.Height {
			return nil, errors.New("image dimensions too large")
		}
		return ui.DecodeBitmapScaled(data, 1600)
	}
	svg, err := ui.ParseSVG(data)
	if err == nil {
		w, h := svg.Size()
		if w > 0 && h > 0 && w <= remotePixels/h {
			return svg, nil
		}
	}
	return nil, errors.New("unsupported image format or dimensions")
}

type remoteImageResult struct {
	done   chan struct{}
	src    ui.ImageSource
	err    error
	notify func()
	used   uint64
}

// remoteImageCache shares responses between standalone, inline and exported
// images. Only completed entries are evicted, in order of last use.
type remoteImageCache struct {
	mu    sync.Mutex
	items map[string]*remoteImageResult
	next  uint64
}

func (c *remoteImageCache) request(address string, notify func()) *remoteImageResult {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.next++
	if e := c.items[address]; e != nil {
		e.used = c.next
		if notify != nil {
			select {
			case <-e.done:
			default:
				e.notify = notify
			}
		}
		return e
	}
	if len(c.items) >= 24 {
		var oldest string
		for key, item := range c.items {
			select {
			case <-item.done:
				if oldest == "" || item.used < c.items[oldest].used {
					oldest = key
				}
			default:
			}
		}
		if oldest == "" {
			return nil
		}
		delete(c.items, oldest)
	}
	if c.items == nil {
		c.items = make(map[string]*remoteImageResult)
	}
	e := &remoteImageResult{done: make(chan struct{}), notify: notify, used: c.next}
	c.items[address] = e
	go func() {
		remoteImageSlots <- struct{}{}
		src, err := fetchRemoteImage(remoteImageHTTP, address)
		<-remoteImageSlots
		c.mu.Lock()
		e.src, e.err = src, err
		redraw := e.notify
		e.notify = nil
		close(e.done)
		c.mu.Unlock()
		if redraw != nil {
			redraw()
		}
	}()
	return e
}

func (c *remoteImageCache) load(address string) (ui.ImageSource, error) {
	item := c.request(address, nil)
	if item == nil {
		return nil, errors.New("too many pending images")
	}
	<-item.done
	return item.src, item.err
}

func (e *Editor) imageForView(c *ui.Context, address string) ui.ImageSource {
	if !remoteImageURL(address) {
		return e.zoomSource(address)
	}
	if e.printWidth > 0 {
		return e.printImages[address]
	}
	item := e.remoteImages.request(address, c.Services().Invalidate)
	if item != nil {
		select {
		case <-item.done:
			return item.src
		default:
		}
	}
	return nil
}

// LoadExportImages resolves the document's network images on a worker
// before the PDF layout runs. A slow or failed server leaves the alt text.
func (e *Editor) LoadExportImages(source string) map[string]ui.ImageSource {
	d := parser.Parse(source)
	requests := make(map[string]*remoteImageResult)
	for i := 1; i < d.Len() && len(requests) < 24; i++ {
		switch d.Block(i).Kind {
		case parser.Paragraph, parser.Heading, parser.TableCell:
			for _, in := range d.Inlines(i) {
				if in.Kind != parser.Image || !remoteImageURL(in.Dest) || len(requests) >= 24 {
					continue
				}
				if _, seen := requests[in.Dest]; !seen {
					requests[in.Dest] = e.remoteImages.request(in.Dest, nil)
				}
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	images := make(map[string]ui.ImageSource)
	for address, item := range requests {
		if item == nil {
			continue
		}
		select {
		case <-item.done:
		case <-ctx.Done():
		}
		select {
		case <-item.done:
			if item.src != nil {
				images[address] = item.src
			}
		default:
		}
	}
	return images
}
