package editor

import (
	"html"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"paperly/internal/doc"
)

const footnoteAnchor = "#paperly-footnote-"

type previewEdit struct {
	start, end int
	text       string
}

// previewParser uses the full document as link and footnote context. The
// optional single-dollar math extension changes inlines, never block indices.
func (e *Editor) previewParser() *parser.Document {
	d := e.doc.Parse()
	if !e.sh.Math {
		return d
	}
	ext := d.Extensions() | parser.ExtDollarMath
	if e.previewDoc == nil || e.previewDoc.Extensions() != ext {
		e.previewDoc = parser.New(ext)
	}
	e.previewDoc.Set(d.Source())
	return e.previewDoc
}

// previewLinks rewrites only the view copy of an inline. Unresolved syntax
// does not appear in the parsed link or footnote inlines and stays literal.
func (e *Editor) previewLinks(d *parser.Document, b doc.Block, from, to int, edits []previewEdit) []previewEdit {
	src := d.Source()
	if !strings.Contains(src[from:to], "[") {
		return edits
	}
	for j := b.Index; j < d.Block(b.Index).Next; j++ {
		for k, in := range d.Inlines(j) {
			if in.Start < from || in.End > to || in.Start >= in.End {
				continue
			}
			switch in.Kind {
			case parser.Link, parser.Image:
				inlines := d.Inlines(j)
				if closing := referenceClose(src, in, inlines[k+1:in.Next]); closing != 0 {
					link := inlineLinkSuffix(in.Dest, in.Title)
					edits = append(edits, previewEdit{closing, in.End, keepPreviewLines(src[closing:in.End], link)})
				}
			case parser.FootnoteRef:
				if number := e.doc.FootnoteNumber(in.Text); number != 0 {
					n := strconv.Itoa(number)
					link := "<sup>[" + n + "](" + footnoteAnchor + n + ")</sup>"
					edits = append(edits, previewEdit{in.Start, in.End, keepPreviewLines(src[in.Start:in.End], link)})
				}
			}
		}
	}
	return edits
}

// Reference forms end at a bracket. Descendant offsets take us beyond
// escaped brackets, code spans and nested label markup to the label's close.
func referenceClose(src string, in parser.Inline, children []parser.Inline) int {
	if in.Auto || in.Pending || src[in.End-1] != ']' {
		return 0
	}
	prefix := "["
	if in.Kind == parser.Image {
		prefix = "!["
	}
	if !strings.HasPrefix(src[in.Start:in.End], prefix) {
		return 0
	}
	pos := in.Start + len(prefix)
	for _, child := range children {
		pos = max(pos, child.End)
	}
	if pos < in.End && src[pos] == ']' {
		return pos + 1
	}
	return 0
}

var previewDestEscapes = strings.NewReplacer(
	"\\", "\\\\", "&", "&amp;", "<", "&lt;", ">", "&gt;",
	"\n", "%0A", "\r", "%0D", "\t", "%09",
)

func inlineLinkSuffix(dest, title string) string {
	link := "(<" + previewDestEscapes.Replace(dest) + ">"
	if title != "" {
		// Do not introduce a new source line when rendering or rewriting
		// a resolved reference with a multiline title.
		title = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\\", "\\\\").Replace(title)
		link += " \"" + html.EscapeString(title) + "\""
	}
	return link + ")"
}

func keepPreviewLines(raw, replacement string) string {
	// A soft line break is allowed in a reference suffix. Keep succeeding
	// source line numbers valid without letting it split the rendered link.
	count := strings.Count(raw, "\n")
	if count == 0 {
		return replacement
	}
	return replacement + strings.Repeat("\n", count)
}

func applyPreviewEdits(src string, from, to int, edits []previewEdit) string {
	if len(edits) == 0 {
		return src[from:to]
	}
	slices.SortStableFunc(edits, func(a, b previewEdit) int { return a.start - b.start })
	var out strings.Builder
	last := from
	for _, edit := range edits {
		if edit.start < last || edit.end > to {
			continue
		}
		out.WriteString(src[last:edit.start])
		out.WriteString(edit.text)
		last = edit.end
	}
	out.WriteString(src[last:to])
	return out.String()
}

func (e *Editor) previewBlockSource(i int, overlay ...doc.Span) (string, bool) {
	b, ok := e.doc.Block(i)
	if !ok {
		return "", false
	}
	src := e.doc.Source()
	switch b.Kind {
	case parser.CodeBlock, parser.HTMLBlock, parser.MathBlock, parser.Frontmatter:
		return src[b.Start:b.End], false
	}
	if e.findOpen && len(overlay) == 0 {
		if marked, ok := e.markedSource(i); ok {
			return marked, true
		}
	}
	if len(overlay) > 0 {
		if marked, ok := e.markBlock(i, overlay...); ok {
			return marked, true
		}
	}
	if !strings.Contains(src[b.Start:b.End], "[") {
		return src[b.Start:b.End], false
	}
	d := e.previewParser()
	edits := e.previewLinks(d, b, b.Start, b.End, nil)
	return readableSrc(applyPreviewEdits(src, b.Start, b.End, edits)), false
}

func (e *Editor) itemPreviewSource(line string, start int) string {
	src := e.doc.Source()
	if b, ok := e.doc.Block(e.active); ok && strings.Contains(line, "[") &&
		start >= b.Start && start+len(line) <= len(src) &&
		src[start:start+len(line)] == line {
		edits := e.previewLinks(e.previewParser(), b, start, start+len(line), nil)
		line = applyPreviewEdits(src, start, start+len(line), edits)
	}
	return readableSrc(itemPreview(line))
}

// footnoteView renders the definition in its source block, so a citation can
// reveal it and the definition remains directly editable.
func (e *Editor) footnoteView(c *ui.Context, b doc.Block, original, rendered string) {
	p := e.doc.Parse().Block(b.Index)
	number := e.doc.FootnoteNumber(p.Label())
	text, body, ok := strings.Cut(rendered, "]:")
	if !ok || number == 0 {
		ui.Text(c, original).TextColor(c.Theme().TextMuted)
		return
	}
	// MyGo's parser consumes four indentation columns for continuations.
	// Recreate those same lines as ordinary Markdown inside the label row.
	lines := strings.Split(body, "\n")
	lines[0] = strings.TrimLeft(lines[0], " \t")
	for i := 1; i < len(lines); i++ {
		line, n := lines[i], 0
		for n < 4 && len(line) > 0 {
			switch line[0] {
			case ' ':
				n++
			case '\t':
				n = 4
			default:
				n = 4
				continue
			}
			line = line[1:]
		}
		lines[i] = line
	}
	ui.Row(c).AlignItems(ui.Start).Gap(8).Children(func() {
		ui.Text(c, strconv.Itoa(number)+".").TextColor(c.Theme().TextMuted).Unselectable()
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			// Original offsets are for navigation, not for changing tasks in
			// this transformed body. Its task boxes therefore stay read only.
			e.markdownSlice(c, strings.Join(lines, "\n"), b.Start+len(text)+2)
		})
	})
}
