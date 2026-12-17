package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"paperly/internal/doc"
)

func TestSourceHistoryAndReplacements(t *testing.T) {
	const initial = "甲 甲"
	e := New(doc.New(initial), NewShared())
	e.ToggleSource()
	tt := ui.NewTester(e.View, 760, 500)
	tt.Frame()
	tt.Frame()
	tt.Type("乙")
	tt.Frame()
	typed := e.doc.Source()
	if !strings.Contains(typed, "乙") {
		t.Fatalf("typing lost: %q", typed)
	}
	check := func(want string) {
		t.Helper()
		tt.Frame()
		if e.doc.Source() != want || (e.source && (e.sourceText != want || e.editing())) {
			t.Fatalf("doc %q, source %q, active %d, want %q", e.doc.Source(), e.sourceText, e.active, want)
		}
	}
	e.Undo()
	check(initial)
	e.Redo()
	check(typed)
	e.findText, e.replaceText = "甲", "乙"
	e.OpenFind(true)
	e.ReplaceCurrent()
	once := strings.Replace(typed, "甲", "乙", 1)
	check(once)
	if n := e.ReplaceAll(); n != 1 {
		t.Fatalf("replaced %d", n)
	}
	all := strings.ReplaceAll(typed, "甲", "乙")
	check(all)
	e.Undo()
	check(once)
	e.ToggleSource()
	check(once)
	e.Redo()
	check(all)
	e.ToggleSource()
	e.Undo()
	e.Undo()
	check(typed)
	if _, n := e.HitCount(); n != 2 {
		t.Fatalf("stale matches: %d", n)
	}
}

func TestReloadResetsTransientEdits(t *testing.T) {
	for _, mode := range []string{"source", "active", "pending", "table"} {
		t.Run(mode, func(t *testing.T) {
			e := New(doc.New(tableSrc), NewShared())
			e.Activate(0)
			e.tableAddCol(0, true)
			switch mode {
			case "source":
				e.ToggleSource()
			case "pending":
				e.StartParagraph()
			case "active":
				e.Commit()
				e.StartParagraph()
				e.draft = "draft"
				e.sync()
			}
			const disk = "磁盘内容\n"
			e.Reload(disk)
			if e.editing() || e.tbl.on || (e.source && e.sourceText != disk) {
				t.Fatal("stale editing state")
			}
			if e.source {
				e.ToggleSource()
			}
			e.Commit()
			e.Undo()
			if e.doc.Source() != disk {
				t.Fatalf("undo resurrected old text %q", e.doc.Source())
			}
			e.Redo()
			if e.doc.Source() != disk {
				t.Fatalf("redo resurrected old text %q", e.doc.Source())
			}
		})
	}
}

func TestTablePreservesExtraCellsAndRestoresGrid(t *testing.T) {
	const src = "| 姓名 | 年龄 |\n| --- | --- |\n| 张三 | 25 | 北京 |"
	e := New(doc.New(src), NewShared())
	e.Activate(0)
	if !e.tbl.on || len(e.tbl.rows[1]) != 3 || e.tbl.rows[1][2] != "北京" {
		t.Fatalf("missing extra cell: %+v draft=%q", e.tbl, e.draft)
	}
	e.tbl.rows[1][0] = "李四"
	e.tableChanged()
	first := e.doc.Source()
	if !strings.Contains(first, "北京") {
		t.Fatalf("lost city: %q", first)
	}
	e.tableDeleteCol(2)
	e.Undo()
	if e.doc.Source() != first || len(e.tbl.rows[1]) != 3 {
		t.Fatalf("stale grid after undo: %+v", e.tbl)
	}
	e.Redo()
	if len(e.tbl.rows[0]) != 2 {
		t.Fatal("stale grid after redo")
	}
	e.Undo()
	e.tbl.rows[1][1] = "26"
	e.tableChanged()
	if !strings.Contains(e.doc.Source(), "李四 | 26 | 北京") {
		t.Fatalf("editing undid history: %q", e.doc.Source())
	}
}

func TestFormatBeforeCommit(t *testing.T) {
	e := New(doc.New("文字\n"), NewShared())
	e.Activate(0)
	e.selA, e.selB = 0, 2
	e.Bold()
	if e.doc.Source() != "**文字**\n" {
		t.Fatalf("bold was not ready to save: %q", e.doc.Source())
	}
	e.SetHeading(2)
	if e.doc.Source() != "## **文字**\n" {
		t.Fatalf("heading lost: %q", e.doc.Source())
	}
	e.Undo()
	if e.doc.Source() != "**文字**\n" {
		t.Fatalf("undo also removed bold: %q", e.doc.Source())
	}
	e.Commit()
	e.Redo()
	if e.doc.Source() != "## **文字**\n" {
		t.Fatalf("leaving an unchanged block cleared redo: %q", e.doc.Source())
	}
}

func TestDraftKeepsOtherBlocksAndLineEndings(t *testing.T) {
	for _, suffix := range []string{"\n", "\n\n\n", "\r\n", "\n\n第二段\n"} {
		e := New(doc.New("第一段"+suffix), NewShared())
		e.Activate(0)
		e.draft = "改过"
		e.sync()
		e.Commit()
		if got := e.doc.Source(); got != "改过"+suffix {
			t.Errorf("lost suffix %q: %q", suffix, got)
		}
	}
	e := New(doc.New("第一段\n\n第二段\n"), NewShared())
	e.Activate(0)
	e.draft = ""
	e.sync()
	e.draft = "新段落"
	e.sync()
	e.Commit()
	if got := e.doc.Source(); got != "新段落\n\n第二段\n" {
		t.Errorf("retyping first block damaged its neighbour: %q", got)
	}
}

func TestReplaceCurrentSkipsItsReplacement(t *testing.T) {
	e := New(doc.New("ab ab"), NewShared())
	e.findText, e.replaceText = "ab", "abc"
	e.OpenFind(true)
	e.ReplaceCurrent()
	e.ReplaceCurrent()
	if e.doc.Source() != "abc abc" {
		t.Fatalf("repeated the same hit: %q", e.doc.Source())
	}
}

func TestDraftRoundTrip(t *testing.T) {
	for _, text := range []string{"  缩进", "- 空行\n- ", "# 标题", "前半段\n\n后半段", "| A | B |\n| --- | --- |\n| C | D | E |"} {
		e := New(doc.New("原文\n\n保留\n"), NewShared())
		e.Activate(0)
		e.draft = text
		e.sync()
		e.Commit()
		if got := e.doc.Source(); got != text+"\n\n保留\n" {
			t.Errorf("changed after commit: %q want prefix %q", got, text)
		}
	}
}
