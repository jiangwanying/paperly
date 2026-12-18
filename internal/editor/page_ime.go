package editor

import (
	"cmp"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"paperly/internal/doc"
)

// pagePoint is a position in the displayed text of a top-level block.
type pagePoint struct {
	block, runeAt int
}

func (p pagePoint) before(q pagePoint) bool {
	return p.block < q.block || p.block == q.block && p.runeAt < q.runeAt
}

func (s *pageEditing) capturePageEndpoints() {
	a, z := s.parts[0], s.parts[len(s.parts)-1]
	first, last := pagePoint{s.first, a.Start}, pagePoint{s.last, z.End}
	p := s.pointer
	reversed := p.up >= 0 && p.down >= 0 && p.up < p.down
	if p.extend && p.extendAnchor >= 0 && p.up >= 0 && p.extendAnchor != p.up {
		reversed = p.up < p.extendAnchor
	} else if p.extend && s.keyDirection != 0 {
		reversed = s.keyDirection < 0
	} else if p.down >= 0 && p.down == p.up && s.first == s.last {
		reversed = p.releaseY < p.y-4 || p.releaseY < p.y+4 && p.releaseX < p.x
	}
	s.anchor, s.head = first, last
	if reversed {
		s.anchor, s.head = last, first
	}
}

// bindPageInput puts the IME's candidate window near the end of the
// selection. The proxy never owns the text: only a commit writes Markdown.
func (e *Editor) bindPageInput(page ui.Element) {
	s := &e.pageEdit
	page.Focusable().TextCaret(e.pageInputCaret(page.Bounds())).HandleInput(e.handlePageInput)
	if s.focusProxy {
		s.focusProxy = false
		page.Focus(ui.FocusOptions{PreventScroll: true})
	}
}

func (e *Editor) pageInputCaret(bounds ui.Rect) ui.Rect {
	s := &e.pageEdit
	x, y := s.pointer.releaseX, s.pointer.releaseY
	// Keyboard movement and history restores may move the end offscreen.
	// Use its visible block edge when there is no fresh pointer position.
	if x <= 0 || y <= 0 || s.whole {
		x, y = 28, max(8, e.scroll.Y+8)
		if top, ok := e.tops[s.head.block]; !s.whole && ok {
			y = max(8, top-e.scroll.Y-bounds.Y)
		}
	}
	y = max(e.scroll.Y+4, min(y, e.scroll.Y+max(24, e.pageH)-24))
	return ui.Rect{X: x, Y: y - e.sh.Size/2, W: 1, H: e.sh.Size}
}

func (e *Editor) showPageComposition(c *ui.Context, bounds ui.Rect) {
	text := e.pageEdit.composing
	if text == "" {
		return
	}
	t := c.Theme()
	caret := e.pageInputCaret(bounds)
	font := e.sh.Size * 0.9
	width, _ := ui.ShapeText(text, ui.Font{Size: font}, 0).Size()
	x := min(caret.X, max(8, bounds.W-width-24))
	y := max(e.scroll.Y+3, caret.Y-font-13)
	ui.Row(c.Key("page-composition")).Absolute().Left(x).Top(y).Unselectable().
		MaxWidthPercent(90).Padding(3, 7).Border(1, t.Accent).Radius(4).Background(t.Background).
		Children(func() { ui.Text(c, text).FontSize(font).TextColor(t.Text).MaxLines(1).Ellipsis("…") })
}

func (e *Editor) pageSelectionSpan(i int) (doc.Span, bool) {
	s := &e.pageEdit
	if !s.proxy || s.whole || s.rangeAt == nil || s.rangeAt.revision != e.doc.Revision() {
		return doc.Span{}, false
	}
	b, ok := e.doc.Block(i)
	if !ok {
		return doc.Span{}, false
	}
	r := doc.Span{Start: max(b.Start, s.rangeAt.span.Start), End: min(b.End, s.rangeAt.span.End)}
	return r, r.Start < r.End
}

func (e *Editor) pageSegment(block int) *mdSeg {
	segs := e.sourceSegments()
	i, found := slices.BinarySearchFunc(segs, block, func(seg mdSeg, i int) int {
		return cmp.Compare(seg.block, i)
	})
	for found && i < len(segs) && segs[i].block == block {
		if segs[i].top {
			return &segs[i]
		}
		i++
	}
	return nil
}

