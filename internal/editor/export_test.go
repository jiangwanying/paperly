package editor

import (
	"image"
	"slices"
	"strings"
	"testing"
)

// A long document is cut into pages, each as wide and as tall as the page
// asks, and the pages hold every block exactly once.
func TestExportPages(t *testing.T) {
	src := "# 标题\n\n" + strings.Repeat("这一段文字用来把页面填满，反复写几遍就有长度了。\n\n", 40)
	ex, err := NewExporter(src, "", NewShared(), PageOptions{Width: 600, Height: 320, Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	if ex.Pages() < 3 {
		t.Fatalf("%d pages for a document this long", ex.Pages())
	}
	next := 0
	for i := 0; i < ex.Pages(); i++ {
		p := ex.Page(i)
		if p.From != next {
			t.Errorf("page %d starts at block %d, want %d", i, p.From, next)
		}
		next = p.To
		if b := p.Image.Bounds(); b.Dx() != 600 || b.Dy() != 320 {
			t.Errorf("page %d is %v", i, b)
		}
	}
	if next != ex.e.doc.Len() {
		t.Errorf("laid out %d of %d blocks", next, ex.e.doc.Len())
	}
}

// The page a heading stands on carries it, for the PDF's bookmarks.
func TestExportKeepsHeadings(t *testing.T) {
	src := "# 第一章\n\n正文。\n\n## 小节\n\n又一段正文。\n"
	ex, err := NewExporter(src, "", NewShared(), PageOptions{Width: 600, Height: 400, Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	if ex.Pages() != 1 {
		t.Fatalf("%d pages", ex.Pages())
	}
	var got []string
	for _, h := range ex.Page(0).Heading {
		got = append(got, h.Text)
	}
	if len(got) != 2 || got[0] != "第一章" || got[1] != "小节" {
		t.Errorf("the headings are %v", got)
	}
}

// A page that cannot hold what it drew still draws its blocks whole: the
// cut is between blocks, never through a line.
func TestExportCutsBetweenBlocks(t *testing.T) {
	src := strings.Repeat("短段落。\n\n", 30)
	ex, err := NewExporter(src, "", NewShared(), PageOptions{Width: 500, Height: 160, Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	if ex.Pages() < 2 {
		t.Fatalf("%d pages: nothing was cut", ex.Pages())
	}
	for i := 0; i < ex.Pages(); i++ {
		p := ex.Page(i)
		if p.To <= p.From {
			t.Errorf("page %d holds no block: %d..%d", i, p.From, p.To)
		}
	}
}

// Compare the ink in reading order with a single, tall reference page.
// Counting pages alone would miss a repeated first page or a lost last row.
func TestExportOversizedBlock(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		scale     float32
	}{
		{"paragraph", strings.Repeat("Readable words wrap here, across several lines. ", 13) + "THE END", 1},
		{"code", "```go\n" + strings.Repeat("var n = 123\n", 23) + "// last line\n```", 2},
		{"table", "| first | second |\n| --- | --- |\n" + strings.Repeat("| Hello | row |\n", 13) + "| last | end |\n", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const referenceHeight = 1400
			render := func(height float32) []string {
				t.Helper()
				ex, err := NewExporter(tc.src, "", NewShared(), PageOptions{Width: 300, Height: height, Scale: tc.scale})
				if err != nil {
					t.Fatal(err)
				}
				if ex.e.doc.Len() != 1 || (ex.Pages() == 1) != (height == referenceHeight) {
					t.Fatalf("%d blocks, %d pages at height %.0f; measured %v", ex.e.doc.Len(), ex.Pages(), height, ex.e.heights)
				}
				var rows []string
				for i := 0; i < ex.Pages(); i++ {
					p := ex.Page(i)
					if p.From != 0 || p.To != 1 {
						t.Fatalf("unexpected blocks %d..%d", p.From, p.To)
					}
					img := p.Image.(*image.RGBA)
					for y := 0; y < img.Bounds().Dy(); y++ {
						var row []byte
						for x := 0; x < img.Bounds().Dx(); x++ {
							c := img.RGBAAt(x, y)
							if min(c.R, c.G, c.B) < 150 {
								if i > 0 && y == 0 {
									t.Errorf("page %d starts in the middle of a line", i+1)
								}
								row = append(row, byte(x>>8), byte(x))
							}
						}
						if len(row) > 0 {
							rows = append(rows, string(row))
						}
					}
				}
				return rows
			}
			want, got := render(referenceHeight), render(147.75)
			if len(want) == 0 || !slices.Equal(got, want) {
				t.Fatalf("paged output differs from the reference (%d vs %d rows of ink)", len(got), len(want))
			}
		})
	}
}

func TestExportLongHeadingOnce(t *testing.T) {
	title := strings.Repeat("Heading ", 20) + "end"
	ex, err := NewExporter("# "+title+"\n\n## Next\n", "", NewShared(), PageOptions{Width: 300, Height: 210})
	if err != nil {
		t.Fatal(err)
	}
	if ex.Pages() < 2 {
		t.Fatal("heading should span pages")
	}
	var headings []PageHeading
	for i := range ex.Pages() {
		p := ex.Page(i)
		if i == 0 && len(p.Heading) != 1 {
			t.Fatal("missing first bookmark")
		}
		headings = append(headings, p.Heading...)
	}
	if !slices.Equal(headings, []PageHeading{{title, 1}, {"Next", 2}}) {
		t.Fatalf("bookmarks: %v", headings)
	}
}
