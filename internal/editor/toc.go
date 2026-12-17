package editor

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"paperly/internal/doc"
	"paperly/locales"
)

const tocMarker = "[TOC]"

type documentHeading struct {
	block, level int
	text         string
}

func (e *Editor) documentHeadings() []documentHeading {
	if rev := e.doc.Revision(); rev != e.headingRev || e.headings == nil {
		e.headingRev = rev
		e.headings = e.headings[:0]
		if e.headings == nil {
			e.headings = []documentHeading{}
		}
		d := e.doc.Parse()
		for i, b := range e.doc.Blocks() {
			if b.Kind != parser.Heading {
				continue
			}
			text := strings.Join(strings.Fields(parser.PlainText(d.Inlines(b.Index))), " ")
			e.headings = append(e.headings, documentHeading{block: i, level: b.Level, text: text})
		}
	}
	return e.headings
}

func (e *Editor) InsertTOC() {
	if e.source {
		src := e.doc.Source()
		at := doc.ByteOffset(src, e.sourceHead)
		end := e.doc.OffsetOfLine(e.doc.LineOf(at) + 1)
		if b, ok := e.doc.Block(e.doc.BlockAt(at)); ok {
			end = b.End
		}
		out, start := insertBlock(src, end, tocMarker)
		e.endTyping()
		e.record()
		e.doc.SetSource(out)
		caret := doc.RuneOffset(out, start+len(tocMarker))
		e.sourceSelection = &textSelection{caret, caret}
		e.endTyping()
		return
	}
	e.insertAt(e.menuAt(e.active), tocMarker)
}

func (e *Editor) tocView(c *ui.Context) {
	t := c.Theme()
	headings := e.documentHeadings()
	ui.Column(c).AlignSelf(ui.Stretch).Padding(10, 14).Gap(3).
		Border(1, t.Border).Radius(6).Children(func() {
		ui.Text(c, locales.TableOfContents()).Bold().FontSize(e.sh.Size)
		if len(headings) == 0 {
			ui.Text(c, locales.NoHeadings()).TextColor(t.TextMuted).FontSize(e.sh.Size - 2)
			return
		}
		var levels []int
		for _, heading := range headings {
			for len(levels) > 0 && levels[len(levels)-1] >= heading.level {
				levels = levels[:len(levels)-1]
			}
			indent := float32(len(levels)) * 14
			levels = append(levels, heading.level)
			if e.printWidth > 0 {
				ui.Text(c, heading.text).Padding(1, 0, 1, indent).FontSize(e.sh.Size - 1)
				continue
			}
			row := ui.ButtonBase(c.Key(heading.block)).AlignSelf(ui.Stretch).Justify(ui.Start).Radius(4).
				Padding(3, 6, 3, 6+indent).OnClick(func() {
				e.Commit()
				e.scrollTo = heading.block
			})
			if row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			row.Children(func() {
				ui.Text(c, heading.text).FontSize(e.sh.Size - 1).TextColor(t.Accent)
			})
		}
	})
}
