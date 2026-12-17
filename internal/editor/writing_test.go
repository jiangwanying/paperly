package editor

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"paperly/internal/doc"
	"paperly/locales"
)

func TestTaskTogglePreservesOtherSource(t *testing.T) {
	for _, lineEnd := range []string{"\n", "\r\n"} {
		src := strings.Join([]string{
			"# 标题", "", "```md", "- [ ] 例子", "```", "",
			"- [ ] 一级任务", "  - [X] 子任务", "", "> 1. [ ] 引用内任务", "",
		}, lineEnd)
		e := New(doc.New(src), NewShared())
		e.findText = "引用内"
		e.OpenFind(false)
		tt := ui.NewTester(e.View, 860, 740)
		tt.Frame()
		tt.Frame()
		for _, task := range []struct{ label, prev, next string }{
			{"子任务", "[X] 子任务", "[ ] 子任务"},
			{"引用内任务", "[ ] 引用内任务", "[x] 引用内任务"},
			{"一级任务", "[ ] 一级任务", "[x] 一级任务"},
		} {
			before := e.Doc().Source()
			box := taskBounds(t, tt, task.label)
			tt.ClickAt(box.X+box.W/2, box.Y+box.H/2)
			tt.Frame()
			want := strings.Replace(before, task.prev, task.next, 1)
			if got := e.Doc().Source(); got != want || e.Editing() {
				t.Fatalf("click %q active %v box %+v\ngot  %q\nwant %q", task.label, e.Active(), box, got, want)
			}
			e.Undo()
			tt.Frame()
			if e.Doc().Source() != before {
				t.Fatal("toggle was not undone on its own")
			}
			e.Redo()
			tt.Frame()
			if e.Doc().Source() != want {
				t.Fatal("toggle was not restored")
			}
		}
	}
}

func TestTaskToggleWhileEditingSibling(t *testing.T) {
	src := "- [ ] 左\n- [ ] 右"
	e := New(doc.New(src), NewShared())
	e.Activate(0)
	tt := ui.NewTester(e.View, 700, 500)
	tt.Frame()
	tt.Frame()
	box := taskBounds(t, tt, "右")
	tt.ClickAt(box.X+box.W/2, box.Y+box.H/2)
	tt.Frame()
	if e.Doc().Source() != "- [ ] 左\n- [x] 右" {
		t.Fatalf("sibling checkbox changed the wrong item: %q (active %v line %v, box %+v)", e.Doc().Source(), e.active, e.itemLine, box)
	}
}

func taskBounds(t *testing.T, tt *ui.Tester, name string) ui.Rect {
	t.Helper()
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleCheckBox && strings.NewReplacer("<mark>", "", "</mark>", "").Replace(a.Name) == name && !a.ReadOnly {
			return a.Bounds
		}
	}
	t.Fatalf("missing accessible task %q: %v", name, tt.Texts())
	return ui.Rect{}
}

func TestInsertTableAtEditingPosition(t *testing.T) {
	const src = "第一段\n\n第二段"
	e := New(doc.New(src), NewShared())
	e.Activate(0)
	e.InsertTable()
	want := "第一段\n\n" + locales.InsertTableTemplate() + "\n\n第二段"
	if e.Doc().Source() != want || !e.tbl.on || e.Active() != 1 {
		t.Fatalf("inserted at wrong place or not editable: %q, block %d", e.Doc().Source(), e.Active())
	}
	e.Undo()
	if e.Doc().Source() != src {
		t.Fatalf("undo did not remove the table: %q", e.Doc().Source())
	}
	e.ToggleSource()
	e.sourceHead = 1
	e.InsertTable()
	if e.Doc().Source() != want || !e.Source() || e.Editing() || e.sourceText != want {
		t.Fatalf("source-mode table insertion failed: %q", e.Doc().Source())
	}
}

func TestWritingModesStayInTheirWindow(t *testing.T) {
	sh := NewShared()
	sh.Theme = "light"
	const docText = "第一段\n\n第二段待编辑\n\n第三段"
	e := New(doc.New(docText), sh)
	other := New(doc.New(docText), sh)
	tt := ui.NewTester(e.View, 800, 480)
	tt.Frame()
	e.Activate(1)
	tt.Frame()
	if r, ok := tt.Find("第一段"); !ok {
		t.Fatal("first paragraph is missing")
	} else {
		darkest := func() uint32 {
			dark := uint32(65535)
			img := tt.Image()
			for y := int(r.Y); y < int(r.Y+r.H); y++ {
				for x := int(r.X); x < int(r.X+r.W); x++ {
					red, _, _, _ := img.At(x, y).RGBA()
					dark = min(dark, red)
				}
			}
			return dark
		}
		before := darkest()
		e.ToggleFocusMode()
		tt.Frame()
		if after := darkest(); after <= before+6000 {
			t.Fatalf("inactive paragraph stayed at the original contrast: %d to %d", before, after)
		}
	}
	e.ToggleTypewriterMode()
	tt.Frame()
	tt.Frame()
	if !e.FocusMode() || !e.TypewriterMode() || other.FocusMode() || other.TypewriterMode() {
		t.Fatal("writing modes are not independent per window")
	}
}

func TestTypewriterFollowsCaretButAllowsManualScroll(t *testing.T) {
	e := New(doc.New(strings.Repeat("一段文字\n\n", 21)+"最后一段"), NewShared())
	tt := ui.NewTester(e.View, 800, 500)
	tt.Frame()
	e.Activate(e.Doc().Len() - 1)
	e.ToggleTypewriterMode()
	tt.Frame()
	tt.Frame()
	b, ok := tt.Find(locales.EditArea())
	if !ok || math.Abs(float64(b.Y+b.H/2-e.pageH/2)) > 22 {
		t.Fatalf("editing at end not centered: %+v, page %.1f scroll %.1f", b, e.pageH, e.scroll.Y)
	}
	y := e.scroll.Y
	e.scroll.Y = max(0, y-95)
	tt.Frame()
	if math.Abs(float64(e.scroll.Y-y)) < 50 {
		t.Fatal("manual scrolling was undone without any caret movement")
	}
	tt.Type("末尾")
	tt.Frame()
	tt.Frame()
	if math.Abs(float64(e.scroll.Y-y)) > 22 || !strings.Contains(e.Doc().Source(), "末尾") {
		t.Fatalf("typing did not follow the caret after scrolling: %.1f, want %.1f", e.scroll.Y, y)
	}
}
