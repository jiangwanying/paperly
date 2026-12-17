package editor

import (
	"math"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"

	"paperly/internal/doc"
)

// FocusMode and TypewriterMode belong to the document's window.
func (e *Editor) FocusMode() bool { return e.focusMode }

func (e *Editor) ToggleFocusMode() {
	e.focusMode = !e.focusMode
	e.redrawWritingMode()
}

func (e *Editor) TypewriterMode() bool { return e.typewriterMode }

func (e *Editor) ToggleTypewriterMode() {
	e.typewriterMode = !e.typewriterMode
	e.followedCaret = caretPosition{}
	e.redrawWritingMode()
}

type caretPosition struct {
	valid           bool
	block, row, col int
	head            int
	width, height   float32
}

// followCaret scrolls on movement or edits. Keeping the last caret position
// lets the reader scroll away and return to writing without fighting the page.
func (e *Editor) followCaret(c *ui.Context, field ui.Element, row, col, head int, text string) {
	if !e.typewriterMode || !field.Focused() {
		return
	}
	fieldBox := field.Bounds()
	viewport := e.scroll.Bounds(c)
	if fieldBox.W <= 0 || fieldBox.H <= 0 || viewport.H <= 0 {
		return
	}
	pos := caretPosition{
		valid: true, block: e.active, row: row, col: col, head: head,
		width: fieldBox.W, height: viewport.H,
	}
	if pos == e.followedCaret {
		return
	}
	e.followedCaret = pos
	center := fieldBox.Y + fieldBox.H/2
	if col < 0 {
		t := c.Theme()
		layout := ui.ShapeText(text, ui.Font{Size: t.FontSize, Family: t.Font}, fieldBox.W)
		units := 0
		for _, ch := range text[:doc.ByteOffset(text, head)] {
			units += utf16.RuneLen(ch)
		}
		caret := layout.CaretAt(ui.TextCaretPosition{Index: units, Affinity: ui.TextDownstream})
		center = fieldBox.Y + min(caret.Y+caret.H/2, fieldBox.H)
	}
	target := max(0, e.scroll.Y+center-(viewport.Y+viewport.H/2))
	if math.Abs(float64(target-e.scroll.Y)) > 1 {
		e.scroll.Y = target
		c.After(0)
	}
}

func (e *Editor) editLineLimit() int {
	if e.typewriterMode {
		return 0 // The page scrolls the caret, including in long blocks.
	}
	return 40
}

// A native menu action can change a writing mode between frames.
func (e *Editor) redrawWritingMode() {
	if e.win != nil {
		e.win.Invalidate()
	}
}
