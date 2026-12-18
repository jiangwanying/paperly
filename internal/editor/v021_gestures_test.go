package editor

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"paperly/internal/doc"
)

func TestReverseDragReplacesTheSameText(t *testing.T) {
	selectAndReplace := func(t *testing.T, reverse bool) (doc.Span, string) {
		t.Helper()
		ed := New(doc.New(selDoc), NewShared())
		tt := ui.NewTester(ed.View, 860, 700)
		tt.Frame()
		tt.Frame()
		first := gestureText(t, tt, "第一段，开头在这里，结尾在那里。")
		last := gestureText(t, tt, "第三段，选区的另一端在这里。")
		if reverse {
			first, last = last, first
		}
		tt.Press(first.X+first.W/4, first.Y+first.H/2)
		tt.Move(last.X+last.W/4, last.Y+last.H/2)
		tt.Release(last.X+last.W/4, last.Y+last.H/2)
		tt.Frame()
		r := ed.pageEdit.rangeAt
		if r == nil || !strings.Contains(selDoc[r.span.Start:r.span.End], "第二段，中间隔了一段。") {
			t.Fatalf("selection missed the middle paragraph: %+v", r)
		}
		tt.Type("换")
		tt.Frame()
		return r.span, ed.doc.Source()
	}
	forward, want := selectAndReplace(t, false)
	reverse, got := selectAndReplace(t, true)
	if reverse != forward || got != want {
		t.Fatalf("drag from bottom chose %v and produced %q, want %v and %q", reverse, got, forward, want)
	}
}

func TestShiftSelectionCrossesParagraphBoundary(t *testing.T) {
	const source = "第一排中文字。\n\n第二排中文字。\n\n第三排保留。"
	ed := New(doc.New(source), NewShared())
	tt := ui.NewTester(ed.View, 860, 700)
	tt.Frame()
	tt.Frame()
	first := gestureText(t, tt, "第一排中文字。")
	// Alt click sets a caret in the preview without opening the block editor.
	tt.ClickAtWith(ui.Alt, first.X+48, first.Y+first.H/2)
	tt.Frame()
	if ed.Editing() {
		t.Fatal("click opened the block editor")
	}
	// Select a character first, then extend vertically into the next block.
	tt.Key(ui.Shift, ui.KeyRight)
	tt.Frame()
	firstRange := ed.pageEdit.rangeAt
	if firstRange == nil {
		t.Fatal("Shift+Right did not make an editable selection")
	}
	tt.Key(ui.Shift, ui.KeyDown)
	tt.Frame()
	r := ed.pageEdit.rangeAt
	boundary := strings.Index(source, "\n\n")
	if r == nil || r.span.Start != firstRange.span.Start || r.span.End <= boundary+2 {
		t.Fatalf("Shift+Down did not extend the same anchor across paragraphs: first=%+v, current=%+v", firstRange, r)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if got, want := ed.doc.Source(), source[:r.span.Start]+source[r.span.End:]; got != want {
		t.Fatalf("deleting keyboard selection produced %q, want %q", got, want)
	}
}

func TestDragSelectionSurvivesScrollingAcrossViewports(t *testing.T) {
	paragraphs := make([]string, 85)
	for i := range paragraphs {
		paragraphs[i] = fmt.Sprintf("第 %02d 段，文档内容在这里。", i)
	}
	source := strings.Join(paragraphs, "\n\n")
	ed := New(doc.New(source), NewShared())
	tt := ui.NewTester(ed.View, 860, 320)
	tt.Frame()
	tt.Frame()
	tt.Frame()
	const firstIndex, lastIndex = 2, 38
	if !ed.culled(lastIndex) {
		t.Fatal("destination was already laid out, so this would not test a drag across culled blocks")
	}
	first := gestureText(t, tt, paragraphs[firstIndex])
	x := first.X + 52
	tt.Press(x, first.Y+first.H/2)
	tt.Move(x, 310)
	for range 150 {
		if ed.tops[lastIndex]-ed.scroll.Y < 230 {
			break
		}
		tt.Advance(time.Second / 60)
	}
	last := gestureText(t, tt, paragraphs[lastIndex])
	if last.Y < 0 || last.Y+last.H > 320 {
		t.Fatalf("destination did not scroll into view: %+v, scroll=%+v", last, ed.scroll)
	}
	tt.Move(x, last.Y+last.H/2)
	tt.Release(x, last.Y+last.H/2)
	tt.Frame()
	r := ed.pageEdit.rangeAt
	if r == nil || !strings.Contains(source[r.span.Start:r.span.End], paragraphs[20]) ||
		r.span.Start <= strings.Index(source, paragraphs[firstIndex]) ||
		r.span.End <= strings.Index(source, paragraphs[lastIndex]) ||
		r.span.End >= strings.Index(source, paragraphs[lastIndex])+len(paragraphs[lastIndex]) {
		t.Fatalf("scrolling lost a drag endpoint: %+v, selection has %d parts", r, ed.pageSel)
	}
	tt.Type("跨屏替换")
	tt.Frame()
	if got, want := ed.doc.Source(), source[:r.span.Start]+"跨屏替换"+source[r.span.End:]; got != want {
		t.Fatalf("cross-viewport replacement produced %q, want %q", got, want)
	}
}

func gestureText(t *testing.T, tt *ui.Tester, text string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(text)
	if !ok {
		t.Fatalf("could not find %q in the preview", text)
	}
	return r
}

func TestInitialShiftGestureSelectsAcrossParagraphs(t *testing.T) {
	const source = "第一排中文字。\n\n第二排中文字。\n\n第三排保留。"
	for _, tc := range []struct {
		name    string
		click   bool
		reverse bool
	}{
		{name: "Shift-Down"},
		{name: "Shift-Up", reverse: true},
		{name: "Shift-click", click: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ed := New(doc.New(source), NewShared())
			tt := ui.NewTester(ed.View, 860, 700)
			tt.Frame()
			tt.Frame()
			first := gestureText(t, tt, "第一排中文字。")
			last := gestureText(t, tt, "第二排中文字。")
			anchor, head := first, last
			key := ui.KeyDown
			if tc.reverse {
				anchor, head = last, first
				key = ui.KeyUp
			}
			tt.ClickAtWith(ui.Alt, anchor.X+48, anchor.Y+anchor.H/2)
			if tc.click {
				tt.ClickAtWith(ui.Shift, head.X+48, head.Y+head.H/2)
			} else {
				tt.Key(ui.Shift, key)
			}
			tt.Frame()
			r := ed.pageEdit.rangeAt
			boundary := strings.Index(source, "\n\n")
			if r == nil || r.span.Start <= 0 || r.span.Start >= boundary || r.span.End <= boundary+2 {
				t.Fatalf("initial gesture did not create an editable range: %+v, %d selected parts", r, ed.pageSel)
			}
			tt.Key(0, ui.KeyBackspace)
			tt.Frame()
			if got, want := ed.doc.Source(), source[:r.span.Start]+source[r.span.End:]; got != want {
				t.Fatalf("deleting keyboard selection produced %q, want %q", got, want)
			}
		})
	}
}

