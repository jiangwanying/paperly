package editor

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"paperly/locales"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// selecting reports when the preview is handling a drag or an existing
// document selection. The Alt chord remains available for rendered controls.
func (e *Editor) selecting(c *ui.Context) bool {
	return c.Modifiers()&ui.Alt != 0 || e.testMod&ui.Alt != 0 || e.pageSel > 0 || e.pageEdit.pointer.held
}

// selectable lets the text of the page be selected across its blocks: the
// pointer drags from one paragraph into another and both are held as one
// run, as they read, rather than a block at a time. Shift-click and Shift
// with the arrows extend the run, and Copy puts it on the clipboard.
func (e *Editor) selectable(col ui.Element) ui.Element {
	return col.Selectable().CopyData(e.copySelection)
}

// copySelection is what Copy puts on the clipboard for a selection made
// across blocks: each paragraph's text, set apart from the next by a blank
// line, as the page reads. What was selected is what is copied — the marks
// of the source are not in it, as they are not on the page. A formula is
// the exception: it is copied as its source, $…$, since the picture it
// stands as is not text at all.
func (e *Editor) copySelection(parts []ui.SelectedText) transfer.Data {
	src := e.doc.Source()
	var segs []mdSeg
	for _, p := range parts {
		if strings.ContainsRune(p.Text, objectChar) {
			segs = e.selectionSegments(parts)
			break
		}
	}
	var b strings.Builder
	for i, p := range parts {
		if i > 0 {
			// A paragraph of a list, or a cell of a table, is a part too:
			// the blank line is what sets the blocks of the page apart.
			b.WriteString("\n\n")
		}
		text := partText(p)
		if segs != nil && strings.ContainsRune(text, objectChar) {
			text = withSources(src, segs[i], p)
		}
		b.WriteString(text)
	}
	return transfer.TextData(b.String())
}

// objectChar is the rune a formula stands as in a paragraph's text.
const objectChar = '\uFFFC'

// withSources is a part's text with each formula it holds written as its
// source, $…$, from the paragraph the selection was matched to.
func withSources(src string, seg mdSeg, p ui.SelectedText) string {
	r := []rune(p.Text)
	a := min(max(p.Start, 0), len(r))
	z := min(max(p.End, 0), len(r))
	var b strings.Builder
	for k := a; k < z; k++ {
		if r[k] != objectChar || k+1 >= len(seg.at) {
			b.WriteRune(r[k])
			continue
		}
		start := seg.at[k]
		end := min(seg.end[k], len(src))
		if start < 0 || start >= end {
			continue
		}
		b.WriteString(src[start:end])
	}
	return b.String()
}

// partText is the text a part of a selection holds: its offsets count
// runes, and a part cut at either end holds only what is between them.
func partText(p ui.SelectedText) string {
	r := []rune(p.Text)
	a := min(max(p.Start, 0), len(r))
	z := min(max(p.End, 0), len(r))
	if a > z {
		a, z = z, a
	}
	return string(r[a:z])
}

// markSelection is the source of what the selection holds, as Markdown:
// from the byte where its first part starts to the byte where its last one
// ends, with the marks the page keeps out of sight between them — the
// asterisks, the links' addresses, the list's dashes.
func (e *Editor) markSelection(parts []ui.SelectedText) (string, bool) {
	segs := e.selectionSegments(parts)
	if len(segs) == 0 {
		return "", false
	}
	src := e.doc.Source()
	first, last := parts[0], parts[len(parts)-1]
	start, end := segs[0].at, segs[len(segs)-1].at
	if first.Start < 0 || first.Start >= len(start) || last.End < 0 || last.End >= len(end) {
		return "", false
	}
	from, to := start[first.Start], end[last.End]
	if from < 0 || to <= from || to > len(src) || !utf8.ValidString(src[from:to]) {
		return "", false
	}
	return strings.TrimRight(src[from:to], " \t\n"), true
}

// Match all the selected paragraphs in order. Equal endpoints may enclose
// different text, and two paragraphs that read alike can have different
// links or formulas. If the whole run is ambiguous, keep plain copy only.
func (e *Editor) selectionSegments(parts []ui.SelectedText) []mdSeg {
	if len(parts) == 0 {
		return nil
	}
	segs := e.sourceSegments()
	var match []mdSeg
	for i := 0; i+len(parts) <= len(segs); i++ {
		run := segs[i : i+len(parts)]
		if slices.EqualFunc(run, parts, func(s mdSeg, p ui.SelectedText) bool { return s.text == p.Text }) {
			if match != nil {
				return nil
			}
			match = run
		}
	}
	return match
}

