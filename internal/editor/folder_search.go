package editor

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"paperly/internal/doc"
	"paperly/locales"
)

const (
	searchFileLimit = 40
	searchLineLimit = 3
	searchLinePage  = 20
	searchMaxBytes  = 1 << 20
	folderDepth     = 6
)

type searchLine struct {
	no      int
	text    string
	matches [][]int // byte offsets in the displayed text
}

type searchHit struct {
	path, name string
	lines      []searchLine
	moreLines  bool
}

type searchPage struct {
	hits []searchHit
	more bool
	err  bool
}

type folderSearch struct {
	dir, query string
	ctx        context.Context
	cancel     context.CancelFunc
	pages      <-chan searchPage
	next       chan struct{}
	hits       []searchHit
	busy, more bool
	failed     bool

	lineJobs map[string]<-chan linePage
}

type linePage struct {
	lines []searchLine
	more  bool
}

func markdownName(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

// walkMarkdown visits regular Markdown files in stable order. Directory
// symlinks and special files stay out of background scans.
func walkMarkdown(ctx context.Context, root string, visit func(string) error) error {
	return fs.WalkDir(os.DirFS(root), ".", func(path string, ent fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if path == "." {
				return err
			}
			return nil
		}
		if path == "." {
			if !ent.IsDir() {
				return &fs.PathError{Op: "read folder", Path: root, Err: fs.ErrInvalid}
			}
			return nil
		}
		name := ent.Name()
		if ent.IsDir() {
			if strings.HasPrefix(name, ".") || strings.Count(path, "/") >= folderDepth {
				return fs.SkipDir
			}
			return nil
		}
		if ent.Type().IsRegular() && !strings.HasPrefix(name, ".") && markdownName(name) {
			return visit(filepath.Join(root, filepath.FromSlash(path)))
		}
		return nil
	})
}

func searchFile(ctx context.Context, path string, pattern *regexp.Regexp, after, limit int) (linePage, bool) {
	f, err := os.Open(path)
	if err != nil {
		return linePage{}, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return linePage{}, false
	}
	if info.Size() >= searchMaxBytes {
		return linePage{}, true
	}
	raw, err := io.ReadAll(io.LimitReader(f, searchMaxBytes))
	if err != nil || bytes.IndexByte(raw[:min(len(raw), 4096)], 0) >= 0 {
		return linePage{}, false
	}
	if len(raw) >= searchMaxBytes {
		return linePage{}, true
	}
	page := linePage{}
	no := 0
	for line := range strings.SplitSeq(string(raw), "\n") {
		no++
		if ctx.Err() != nil {
			return linePage{}, false
		}
		if no <= after {
			continue
		}
		line = strings.TrimSpace(line)
		m := pattern.FindStringIndex(line)
		if m == nil {
			continue
		}
		if len(page.lines) == limit {
			page.more = true
			break
		}
		// Keep a long line readable while ensuring the first match is visible.
		prefix := ""
		if m[0] > 48 {
			start := m[0] - 32
			for !utf8.RuneStart(line[start]) {
				start++
			}
			prefix, line = "…", line[start:]
		}
		if len(line) > 240 {
			end := 240
			for !utf8.RuneStart(line[end]) {
				end--
			}
			line = line[:end] + "…"
		}
		line = prefix + line
		page.lines = append(page.lines, searchLine{no: no, text: line, matches: pattern.FindAllStringIndex(line, -1)})
	}
	return page, true
}

func (s *folderSearch) reset() {
	if s.cancel != nil {
		s.cancel()
		*s = folderSearch{}
	}
}

func (s *folderSearch) start(dir, query string, svc ui.Services) {
	s.reset()
	ctx, cancel := context.WithCancel(context.Background())
	pages, next := make(chan searchPage, 1), make(chan struct{}, 1)
	*s = folderSearch{dir: dir, query: query, ctx: ctx, cancel: cancel, pages: pages, next: next, busy: true}
	go scanSearchPages(ctx, dir, query, svc, pages, next)
}

func scanSearchPages(ctx context.Context, dir, query string, svc ui.Services, pages chan<- searchPage, next <-chan struct{}) {
	timer := time.NewTimer(180 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return
	case <-timer.C:
	}
	pattern := doc.SearchPattern(query, false)
	if pattern == nil {
		pages <- searchPage{}
		svc.Invalidate()
		return
	}
	send := func(page searchPage) bool {
		select {
		case pages <- page:
			svc.Invalidate()
			return true
		case <-ctx.Done():
			return false
		}
	}
	var hits []searchHit
	err := walkMarkdown(ctx, dir, func(path string) error {
		lines, valid := searchFile(ctx, path, pattern, 0, searchLineLimit)
		name := filepath.Base(path)
		if !valid || (len(lines.lines) == 0 && !pattern.MatchString(name)) {
			return nil
		}
		if len(hits) == searchFileLimit {
			if !send(searchPage{hits: hits, more: true}) {
				return ctx.Err()
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-next:
				hits = nil
			}
		}
		hits = append(hits, searchHit{path: path, name: name, lines: lines.lines, moreLines: lines.more})
		return nil
	})
	if ctx.Err() == nil {
		send(searchPage{hits: hits, err: err != nil})
	}
}

