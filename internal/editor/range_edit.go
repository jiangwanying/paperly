package editor

import (
	"html"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"paperly/internal/doc"
	"paperly/locales"
)

// pageRange refers to one document revision. A source change invalidates it
// before any delayed keyboard or menu action can use the offsets.
type pageRange struct {
	span                doc.Span
	before, after       string
	copyOpen, copyClose string
	linkSuffix          doc.Span
	linkReplacement     string
	revision            uint64
}

type pagePointer struct {
	down, up           int // top-level block numbers, or -1 in the margins
	x, y               float32
	releaseX, releaseY float32
	click              bool
	clearsSelection    bool
	extend             bool
	extendAnchor       int
	held               bool
}

type pageEditing struct {
	key             uint64
	pointer         pagePointer
	parts           []ui.SelectedText
	firstID         uint64
	lastID          uint64
	first           int
	last            int
	whole           bool
	proxy           bool
	focusProxy      bool
	anchor, head    pagePoint
	keyDirection    int
	composing       string
	rangeAt         *pageRange
	contextBlock    int
	hasContextBlock bool
}

// observePage tracks the gesture even when a child owns the pointer. The
// block's observer supplies its index after this observer has run.
func (e *Editor) observePage(ev ui.InputEvent) {
	p := &e.pageEdit.pointer
	if ev.Kind == ui.InputPointerDown || ev.Kind == ui.InputKeyDown &&
		(ev.Key == ui.KeyContextMenu || ev.Key == ui.KeyF10 && ev.Mods == ui.Shift) {
		e.pageEdit.hasContextBlock = false
	}
	if ev.Button == 0 {
		switch ev.Kind {
		case ui.InputPointerDown:
			anchor := -1
			if ev.Mods&ui.Shift != 0 {
				if e.pageEdit.proxy && !e.pageEdit.whole {
					anchor = e.pageEdit.anchor.block
				} else if p.down >= 0 && p.down == p.up {
					anchor = p.down
				}
			}
			*p = pagePointer{down: -1, up: -1, x: ev.X, y: ev.Y, held: true, clearsSelection: e.pageSel > 0, extend: ev.Mods&ui.Shift != 0, extendAnchor: anchor}
			if e.pageEdit.proxy {
				// Keep MyGo's selection identity through the new press.
				// That lets a fresh drag start immediately on this frame.
				e.resetPageRange()
			}
			return
		case ui.InputPointerUp:
			wasHeld := p.held
			p.held = false
			p.up = -1
			p.releaseX, p.releaseY = ev.X, ev.Y
			dx, dy := ev.X-p.x, ev.Y-p.y
			p.click = wasHeld && !ev.Canceled && ev.Clicks == 1 &&
				ev.Mods&(ui.Alt|ui.Shift|ui.Cmd|ui.Ctrl) == 0 && dx*dx+dy*dy < 16
			return
		}
	}
	if e.pageEdit.proxy {
		return // the focused proxy receives the event directly
	}
	if e.editing() || e.source {
		return
	}
	e.pageEditInput(ev)
}

func (e *Editor) observeBlock(i int, ev ui.InputEvent) {
	if ev.Button == 1 && ev.Kind == ui.InputPointerDown {
		e.pageEdit.contextBlock, e.pageEdit.hasContextBlock = i, true
	}
	if ev.Button != 0 {
		return
	}
	switch ev.Kind {
	case ui.InputPointerDown:
		e.pageEdit.pointer.down = i
	case ui.InputPointerUp:
		e.pageEdit.pointer.up = i
	}
}

func (e *Editor) clearPageRange() {
	e.resetPageRange()
	e.pageEdit.key++
}

func (e *Editor) resetPageRange() {
	e.pageSel = 0
	e.pageEdit.whole, e.pageEdit.proxy, e.pageEdit.focusProxy = false, false, false
	e.pageEdit.keyDirection = 0
	e.pageEdit.composing = ""
	e.pageEdit.parts, e.pageEdit.rangeAt = nil, nil
	e.pageEdit.firstID, e.pageEdit.lastID = 0, 0
}