// sourceSegments are the paragraphs of the page as its source reads: the
// text each shows, and where each of its runes stands in the document's
// source, for a selection's ends to be found there.
func (e *Editor) sourceSegments() []mdSeg {
	rev := e.doc.Revision()
	if e.selectionMap != nil && e.selectionMapRev == rev && e.selectionMapMath == e.sh.Math {
		return e.selectionMap
	}
	d := e.previewParser()
	src := d.Source()
	out := []mdSeg{}
	for i, b := range e.doc.Blocks() {
		text := src[b.Start:b.End]
		for k := b.Index; k < d.Block(b.Index).Next; k++ {
			pb := d.Block(k)
			switch pb.Kind {
			case parser.Paragraph, parser.Heading, parser.TableCell:
			default:
				continue
			}
			inlines := slices.Clone(d.Inlines(k))
			for j := range inlines {
				inlines[j].Start -= b.Start
				inlines[j].End -= b.Start
				if inlines[j].Kind == parser.FootnoteRef {
					label := inlines[j].Text
					if number := e.doc.FootnoteNumber(label); number > 0 {
						inlines[j].Text = strconv.Itoa(number)
					} else {
						inlines[j].Text = "[^" + label + "]"
					}
				}
			}
			if seg, ok := segmentOf(text, b.Start, inlines); ok {
				seg.block, seg.inlines = i, inlines
				seg.top = pb.Parent == 0 && e.previewTextBlock(b) && pb.Kind == b.Kind
				out = append(out, seg)
			}
		}
	}
	e.selectionMap, e.selectionMapRev, e.selectionMapMath = out, rev, e.sh.Math
	return out
}

// mdSeg is one paragraph of the page: the text it shows, the source byte
// each rune of it starts at, and the byte just past each of them — a
// formula stands as one rune and takes a whole span of the source.
type mdSeg struct {
	text    string
	at      []int
	end     []int
	block   int
	top     bool
	inlines []parser.Inline
}

// segmentOf reads the runes of a paragraph's inlines, and where each of
// them stands in the source: a code span's backticks and a link's address
// are not in the text it shows, so the runes are found in the inline's own
// source rather than counted from its start.
func segmentOf(src string, base int, inls []parser.Inline) (mdSeg, bool) {
	var text strings.Builder
	var at, ends []int
	for _, in := range inls {
		var shown string
		switch in.Kind {
		case parser.Math:
			// A formula stands as one object in the text, and its source is
			// the fence, the TeX and the fence again: the rune starts where
			// the first fence does, and ends past the last.
			text.WriteRune(objectChar)
			at = append(at, base+in.Start)
			ends = append(ends, base+in.End)
			continue
		case parser.FootnoteRef:
			text.WriteString(in.Text)
			for range in.Text {
				at = append(at, base+in.Start)
				ends = append(ends, base+in.End)
			}
			continue
		case parser.Text, parser.Code, parser.HTML, parser.Mention, parser.Reference:
			shown = in.Text
		case parser.SoftBreak:
			shown = " "
		case parser.LineBreak:
			shown = "\n"
		default:
			continue // a container: its children follow it
		}
		if shown == "" {
			continue
		}
		off := base + in.Start
		if in.End > in.Start && in.End <= len(src) {
			if k := strings.Index(src[in.Start:in.End], shown); k >= 0 {
				off = base + in.Start + k
			}
		}
		for _, r := range shown {
			text.WriteRune(r)
			at = append(at, off)
			off += utf8.RuneLen(r)
			ends = append(ends, off)
		}
	}
	if text.Len() == 0 || len(at) == 0 {
		return mdSeg{}, false
	}
	at = append(at, ends[len(ends)-1])
	return mdSeg{text: text.String(), at: at, end: ends}, true
}

// selectMenu is the menu of the page while it selects: the text under the
// pointer as it reads, the source of it as Markdown, or the whole page.
func (e *Editor) selectMenu(c *ui.Context, m *ui.Menu, page ui.Element) {
	rangeAt := e.pageEdit.rangeAt
	if e.pageEdit.proxy && rangeAt != nil && e.pageEdit.hasContextBlock {
		if b, ok := e.doc.Block(e.pageEdit.contextBlock); ok &&
			(b.End <= rangeAt.span.Start || b.Start >= rangeAt.span.End) {
			e.blockMenu(c, m, e.pageEdit.contextBlock)
			return
		}
	}
	parts := page.SelectedTexts()
	if e.pageEdit.proxy {
		parts = e.pageEdit.parts
	}
	writable := rangeAt != nil && rangeAt.revision == e.doc.Revision() && rangeAt.span.Start < rangeAt.span.End
	if !writable && len(parts) == 0 {
		if e.pageEdit.hasContextBlock {
			e.blockMenu(c, m, e.pageEdit.contextBlock)
		} else {
			e.canvasMenu(c, m, e.insertAtY(e.canvasY))
		}
		return
	}
	if m.Item(locales.Cut()).Disabled(!writable).Chosen() {
		e.editPageRange("cut")
	}
	if m.Item(locales.Copy()).Chosen() {
		e.pageEdit.focusProxy = e.pageEdit.proxy
		if e.pageEdit.whole {
			e.copyPageRange()
		} else {
			c.Services().WriteClipboardData(e.copySelection(parts))
		}
	}
	if m.Item(locales.Paste()).Disabled(!writable).Chosen() {
		e.editPageRange("paste")
	}
	if m.Item(locales.Delete()).Disabled(!writable).Chosen() {
		e.editPageRange("delete")
	}
	m.Separator()
	if m.Item(locales.SelectDocument()).Chosen() {
		e.SelectDocument()
	}
	it := m.Item(locales.CopyAsMarkdown())
	if e.pageEdit.whole {
		if it.Chosen() {
			e.pageEdit.focusProxy = e.pageEdit.proxy
			c.Services().WriteClipboard(e.doc.Source())
		}
	} else if md, ok := e.markSelection(parts); ok {
		if it.Chosen() {
			e.pageEdit.focusProxy = e.pageEdit.proxy
			c.Services().WriteClipboard(md)
		}
	} else {
		it.Disabled(true)
	}
}
