package editor

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"paperly/internal/doc"
	"paperly/locales"
)

type imageDestination struct {
	dir, folder, relative string
	absolute              bool
}

func (e *Editor) imageDestination() imageDestination {
	dir := e.docDir()
	d := imageDestination{dir: dir, folder: dir, absolute: e.sh.ImagePath == "absolute"}
	if e.sh.ImageDir != "same" {
		d.relative = "assets"
		d.folder = filepath.Join(dir, d.relative)
	}
	return d
}

// save opens a new name exclusively, so concurrent imports never overwrite
// each other or an existing file. Only a complete copy is returned.
func (d imageDestination) save(name string, data io.Reader) (path, markdown string, err error) {
	if d.dir == "" {
		return "", "", errors.New(locales.NeedSavedDoc())
	}
	if err := os.MkdirAll(d.folder, 0o755); err != nil {
		return "", "", err
	}
	name = filepath.Base(name)
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	candidate := name
	for i := 1; ; i++ {
		path = filepath.Join(d.folder, candidate)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			candidate = fmt.Sprintf("%s-%d%s", stem, i, ext)
			continue
		}
		if err != nil {
			return "", "", err
		}
		_, err = io.Copy(f, data)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			_ = os.Remove(path)
			return "", "", err
		}
		addr := filepath.ToSlash(filepath.Join(d.relative, candidate))
		if d.absolute {
			addr = filepath.ToSlash(path)
		}
		alt := strings.TrimSuffix(candidate, ext)
		alt = strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "\r", " ", "\n", " ").Replace(alt)
		return path, fmt.Sprintf("![%s](%s)", alt, mdImagePath(addr)), nil
	}
}

type importedImages struct {
	paths []string
	links []string
}

func (b importedImages) removeCopies() {
	for _, path := range b.paths {
		_ = os.Remove(path)
	}
}

func copyImageFiles(dest imageDestination, paths []string) (importedImages, error) {
	var batch importedImages
	for _, src := range paths {
		name := filepath.Base(src)
		info, err := os.Stat(src)
		if err == nil && !info.Mode().IsRegular() {
			err = errors.New(locales.NotAnImage())
		}
		if err != nil {
			batch.removeCopies()
			return importedImages{}, fmt.Errorf("%s: %w", name, err)
		}
		file, err := os.Open(src)
		if err != nil {
			batch.removeCopies()
			return importedImages{}, err
		}
		path, link, err := dest.save(name, file)
		_ = file.Close()
		if err != nil {
			batch.removeCopies()
			return importedImages{}, err
		}
		batch.paths = append(batch.paths, path)
		batch.links = append(batch.links, link)
	}
	return batch, nil
}

type imageDrop struct {
	paths []string
	at    int
}

// DroppedFiles is read during construction, so defer the document change
// until after the view has finished laying out the old source.
func (e *Editor) imageDropTarget(el ui.Element, at int) {
	if e.printWidth > 0 {
		return
	}
	if el.FileDragOver() {
		el.Background(e.ui.Accent.Alpha(0.08))
	}
	if paths := el.DroppedFiles(); len(paths) > 0 {
		e.pendingImageDrop = imageDrop{append([]string(nil), paths...), at}
	}
}

func (e *Editor) applyImageDrop(c *ui.Context) {
	drop := e.pendingImageDrop
	e.pendingImageDrop = imageDrop{}
	if len(drop.paths) != 0 {
		e.importImageBlocks(drop.paths, drop.at)
		c.AnimationFrame()
	}
}

func (e *Editor) sourceImageInsertAt() int {
	at := doc.ByteOffset(e.doc.Source(), e.sourceHead)
	if b, ok := e.doc.Block(e.doc.BlockAt(at)); ok {
		return b.End
	}
	return e.doc.OffsetOfLine(e.doc.LineOf(at) + 1)
}

// importImageBlocks uses one history step and preserves the order of the
// file list. Copying files in a real window does not block the UI.
func (e *Editor) importImageBlocks(paths []string, at int) {
	images := make([]string, 0, len(paths))
	for _, path := range paths {
		if isImage(path) {
			images = append(images, path)
		}
	}
	if len(images) == 0 {
		return
	}
	e.Commit()
	before := e.doc.Source()
	dest := e.imageDestination()
	win := e.win
	apply := func(batch importedImages) bool {
		if e.doc.Source() != before || e.imageDestination() != dest {
			return false
		}
		e.endTyping()
		e.record()
		e.doc.SetSource(insertImageBatch(before, at, batch.links))
		e.endTyping()
		return true
	}
	if win == nil {
		if batch, err := copyImageFiles(dest, images); err == nil {
			apply(batch)
		}
		return
	}
	go func() {
		batch, err := copyImageFiles(dest, images)
		if err != nil {
			if !win.IsDestroyed() {
				e.imageError(err)
			}
			return
		}
		var applied, alive bool
		mygo.RunOnMain(func() {
			alive = !win.IsDestroyed()
			if alive {
				applied = apply(batch)
				if applied {
					win.Invalidate()
				}
			}
		})
		if !applied {
			batch.removeCopies()
			if alive {
				e.imageError(errors.New(locales.ImageImportChanged()))
			}
		}
	}()
}

// insertImageBatch leaves the surrounding bytes intact and uses the
// document's line ending for the new image paragraphs.
func insertImageBatch(src string, at int, links []string) string {
	nl := "\n"
	if i := strings.IndexAny(src, "\r\n"); i >= 0 && src[i] == '\r' {
		nl = "\r"
		if i+1 < len(src) && src[i+1] == '\n' {
			nl = "\r\n"
		}
	}
	at = min(max(0, at), len(src))
	if at > 0 && at < len(src) && src[at-1] == '\r' && src[at] == '\n' {
		at++
	}
	left, right := src[:at], src[at:]
	if left != "" && !strings.HasSuffix(left, nl+nl) {
		if !strings.HasSuffix(left, nl) {
			left += nl
		}
		left += nl
	}
	if right != "" && !strings.HasPrefix(right, nl+nl) {
		if !strings.HasPrefix(right, nl) {
			right = nl + right
		}
		right = nl + right
	}
	return left + strings.Join(links, nl+nl) + right
}