// SelectDocument selects all Markdown in the current window.
func (e *Editor) SelectDocument() {
	if e.source {
		e.sourceSelection = &textSelection{0, doc.RuneLen(e.doc.Source())}
		return
	}
	e.Commit()
	e.clearPageRange()
	e.setWholeRange()
	e.pageEdit.proxy, e.pageEdit.focusProxy = e.pageEdit.whole, e.pageEdit.whole
}

func (e *Editor) handlePageInput(ev ui.InputEvent) bool {
	state := &e.pageEdit
	if !state.proxy {
		return false
	}
	switch ev.Kind {
	case ui.InputCompose:
		// A native input method can end marked text immediately before
		// sending its final text. Keep the range through both events.
		state.composing = ev.Text
		return true
	case ui.InputText:
		state.composing = ""
		return e.pageEditInput(ev)
	case ui.InputCommand:
		state.composing = ""
		return e.pageEditInput(ev)
	case ui.InputKeyDown:
		if state.composing != "" && ev.Mods&(ui.Cmd|ui.Ctrl) == 0 {
			// Candidate navigation and Return belong to the IME. Escape
			// may arrive just before the native cancellation notice.
			if ev.Key == ui.KeyEscape {
				state.composing = ""
			}
			return false
		}
		if !state.whole && ev.Mods == ui.Shift {
			switch ev.Key {
			case ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown, ui.KeyHome, ui.KeyEnd:
				e.movePageHead(ev.Key)
				return true
			}
		}
		if ev.Mods == 0 && state.rangeAt != nil {
			switch ev.Key {
			case ui.KeyLeft, ui.KeyUp, ui.KeyHome:
				e.collapsePageRange(state.rangeAt.span.Start)
				return true
			case ui.KeyRight, ui.KeyDown, ui.KeyEnd:
				e.collapsePageRange(state.rangeAt.span.End)
				return true
			}
		}
		return e.pageEditInput(ev)
	}
	return false
}

func (e *Editor) pageEditInput(ev ui.InputEvent) bool {
	state := &e.pageEdit
	switch ev.Kind {
	case ui.InputCommand:
		switch ev.Text {
		case "selectAll":
			// Without the proxy, MyGo can still paint its native selection.
			e.setWholeRange()
			return state.proxy
		case "copy":
			if state.proxy {
				e.copyPageRange()
				return true
			}
		case "cut", "paste", "pasteAndMatchStyle", "delete":
			return e.editPageRange(ev.Text)
		}
	case ui.InputText:
		if ev.Text != "" {
			return e.replacePageRange(ev.Text)
		}
	case ui.InputKeyDown:
		if ev.Mods&ui.Shift != 0 {
			switch ev.Key {
			case ui.KeyLeft, ui.KeyUp, ui.KeyHome:
				state.keyDirection = -1
			case ui.KeyRight, ui.KeyDown, ui.KeyEnd:
				state.keyDirection = 1
			}
			state.pointer.extend = true
		}
		switch {
		case ev.Mods == 0 && ev.Key == ui.KeyEscape:
			e.clearPageRange()
			return true
		case ev.Mods == 0 && (ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete):
			return e.editPageRange("delete")
		case ev.Mods == 0 && ev.Key == ui.KeyEnter:
			nl := lineEnding(e.doc.Source())
			return e.replacePageRange(nl + nl)
		case ev.Mods == ui.Cmd || ev.Mods == ui.Ctrl:
			switch ev.Key {
			case ui.KeyA:
				e.setWholeRange()
				return state.proxy
			case ui.KeyX:
				return e.editPageRange("cut")
			case ui.KeyV:
				return e.editPageRange("paste")
			case ui.KeyC:
				if state.proxy {
					e.copyPageRange()
					return true
				}
			}
		}
	}
	return false
}

func (e *Editor) collapsePageRange(at int) {
	e.clearPageRange()
	e.editAtByte(at)
}

func (e *Editor) copyPageRange() {
	if parts := e.pageEdit.parts; len(parts) > 0 {
		e.svc.WriteClipboardData(e.copySelection(parts))
		return
	}
	e.svc.WriteClipboard(e.doc.Source())
}

