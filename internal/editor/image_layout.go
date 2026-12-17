package editor

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"paperly/locales"
)

type imageLayout struct {
	width int // percentage of the Markdown column, or 0 for natural size
	align string
}

type imageBlock struct {
	address, alt, title string
	markdown            string
	layout              imageLayout
}

var imageLayoutSuffix = regexp.MustCompile("[ \t]+<!-- paperly:image width=([0-9]{1,3}) align=(left|center|right) -->[ \t]*$")

// readImageBlock recognizes a standalone image. A Markdown comment stores
// its layout and is invisible in readers that do not apply it.
func readImageBlock(src string) (imageBlock, bool) {
	plain := strings.TrimSpace(src)
	if !strings.HasPrefix(plain, "![") {
		return imageBlock{}, false
	}
	out := imageBlock{layout: imageLayout{align: "center"}}
	if match := imageLayoutSuffix.FindStringSubmatchIndex(plain); match != nil {
		width, _ := strconv.Atoi(plain[match[2]:match[3]])
		if width > 100 {
			return imageBlock{}, false
		}
		out.layout = imageLayout{width: width, align: plain[match[4]:match[5]]}
		plain = plain[:match[0]]
	}
	out.markdown = plain
	rendered := readableSrc(plain)
	d := parser.Parse(rendered)
	for i := range d.Children(0) {
		if d.Block(i).Kind != parser.Paragraph {
			break
		}
		in := d.Inlines(i)
		if len(in) > 0 && in[0].Kind == parser.Image && !in[0].Pending &&
			in[0].Next == len(in) && in[0].End == len(rendered) {
			out.address = in[0].Dest
			out.title = in[0].Title
			out.alt = parser.PlainText(in[1:])
			return out, true
		}
		break
	}
	return imageBlock{}, false
}

func (e *Editor) imageLayoutMenu(m *ui.Menu, i int) {
	b, ok := e.doc.Block(i)
	if !ok || b.Kind != parser.Paragraph {
		return
	}
	picture, ok := readImageBlock(e.doc.Source()[b.Start:b.End])
	if !ok {
		return
	}
	m.Separator()
	m.Submenu(locales.ImageSize(), func(s *ui.Menu) {
		for _, width := range []int{0, 25, 50, 75, 100} {
			label := fmt.Sprintf("%d%%", width)
			if width == 0 {
				label = locales.ImageNaturalWidth()
			}
			if s.Item(label).Checked(picture.layout.width == width).Chosen() {
				e.setImageLayout(i, imageLayout{width, picture.layout.align})
			}
		}
	})
	m.Submenu(locales.ImageAlignment(), func(s *ui.Menu) {
		for _, option := range []struct{ align, label string }{
			{"left", locales.ImageAlignLeft()}, {"center", locales.ImageAlignCenter()}, {"right", locales.ImageAlignRight()},
		} {
			if s.Item(option.label).Checked(picture.layout.align == option.align).Chosen() {
				e.setImageLayout(i, imageLayout{picture.layout.width, option.align})
			}
		}
	})
	if m.Item(locales.ImageEditSource()).Chosen() {
		e.Activate(i)
	}
}

func (e *Editor) setImageLayout(i int, layout imageLayout) {
	e.Commit()
	e.applyTo(i, func(src string) string {
		picture, ok := readImageBlock(src)
		if !ok || layout == picture.layout {
			return src
		}
		if layout.width == 0 && layout.align == "center" {
			return picture.markdown
		}
		return fmt.Sprintf("%s <!-- paperly:image width=%d align=%s -->", picture.markdown, layout.width, layout.align)
	})
}

// drawImageBlock is shared by the editor preview and the PDF renderer.
func (e *Editor) drawImageBlock(c *ui.Context, p imageBlock) {
	align := ui.Center
	switch p.layout.align {
	case "left":
		align = ui.Start
	case "right":
		align = ui.End
	}
	available := e.printWidth
	if available <= 0 {
		available = e.measure()
	}
	row := ui.Row(c).AlignSelf(ui.Stretch).Justify(align).Padding(2, 0)
	interactive := e.printWidth == 0 && !e.selecting(c)
	if interactive {
		row.OnClick(func() { e.zoomAddr = p.address })
	}
	row.Children(func() {
		src := e.imageForView(c, p.address)
		w, h := ui.ImageSize(src)
		if w <= 0 || h <= 0 {
			label := p.alt
			if label == "" {
				label = locales.Image()
			}
			// The URL stays in the Markdown, including when the image fails
			// to load. Do not expose URL query strings in the fallback.
			card := ui.Row(c).MaxWidth(available).Padding(6, 10).Radius(4).Background(c.Theme().Surface)
			card.Role(ui.RoleImage).Label(label).Children(func() {
				ui.Text(c, label).FontSize(e.ui.FontSize).TextColor(c.Theme().TextMuted)
			})
			return
		}
		width := min(w, available)
		if p.layout.width > 0 {
			width = available * float32(p.layout.width) / 100
		}
		el := ui.Image(c, src).Size(width, width*h/w).Radius(4).Role(ui.RoleImage).Label(p.alt).Shrink(0)
		if interactive && p.title != "" {
			el.Tooltip(p.title)
		}
	})
}