func (e *Editor) movePageHead(key ui.Key) {
	s := &e.pageEdit
	if s.rangeAt == nil || s.rangeAt.revision != e.doc.Revision() {
		return
	}
	seg := e.pageSegment(s.head.block)
	if seg == nil {
		return
	}
	head := s.head
	count := doc.RuneLen(seg.text)
	direction := 0
	font := ui.Font{Size: e.sh.Size}
	width := max(80, e.measure())
	layout := ui.ShapeText(seg.text, font, width)
	utf16 := ui.UTF16Len(seg.text[:doc.ByteOffset(seg.text, head.runeAt)])
	runeAt := func(text string, offset int) int {
		return doc.RuneOffset(text, ui.UTF16ByteOffset(text, offset))
	}
	switch key {
	case ui.KeyLeft:
		if head.runeAt == 0 {
			direction = -1
		} else {
			head.runeAt = runeAt(seg.text, layout.PreviousBoundary(utf16))
		}
	case ui.KeyRight:
		if head.runeAt == count {
			direction = 1
		} else {
			head.runeAt = runeAt(seg.text, layout.NextBoundary(utf16))
		}
	case ui.KeyUp, ui.KeyDown:
		r := layout.Caret(utf16)
		y := r.Y - r.H/2
		step := -1
		if key == ui.KeyDown {
			y, step = r.Y+r.H*1.5, 1
		}
		_, h := layout.Size()
		if y < 0 || y >= h {
			direction = step
		} else {
			head.runeAt = runeAt(seg.text, layout.IndexAt(ui.Point{X: r.X, Y: y}))
		}
	case ui.KeyHome:
		head.runeAt = 0
	case ui.KeyEnd:
		head.runeAt = count
	}
	if direction != 0 {
		next := e.pageSegment(head.block + direction)
		if next == nil {
			return
		}
		head.block = next.block
		if key == ui.KeyLeft {
			head.runeAt = doc.RuneLen(next.text)
		} else if key == ui.KeyRight {
			head.runeAt = 0
		} else {
			nextLayout := ui.ShapeText(next.text, font, width)
			_, h := nextLayout.Size()
			y := float32(1)
			if direction < 0 {
				y = max(0, h-1)
			}
			head.runeAt = runeAt(next.text, nextLayout.IndexAt(ui.Point{X: layout.Caret(utf16).X, Y: y}))
		}
	}
	e.applyPageHead(head)
}

func (e *Editor) applyPageHead(head pagePoint) {
	s := &e.pageEdit
	if head == s.head {
		return
	}
	first, last := s.anchor, head
	if last.before(first) {
		first, last = last, first
	}
	a, z := e.pageSegment(first.block), e.pageSegment(last.block)
	if a == nil || z == nil {
		return
	}
	if first == last {
		offset := a.at[min(first.runeAt, len(a.at)-1)]
		e.collapsePageRange(offset)
		return
	}
	span := e.planPageRange(*a, first.runeAt, *z, last.runeAt)
	if span == nil {
		return
	}
	s.rangeAt, s.head = span, head
	s.first, s.last = first.block, last.block
	s.pointer.releaseX, s.pointer.releaseY = 0, 0
	s.parts = e.partsForPageRange(first, last)
	e.pageSel = len(s.parts)
	y, ok := e.tops[head.block]
	if !ok || y < e.scroll.Y || y+e.sh.Size > e.scroll.Y+e.pageH {
		e.scrollTo = head.block
	}
}

func (e *Editor) partsForPageRange(first, last pagePoint) []ui.SelectedText {
	var parts []ui.SelectedText
	for i := first.block; i <= last.block; i++ {
		if seg := e.pageSegment(i); seg != nil {
			part := ui.SelectedText{Text: seg.text, End: doc.RuneLen(seg.text)}
			if i == first.block {
				part.Start = first.runeAt
			}
			if i == last.block {
				part.End = last.runeAt
			}
			parts = append(parts, part)
		} else if b, ok := e.doc.Block(i); ok {
			text := strings.TrimRight(e.doc.Source()[b.Start:b.End], "\r\n")
			parts = append(parts, ui.SelectedText{Text: text, End: doc.RuneLen(text)})
		}
	}
	return parts
}