func (e *Editor) setWholeRange() {
	if e.doc.Source() == "" {
		return
	}
	if e.pageEdit.proxy && !e.pageEdit.whole {
		e.pageEdit.parts = nil
	}
	e.pageEdit.whole = true
	e.pageEdit.rangeAt = &pageRange{span: doc.Span{End: len(e.doc.Source())}, revision: e.doc.Revision()}
	e.pageSel = 1
}

func (e *Editor) editPageRange(action string) bool {
	r := e.pageEdit.rangeAt
	if e.pageEdit.pointer.held || r == nil || r.revision != e.doc.Revision() || r.span.Start == r.span.End {
		return false
	}
	switch action {
	case "cut":
		md := r.copyOpen + e.doc.Source()[r.span.Start:r.span.End] + r.copyClose
		plain := md
		if parts := e.pageEdit.parts; len(parts) > 0 && !e.pageEdit.whole {
			if text, err := e.copySelection(parts).Read(transfer.Text); err == nil {
				plain = string(text)
			}
		}
		e.svc.WriteClipboardData(transfer.New(transfer.NewItem(
			transfer.Bytes(transfer.Text, []byte(plain)),
			transfer.Bytes(transfer.Markdown, []byte(md)),
		)))
	case "paste", "pasteAndMatchStyle":
		data := e.svc.ReadClipboardData(transfer.Markdown, transfer.Text)
		if action == "paste" {
			if md, err := data.Read(transfer.Markdown); err == nil && len(md) > 0 {
				return e.replacePageRange(string(md))
			}
		}
		if text, err := data.Read(transfer.Text); err == nil && len(text) > 0 {
			return e.replacePageRange(string(text))
		}
		return false
	}
	return e.replacePageRange("")
}

func (e *Editor) replacePageRange(text string) bool {
	r := e.pageEdit.rangeAt
	if e.pageEdit.pointer.held || r == nil || r.revision != e.doc.Revision() || r.span.Start >= r.span.End {
		return false
	}
	if lineEnding(e.doc.Source()) == "\r\n" {
		text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
	}
	e.endTyping()
	e.record()
	e.clearPageRange()
	left, right := r.before, r.after
	if text == "" && left != "" && left == right && strings.Trim(left, "*_~") == "" {
		left, right = "", ""
	}
	span := r.span
	body := left + text + right
	if r.linkReplacement != "" {
		// A partial shortcut reference needs its old target even after
		// its visible label changes. Make both changes in one undo step.
		body += e.doc.Source()[span.End:r.linkSuffix.Start] + r.linkReplacement
		span.End = r.linkSuffix.End
	}
	e.doc.Replace(span, body)
	e.endTyping()
	e.editAtByte(r.span.Start + len(left) + len(text))
	return true
}

// editAtByte moves from page selection back to the normal block input.
func (e *Editor) editAtByte(at int) {
	e.Cancel()
	src := e.doc.Source()
	at = min(max(0, at), len(src))
	if i := e.doc.BlockAt(at); i >= 0 {
		e.Activate(i)
		e.caret = doc.RuneOffset(e.draft, at-e.draftSpan.Start)
		e.refocusItem()
		e.rememberEditCaret()
		e.scrollTo = i
		return
	}
	if i := e.doc.BlockAt(at - 1); i >= 0 && at > 0 && src[at-1] != '\n' {
		e.Activate(i)
		e.caret = doc.RuneLen(e.draft)
		e.refocusItem()
		e.rememberEditCaret()
		e.scrollTo = i
		return
	}
	e.startAt(at)
}

