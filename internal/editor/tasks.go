package editor

import (
	"regexp"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"

	"paperly/internal/doc"
)

var taskMarker = regexp.MustCompile(`^[ \t]*(?:(?:>|[-+*][ \t]|[0-9]{1,9}[.)][ \t])[ \t]*)+\[([ xX])\][ \t]`)

type taskChange struct {
	revision uint64
	offset   int
	checked  bool
}

// taskView receives line numbers within the Markdown slice passed to MyGo.
// Map them to the untouched source so display-only markup cannot shift the edit.
func (e *Editor) taskView(c *ui.Context, rendered, original string, start int) {
	if e.printWidth == 0 && !e.selecting(c) {
		revision := e.doc.Revision()
		// MyGo reads OnTask during View. Keep the shared Options and its
		// image cache in place, and bind this callback only for this slice.
		e.md.OnTask = func(line int, checked bool) {
			if offset := taskOffset(original, line); offset >= 0 {
				e.taskEdit = &taskChange{revision, start + offset, checked}
			}
		}
		defer func() { e.md.OnTask = nil }()
	}
	e.markdownSlice(c, rendered, start)
}

func (e *Editor) markdownSlice(c *ui.Context, rendered string, start int) {
	previous := e.mermaidBase
	e.mermaidBase = start
	defer func() { e.mermaidBase = previous }()
	extensions := e.md.Extensions
	if b, ok := e.doc.Block(0); ok && b.Start == start && b.Kind == parser.Frontmatter {
		e.md.Extensions |= parser.ExtFrontmatter
		defer func() { e.md.Extensions = extensions }()
	}
	markdown.View(c, rendered, &e.md)
}

func taskOffset(src string, line int) int {
	at := 0
	for range line - 1 {
		next := strings.IndexAny(src[at:], "\r\n")
		if next < 0 {
			return -1
		}
		at += next + 1
		if src[at-1] == '\r' && at < len(src) && src[at] == '\n' {
			at++
		}
	}
	end := strings.IndexAny(src[at:], "\r\n")
	if end < 0 {
		end = len(src) - at
	}
	match := taskMarker.FindStringSubmatchIndex(src[at : at+end])
	if match == nil {
		return -1
	}
	return at + match[2]
}

// MyGo reports a task click while building the view. Apply it after the
// entire editor has drawn from the old revision.
func (e *Editor) applyTask(c *ui.Context) {
	edit := e.taskEdit
	e.taskEdit = nil
	if edit == nil || edit.revision != e.doc.Revision() {
		return
	}
	e.Commit()
	if edit.revision != e.doc.Revision() {
		return
	}
	checked := " "
	if edit.checked {
		checked = "x"
	}
	e.record()
	e.doc.Replace(doc.Span{Start: edit.offset, End: edit.offset + 1}, checked)
	e.endTyping()
	c.After(0)
}
