package editor

import (
	"fmt"
	"image"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"paperly/internal/doc"
)

// PageOptions says how an export's pages are shaped: the room a page gives
// its text, in DIPs, and how many picture pixels one DIP takes.
type PageOptions struct {
	Width, Height float32
	Scale         float32
	// RemoteImages contains network images loaded before laying out pages.
	RemoteImages map[string]ui.ImageSource
}

// PageImage is a page drawn, and the blocks it holds.
type PageImage struct {
	Image   image.Image
	From    int
	To      int
	Heading []PageHeading
}

// PageHeading is a heading that stands on a page, for the PDF's bookmarks.
type PageHeading struct {
	Text  string
	Level int
}

// Exporter draws a document as pages, one picture each, without a window:
// the same blocks the page shows, at the width a page gives them, broken
// between blocks where possible and between lines of longer blocks.
//
// It lays the whole document out once, then draws a page at a time, so that
// a long document does not have to be drawn in one go. The drawing uses the
// software renderer, and must be asked for on the window's own thread—see
// mygo.RunOnMain; the PDF that holds the pages can be written anywhere.
type Exporter struct {
	e     *Editor
	opt   PageOptions
	spans []span
}

// A page shows blocks [from, to), starting offset DIPs into the first
// block. A non-zero height clips the page before a line that would straddle
// the fold. The next page starts at exactly offset + height.
type span struct {
	from, to       int
	offset, height int
}

// NewExporter reads the document and cuts it into pages. src is taken as it
// stands, so that the pages are of what the file holds while the window may
// go on changing it; dir is the folder its pictures are read from.
func NewExporter(src, dir string, sh *Shared, opt PageOptions) (*Exporter, error) {
	if opt.Scale <= 0 {
		opt.Scale = 2
	}
	// The headless window is sized in whole DIPs. Paginating against a
	// fractional height lets the last row fall outside the actual page.
	opt.Width, opt.Height = float32(int(opt.Width)), float32(int(opt.Height))
	if opt.Width < 1 || opt.Height < 1 {
		return nil, fmt.Errorf("invalid page size %gx%g", opt.Width, opt.Height)
	}
	s := *sh
	// A page is paper: it is drawn light, whatever the window wears, and
	// as wide as the page gives it room to be.
	s.Theme = "light"
	s.Folder = dir
	s.Measure = opt.Width
	// Printed code cannot scroll sideways.
	s.WrapCode = true
	e := New(doc.New(src), &s)
	e.printWidth = opt.Width
	e.printImages = opt.RemoteImages
	n := e.doc.Len()
	first := 0
	if b, ok := e.doc.Block(0); ok && b.Kind == parser.Frontmatter {
		first = 1
	}
	if n == first {
		return &Exporter{e: e, opt: opt}, nil
	}

	// The whole document is laid out once in a short frame: every block
	// takes the room it needs, whether or not the frame can show it.
	tt := ui.NewTester(e.pageView(span{from: first, to: n}), int(opt.Width), 1)
	tt.SetScale(opt.Scale)
	tt.Frame()

	x := &Exporter{e: e, opt: opt}
	page := span{from: first}
	y := float32(0)
	for i := first; i < n; i++ {
		h := e.heights[i]
		if h <= 0 {
			// A block that did not measure—a rule, say—still takes a line.
			h = e.sh.Size * 1.6
		}
		if y > 0 && y+h > opt.Height {
			x.spans = append(x.spans, page)
			page, y = span{from: i}, 0
		}
		page.to = i + 1
		for h > opt.Height {
			page.height = x.breakHeight(page)
			x.spans = append(x.spans, page)
			h -= float32(page.height)
			page.offset += page.height
			page.height = 0
		}
		y += h
	}
	x.spans = append(x.spans, page)
	return x, nil
}

// breakHeight looks for a gap in the ink near the foot of a page. Draw
// only that narrow strip, never a bitmap the height of the whole block.
// Pale cell borders and code backgrounds can continue across the break.
// If there is no gap (e.g. a tall picture), tile it without losing rows.
func (x *Exporter) breakHeight(page span) int {
	height := int(x.opt.Height)
	band := min(64, height/3)
	if band < 2 {
		return height
	}
	page.offset += height - band
	img := ui.Render(x.e.pageView(page), int(x.opt.Width), band, x.opt.Scale)
	gap := 0
	for y := img.Rect.Dy() - 1; y >= 0; y-- {
		clear := true
		for col := 0; col < img.Rect.Dx(); col++ {
			ink := img.RGBAAt(col, y)
			if min(ink.R, ink.G, ink.B) < 190 {
				clear = false
				break
			}
		}
		if !clear {
			gap = 0
			continue
		}
		gap++
		if float32(gap) >= 2*x.opt.Scale {
			return height - band + int(float32(y)/x.opt.Scale) + 1
		}
	}
	return height
}

// Pages is how many the document makes.
func (x *Exporter) Pages() int { return len(x.spans) }

// Page draws the page at i.
func (x *Exporter) Page(i int) PageImage {
	sp := x.spans[i]
	img := ui.Render(x.e.pageView(sp), int(x.opt.Width), int(x.opt.Height), x.opt.Scale)
	first := sp.from
	if sp.offset > 0 {
		first++ // the heading was bookmarked where it began
	}
	return PageImage{Image: img, From: sp.from, To: sp.to, Heading: x.e.headingsIn(first, sp.to)}
}

// pageView positions the original, fully laid out blocks behind a clipped
// window. Keeping the Markdown intact preserves table widths, wrapping,
// syntax highlighting and inline formatting across page breaks.
func (e *Editor) pageView(sp span) func(*ui.Context) {
	return func(c *ui.Context) {
		t := e.ensureTheme(c)
		e.loadImages()
		ui.Column(c).Fill().Background(t.Background).Children(func() {
			view := ui.Column(c).Clip()
			if sp.height > 0 {
				view.Height(float32(sp.height))
			} else {
				view.Fill()
			}
			view.Children(func() {
				ui.Column(c).Absolute().Left(0).Right(0).Top(-float32(sp.offset)).Children(func() {
					for i := sp.from; i < sp.to; i++ {
						e.block(c, i)
					}
				})
			})
		})
	}
}

// headingsIn is the headings of the blocks from..to, as the page shows them:
// the text of the line, without the marks that make it a heading.
func (e *Editor) headingsIn(from, to int) []PageHeading {
	var out []PageHeading
	for _, heading := range e.documentHeadings() {
		if heading.block >= from && heading.block < to {
			out = append(out, PageHeading{Text: heading.text, Level: heading.level})
		}
	}
	return out
}