// commitPageSelection reads the framework's selection after the frame
// routes the pointer or keyboard event. The Text IDs survive a change in
// endpoints within one paragraph, while the pointer disambiguates identical
// paragraphs at different positions.
func (e *Editor) commitPageSelection(c *ui.Context, page ui.Element, hadSelection bool) {
	state := &e.pageEdit
	p := state.pointer
	state.pointer.click = false
	parts := page.SelectedTexts()
	if p.held && !page.Selecting() {
		state.pointer.held = false
	}
	if !page.FocusWithin() && state.whole && !state.proxy {
		state.whole, state.rangeAt = false, nil
	}
	if state.proxy {
		// With focus in the input receiver, the app owns this selection.
		return
	}
	if state.whole {
		state.parts = parts
		e.pageSel = 1
		if page.FocusWithin() {
			state.proxy, state.focusProxy = true, true
			c.AnimationFrame()
		}
		return
	}
	e.pageSel = len(parts)
	if len(parts) == 0 {
		state.parts, state.rangeAt = nil, nil
		// Dropping the selection ends MyGo's previous click sequence.
		// A subsequent click starts a fresh selection on the page.
		if p.click && p.clearsSelection {
			e.clearPageRange()
			c.AnimationFrame()
			return
		}
		if p.click && p.down >= 0 && p.down == p.up && !hadSelection && !p.clearsSelection && p.down != e.active &&
			c.Modifiers()&ui.Alt == 0 && e.testMod&ui.Alt == 0 {
			if b, ok := e.doc.Block(p.down); ok && e.previewTextBlock(b) && !e.followedPageLink {
				e.Activate(p.down)
				c.AnimationFrame()
			}
		}
		return
	}
	if e.editing() {
		e.Commit()
		c.AnimationFrame()
	}
	if !slices.Equal(parts, state.parts) || state.rangeAt == nil || state.rangeAt.revision != e.doc.Revision() {
		state.rangeAt = e.mapPageSelection(parts)
		state.parts = parts
	}
	if state.rangeAt != nil && !state.pointer.held && page.FocusWithin() {
		state.capturePageEndpoints()
		state.proxy, state.focusProxy = true, true
		c.AnimationFrame()
	}
}

func (e *Editor) previewTextBlock(b doc.Block) bool {
	switch b.Kind {
	case parser.Heading:
		return true
	case parser.Paragraph:
		src := e.doc.Source()[b.Start:b.End]
		_, picture := readImageBlock(src)
		return !picture && !strings.EqualFold(strings.TrimSpace(src), tocMarker)
	}
	return false
}

// mapPageSelection uses exact rendered text to map both endpoints. Pointer
// hints and stable IDs are especially useful for repeated headings or copy
// pasted text. Without such a hint an endpoint must be unique.
func (e *Editor) mapPageSelection(parts []ui.SelectedText) *pageRange {
	state := &e.pageEdit
	p := state.pointer
	first, last := parts[0], parts[len(parts)-1]
	firstHint, lastHint := -1, -1
	if !p.extend && p.down >= 0 && p.up >= 0 {
		firstHint, lastHint = min(p.down, p.up), max(p.down, p.up)
	}
	if p.extend && first.ID == last.ID && p.down == p.up {
		firstHint, lastHint = p.down, p.up
	}
	if p.extend && first.ID != last.ID && p.down >= 0 && p.down == p.up && state.firstID == 0 && state.lastID == 0 {
		if p.extendAnchor >= 0 && p.extendAnchor != p.up && p.up >= 0 {
			firstHint, lastHint = min(p.extendAnchor, p.up), max(p.extendAnchor, p.up)
		} else {
			switch state.keyDirection {
			case 1:
				firstHint = p.down
			case -1:
				lastHint = p.down
			}
		}
	}
	if first.ID != 0 && first.ID == state.firstID {
		firstHint = state.first
	}
	if last.ID != 0 && last.ID == state.lastID {
		lastHint = state.last
	}
	segs := e.sourceSegments()
	a, b := endpointSegment(segs, first, firstHint), endpointSegment(segs, last, lastHint)
	if first.ID == last.ID {
		if a == nil {
			a = b
		}
		if b == nil {
			b = a
		}
	} else if a == nil && firstHint < 0 && b != nil {
		a = adjacentEndpoint(segs, parts, b.block-len(parts)+1, 0)
	} else if b == nil && lastHint < 0 && a != nil {
		b = adjacentEndpoint(segs, parts, a.block, len(parts)-1)
	}
	if a == nil || b == nil || a.block > b.block || (first.ID == last.ID) != (a.block == b.block) {
		return nil
	}
	state.first, state.last = a.block, b.block
	state.firstID, state.lastID = first.ID, last.ID
	return e.planPageRange(*a, first.Start, *b, last.End)
}

func endpointSegment(segs []mdSeg, part ui.SelectedText, block int) *mdSeg {
	for i := range segs {
		s := &segs[i]
		if s.block == block && s.top && s.text == part.Text {
			return s
		}
	}
	return nil
}