func (s *folderSearch) receive() {
	select {
	case page := <-s.pages:
		s.hits = append(s.hits, page.hits...)
		s.more, s.busy, s.failed = page.more, false, page.err
	default:
	}
	for i := range s.hits {
		hit := &s.hits[i]
		select {
		case page := <-s.lineJobs[hit.path]:
			hit.lines = append(hit.lines, page.lines...)
			hit.moreLines = page.more
			delete(s.lineJobs, hit.path)
		default:
		}
	}
}

func (s *folderSearch) moreLines(path string, after int, svc ui.Services) {
	if s.lineJobs[path] != nil {
		return
	}
	if s.lineJobs == nil {
		s.lineJobs = make(map[string]<-chan linePage)
	}
	ch := make(chan linePage, 1)
	s.lineJobs[path] = ch
	ctx, query := s.ctx, s.query
	go func() {
		page, _ := searchFile(ctx, path, doc.SearchPattern(query, false), after, searchLinePage)
		ch <- page
		if ctx.Err() == nil {
			svc.Invalidate()
		}
	}()
}

func (e *Editor) searchResults(c *ui.Context, t *ui.Theme) {
	dir, query := e.folder(), strings.TrimSpace(e.filter)
	if dir == "" {
		e.search.reset()
		ui.Text(c, locales.SideFolderHint()).FontSize(e.sideSize(-3)).TextColor(t.TextMuted).Padding(6, 18)
		return
	}
	s := &e.search
	svc := c.Services()
	if s.dir != dir || s.query != query {
		s.start(dir, query, svc)
	}
	s.receive()
	summary := locales.SearchFilesN(len(s.hits))
	switch {
	case len(s.hits) == 0 && s.busy:
		summary = locales.Searching()
	case s.failed:
		summary = locales.SearchUnavailable()
	case len(s.hits) == 0:
		summary = locales.SearchNone()
	}
	ui.Text(c, summary).FontSize(e.sideSize(-3)).TextColor(t.TextMuted).Padding(4, 18)
	for _, hit := range s.hits {
		c.Key(hit.path)
		ui.Column(c).Children(func() {
			head := ui.ButtonBase(c).AlignSelf(ui.Stretch).Justify(ui.Start).Padding(4, 18).OnClick(func() {
				if e.sh.Open != nil {
					e.sh.Open(e.win, hit.path)
				}
			})
			if head.Hovered() {
				head.Background(t.SurfaceHover)
			}
			head.Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, hit.name).MaxLines(1).Ellipsis("…").FontSize(e.sideSize(0)).Bold()
					if group := relativeFolder(dir, hit.path); group != "" {
						ui.Text(c, group).MaxLines(1).Ellipsis("…").FontSize(e.sideSize(-3)).TextColor(t.TextMuted)
					}
				})
			})
			for _, line := range hit.lines {
				row := ui.ButtonBase(c.Key(line.no)).AlignSelf(ui.Stretch).Justify(ui.Start).Padding(3, 18).OnClick(func() {
					if e.sh.OpenAt != nil {
						e.sh.OpenAt(e.win, hit.path, line.no)
					}
				})
				if row.Hovered() {
					row.Background(t.SurfaceHover)
				}
				row.Children(func() {
					ui.Row(c).Grow(1).MinWidth(0).Clip().AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Text(c, fmt.Sprint(line.no)).FontSize(e.sideSize(-2)).TextColor(t.TextMuted)
						e.searchLineText(c, t, line)
					})
				})
			}
			if hit.moreLines {
				e.searchMoreButton(c, t, locales.SearchMoreLines(), s.lineJobs[hit.path] != nil, func() {
					s.moreLines(hit.path, hit.lines[len(hit.lines)-1].no, svc)
				})
			}
		})
	}
	if s.more {
		e.searchMoreButton(c, t, locales.SearchMoreFiles(), s.busy, func() {
			if !s.busy {
				s.busy = true
				s.next <- struct{}{}
			}
		})
	}
}

func (e *Editor) searchMoreButton(c *ui.Context, t *ui.Theme, title string, busy bool, fn func()) {
	if busy {
		title = locales.Searching()
	}
	ui.Button(c, title).FontSize(e.sideSize(-2)).Margin(4, 18).AlignSelf(ui.Start).Disabled(busy).OnClick(fn)
}

func (e *Editor) searchLineText(c *ui.Context, t *ui.Theme, line searchLine) {
	ui.Row(c).Shrink(0).AlignItems(ui.Center).Children(func() {
		at := 0
		for _, m := range line.matches {
			if m[0] > at {
				ui.Text(c, line.text[at:m[0]]).FontSize(e.sideSize(-2)).TextColor(t.TextMuted)
			}
			ui.Text(c, line.text[m[0]:m[1]]).FontSize(e.sideSize(-2)).TextColor(t.Text).Bold()
			at = m[1]
		}
		if at < len(line.text) {
			ui.Text(c, line.text[at:]).FontSize(e.sideSize(-2)).TextColor(t.TextMuted)
		}
	})
}