func TestShiftRightKeepsEmojiWhole(t *testing.T) {
	const text = "A😀BCDEF"
	ed := New(doc.New(text+"\n\n保留这一段。"), NewShared())
	tt := ui.NewTester(ed.View, 860, 700)
	tt.Frame()
	tt.Frame()
	line := gestureText(t, tt, text)
	tt.ClickAtWith(ui.Alt, line.X+1, line.Y+line.H/2)
	for _, want := range []string{"A", "A😀", "A😀B"} {
		tt.Key(ui.Shift, ui.KeyRight)
		tt.Frame()
		r := ed.pageEdit.rangeAt
		if r == nil {
			t.Fatalf("Shift+Right did not create an editable range at %q", want)
		}
		if got := ed.doc.Source()[r.span.Start:r.span.End]; got != want {
			t.Fatalf("Shift+Right selected %q, want %q", got, want)
		}
	}
}

func TestShiftClickExtendsExistingDrag(t *testing.T) {
	e := New(doc.New(selDoc), NewShared())
	tt := ui.NewTester(e.View, 860, 700)
	tt.Frame()
	tt.Frame()
	first := gestureText(t, tt, "第一段，开头在这里，结尾在那里。")
	middle := gestureText(t, tt, "第二段，中间隔了一段。")
	last := gestureText(t, tt, "第三段，选区的另一端在这里。")
	x := first.X + 48
	tt.Press(x, first.Y+first.H/2)
	tt.Move(middle.X+48, middle.Y+middle.H/2)
	tt.Release(middle.X+48, middle.Y+middle.H/2)
	tt.Frame()
	before := e.pageEdit.rangeAt
	if before == nil {
		t.Fatal("initial drag didn't select")
	}
	tt.ClickAtWith(ui.Shift, last.X+48, last.Y+last.H/2)
	tt.Frame()
	after := e.pageEdit.rangeAt
	if after == nil || after.span.Start != before.span.Start || after.span.End <= before.span.End {
		t.Fatalf("shift click before=%+v after=%+v page=%+v", before, after, e.pageEdit)
	}
}