// When Shift moves one endpoint without a pointer, infer it only across
// consecutive text blocks, starting at a known endpoint. Code and other
// blocks can contain display text identical to a paragraph elsewhere.
func adjacentEndpoint(segs []mdSeg, parts []ui.SelectedText, start, endpoint int) *mdSeg {
	for i := 0; i+len(parts) <= len(segs); i++ {
		run := segs[i : i+len(parts)]
		if run[0].block != start {
			continue
		}
		ok := true
		for j, part := range parts {
			s := &run[j]
			if !s.top || s.block != start+j || s.text != part.Text {
				ok = false
				break
			}
		}
		if ok {
			return &run[endpoint]
		}
	}
	return nil
}

type inlineShell struct {
	first, last int // rune bounds in the paragraph
	start, end  int // full span in the block's source
	open, close string
	suffixAt    int
	suffix      string
}

// inlineBounds follows the parser's source offsets. A supported entity or
// escape maps its whole byte sequence to one displayed rune. If the view
// normalized an inline in a way we cannot map, the edit stays disabled.
func inlineBounds(src string, inls []parser.Inline) (text string, starts, ends []int, shells []inlineShell, ok bool) {
	var out strings.Builder
	var visit func(int, int) bool
	visit = func(from, to int) bool {
		for i := from; i < to; {
			in := inls[i]
			next := max(i+1, in.Next)
			if next > to || in.Start < 0 || in.End < in.Start || in.End > len(src) {
				return false
			}
			raw := src[in.Start:in.End]
			if next > i+1 {
				n := len(starts)
				if !visit(i+1, next) {
					return false
				}
				if len(starts) > n {
					switch in.Kind {
					case parser.Emphasis, parser.Strong, parser.Strikethrough, parser.Link:
						lo, hi := inls[i+1].Start, inls[next-1].End
						if in.Auto {
							lo, hi = starts[n], ends[len(ends)-1]
						}
						if lo < in.Start || hi < lo || hi > in.End {
							return false
						}
						shell := inlineShell{first: n, last: len(starts), start: in.Start, end: in.End,
							open: src[in.Start:lo], close: src[hi:in.End]}
						if in.Kind == parser.Link {
							if last := referenceClose(src, in, inls[i+1:next]); last > hi {
								suffix := strings.TrimSpace(src[last:in.End])
								if suffix == "" || suffix == "[]" {
									// A shortcut or collapsed reference uses the displayed
									// text as its label. Preserve the resolved destination
									// when an edit leaves only part of that text.
									shell.suffixAt = last
									shell.suffix = inlineLinkSuffix(in.Dest, in.Title)
									shell.close = src[hi:last] + shell.suffix
								}
							}
						}
						shells = append(shells, shell)
					default:
						return false
					}
				}
				i = next
				continue
			}
			show := in.Text
			switch in.Kind {
			case parser.Math:
				show = string(objectChar)
			case parser.SoftBreak:
				show = " "
			case parser.LineBreak:
				show = "\n"
			}
			if show != "" {
				switch in.Kind {
				case parser.Math, parser.FootnoteRef, parser.LineBreak, parser.SoftBreak:
					for range show {
						starts, ends = append(starts, in.Start), append(ends, in.End)
					}
				case parser.Code:
					at := strings.Index(raw, show)
					if at < 0 {
						return false
					}
					n := len(starts)
					for off, r := range show {
						start := in.Start + at + off
						starts, ends = append(starts, start), append(ends, start+utf8.RuneLen(r))
					}
					shells = append(shells, inlineShell{first: n, last: len(starts), start: in.Start, end: in.End,
						open: raw[:at], close: raw[at+len(show):]})
				case parser.Text, parser.Mention, parser.Reference:
					at := in.Start
					for _, r := range show {
						n := sourceRuneWidth(src[at:in.End], r)
						if n == 0 {
							return false
						}
						starts, ends = append(starts, at), append(ends, at+n)
						at += n
					}
					if at != in.End {
						return false
					}
				default:
					return false
				}
				out.WriteString(show)
			}
			i = next
		}
		return true
	}
	ok = visit(0, len(inls))
	return out.String(), starts, ends, shells, ok
}

