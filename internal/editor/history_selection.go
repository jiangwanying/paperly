package editor

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"paperly/internal/doc"
)

type savedInputSelection struct {
	anchor, head int
	active, item int
	source       bool
	revision     uint64
}

type savedPageSelection struct {
	rangeAt      pageRange
	anchor, head pagePoint
	parts        []ui.SelectedText
	first, last  int
	whole        bool
	pointer      pagePointer
	scrollY      float32
}

func (e *Editor) savedInput() *savedInputSelection {
	if !e.source && (!e.editing() || e.tbl.on) {
		return nil
	}
	return &savedInputSelection{
		anchor: e.inputAnchor, head: e.inputHead,
		active: e.active, item: e.itemLine, source: e.source, revision: e.doc.Revision(),
	}
}

// Remember the position before an input changes the widget's buffer. Its
// OnChange runs when the widget already mirrors the new caret.
func (e *Editor) observeHistoryInput(ev ui.InputEvent) {
	change := false
	switch ev.Kind {
	case ui.InputText:
		change = ev.Text != ""
	case ui.InputCommand:
		change = ev.Text == "paste" || ev.Text == "pasteAndMatchStyle" || ev.Text == "cut" || ev.Text == "delete"
	case ui.InputKeyDown:
		switch ev.Key {
		case ui.KeyBackspace, ui.KeyDelete, ui.KeyEnter, ui.KeyTab:
			change = true
		case ui.KeyV, ui.KeyX:
			change = ev.Mods&(ui.Cmd|ui.Ctrl) != 0 && ev.Mods&ui.Alt == 0
		case ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown, ui.KeyHome, ui.KeyEnd, ui.KeyEscape:
			e.inputHistory = nil
		}
	case ui.InputPointerDown:
		e.inputHistory = nil
	}
	if change && e.inputHistory == nil {
		e.inputHistory = e.savedInput()
	}
}

func (e *Editor) savedPage() *savedPageSelection {
	s := &e.pageEdit
	if s.rangeAt == nil || s.rangeAt.revision != e.doc.Revision() || (!s.proxy && !s.whole) {
		return nil
	}
	return &savedPageSelection{
		rangeAt: *s.rangeAt, anchor: s.anchor, head: s.head,
		parts: slices.Clone(s.parts), first: s.first, last: s.last, whole: s.whole,
		pointer: s.pointer, scrollY: e.scroll.Y,
	}
}

func (e *Editor) restorePage(saved *savedPageSelection) {
	s := &e.pageEdit
	r := saved.rangeAt
	r.revision = e.doc.Revision()
	s.rangeAt, s.parts = &r, slices.Clone(saved.parts)
	s.anchor, s.head = saved.anchor, saved.head
	s.first, s.last = saved.first, saved.last
	s.whole, s.proxy, s.focusProxy = saved.whole, true, true
	s.pointer = saved.pointer
	s.pointer.held, s.pointer.click = false, false
	e.pageSel = max(1, len(s.parts))
	e.scroll.Y, e.scrollTo = saved.scrollY, -1
}

// Record a caret set by a command before the next field is built.
func (e *Editor) rememberEditCaret() {
	at := e.caret
	if e.itemLine >= 0 {
		at = e.itemCaret
	}
	e.inputAnchor, e.inputHead = max(at, 0), max(at, 0)
}

func (e *Editor) restoreInput(s *savedInputSelection) {
	if !e.editing() || e.tbl.on {
		return
	}
	if s == nil || s.source || s.active != e.active {
		e.caret = doc.RuneLen(e.draft)
		e.refocusItem()
		e.rememberEditCaret()
		return
	}
	base, text := 0, e.draft
	if s.item >= 0 && e.itemLine >= 0 {
		lines := linesOf(e.draft)
		e.itemLine = min(s.item, len(lines)-1)
		e.lineDraft = lines[e.itemLine]
		base, text = e.lineStartRune(e.itemLine), e.lineDraft
	}
	a, b := min(max(0, s.anchor), doc.RuneLen(text)), min(max(0, s.head), doc.RuneLen(text))
	e.caret, e.itemCaret = -1, -1
	e.inputAnchor, e.inputHead = a, b
	e.selA, e.selB = min(a, b), max(a, b)
	e.selectionAfter = &textSelection{a + base, b + base}
	if e.active >= 0 {
		if top, ok := e.tops[e.active]; !ok || top < e.scroll.Y || top > e.scroll.Y+e.pageH {
			e.scrollTo = e.active
		}
	}
}