func sourceRuneWidth(raw string, r rune) int {
	if raw == "" {
		return 0
	}
	if raw[0] == '\\' && len(raw) > 1 && rune(raw[1]) == r {
		return 2
	}
	if raw[0] == '&' {
		if i := strings.IndexByte(raw[:min(len(raw), 40)], ';'); i > 0 && html.UnescapeString(raw[:i+1]) == string(r) {
			return i + 1
		}
	}
	if ch, width := utf8.DecodeRuneInString(raw); ch == r && ch != utf8.RuneError {
		return width
	}
	return 0
}

func (e *Editor) planPageRange(a mdSeg, from int, z mdSeg, to int) *pageRange {
	src := e.doc.Source()
	ab, _ := e.doc.Block(a.block)
	zb, _ := e.doc.Block(z.block)
	aText, aa, ae, aw, aOK := inlineBounds(src[ab.Start:ab.End], a.inlines)
	zText, za, ze, zw, zOK := inlineBounds(src[zb.Start:zb.End], z.inlines)
	if !aOK || !zOK || aText != a.text || zText != z.text || from < 0 || from > len(aa) || to < 0 || to > len(za) ||
		(a.block == z.block && from >= to) {
		return nil
	}
	// An inline such as a two-digit footnote marker is atomic in source.
	if from > 0 && from < len(aa) && ae[from-1] > aa[from] ||
		to > 0 && to < len(za) && ze[to-1] > za[to] {
		return nil
	}
	same := a.block == z.block
	r := &pageRange{revision: e.doc.Revision()}
	lo := 0
	if from > 0 {
		lo = ae[from-1]
	}
	hi := zb.End - zb.Start
	if to < len(za) {
		hi = za[to]
	}
	// A partial selection inside a heading keeps its heading marks.
	// Cross-block joins that would drag a Setext underline into the
	// result are left to the source editor.
	if !same && zb.Kind == parser.Heading && to < len(za) {
		return nil
	}
	if same && ab.Kind == parser.Heading {
		if from == 0 && to < len(za) {
			lo = aa[0]
			for _, w := range aw {
				if w.first == 0 {
					lo = min(lo, w.start)
				}
			}
		}
		if to == len(za) && from > 0 {
			hi = ze[len(ze)-1]
			for _, w := range zw {
				if w.last == to {
					hi = max(hi, w.end)
				}
			}
		}
	}
	var before, after, copyOpen, copyClose strings.Builder
	for i := len(aw) - 1; i >= 0; i-- {
		w := aw[i]
		if w.first < from && from < w.last {
			copyOpen.WriteString(w.open)
		}
	}
	for _, w := range zw {
		if w.first < to && to < w.last {
			copyClose.WriteString(w.close)
		}
	}
	for _, w := range aw { // innermost first, as visit completes each shell
		if w.last == from {
			lo = max(lo, w.end)
		}
		if w.first < from && from < w.last && !(same && to < w.last) {
			before.WriteString(w.close)
		}
	}
	for i := len(zw) - 1; i >= 0; i-- {
		w := zw[i]
		if w.first == to {
			hi = min(hi, w.start)
		}
		if w.first < to && to < w.last {
			if !(same && w.first < from) {
				after.WriteString(w.open)
			}
			if w.suffix != "" {
				r.linkSuffix = doc.Span{Start: zb.Start + w.suffixAt, End: zb.Start + w.end}
				r.linkReplacement = w.suffix
			}
		}
	}
	r.span = doc.Span{Start: ab.Start + lo, End: zb.Start + hi}
	r.before, r.after = before.String(), after.String()
	r.copyOpen, r.copyClose = copyOpen.String(), copyClose.String()
	if r.span.Start >= r.span.End {
		return nil
	}
	return r
}

func (e *Editor) pageRangeTip(c *ui.Context, t *ui.Theme) {
	if e.pageEdit.whole {
		ui.Text(c, locales.DocumentSelected()).FontSize(13).TextColor(t.TextMuted)
	} else if e.pageSel > 0 && e.pageEdit.rangeAt == nil {
		ui.Text(c, locales.SelectSourceToEdit()).FontSize(13).TextColor(t.TextMuted)
	}
}
