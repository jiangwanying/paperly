package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"paperly/internal/doc"
	"paperly/locales"
)

func TestTableToolbarUsesCurrentCell(t *testing.T) {
	e := New(doc.New(tableSrc), NewShared())
	e.Activate(0)
	tt := ui.NewTester(e.View, 800, 560)
	tt.Frame()
	tt.Frame()
	// Moving focus into the second data row must also move toolbar actions.
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Type("改")
	tt.Frame()
	before := e.doc.Source()
	if e.tbl.currentR != 1 || e.tbl.currentC != 1 {
		t.Fatalf("current cell %d,%d", e.tbl.currentR, e.tbl.currentC)
	}
	if err := tt.Click(locales.TableAlignRight()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(e.doc.Source(), "| --- | --: |") || !strings.Contains(e.doc.Source(), "⌘B改") {
		t.Fatalf("alignment lost a cell: %q", e.doc.Source())
	}
	e.Undo()
	tt.Frame()
	if e.doc.Source() != before {
		t.Fatal("alignment did not undo by itself")
	}
	// Header insert-above keeps the existing header.
	e.tbl.currentR, e.tbl.currentC = 0, 0
	tt.Frame()
	if err := tt.Click(locales.TableRows()); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(locales.TableRowAbove()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.HasPrefix(e.doc.Source(), "| 功能 | 快捷键 |") || len(e.tbl.rows) != 4 {
		t.Fatalf("row insertion replaced the header: %q", e.doc.Source())
	}
}

func TestNestedListTabAndReturn(t *testing.T) {
	const src = "- 父项\n- 子项\n- 末项"
	e := New(doc.New(src), NewShared())
	e.Activate(0)
	e.focusItem(1, true)
	tt := ui.NewTester(e.View, 800, 560)
	tt.Frame()
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	want := "- 父项\n    - 子项\n- 末项"
	if e.doc.Source() != want || e.itemLine != 1 {
		t.Fatalf("indent %q item %d", e.doc.Source(), e.itemLine)
	}
	tt.Type("中文")
	tt.Frame()
	if e.doc.Source() != "- 父项\n    - 子项中文\n- 末项" {
		t.Fatalf("typing lost indentation %q", e.doc.Source())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Type("下一项")
	tt.Frame()
	if !strings.Contains(e.doc.Source(), "    - 子项中文\n    - 下一项") {
		t.Fatalf("return lost hierarchy: %q", e.doc.Source())
	}
	tt.Key(ui.Shift, ui.KeyTab)
	tt.Frame()
	if !strings.Contains(e.doc.Source(), "\n- 下一项\n- 末项") {
		t.Fatalf("outdent did not promote item: %q", e.doc.Source())
	}
}

func TestListIndentMovesSubtree(t *testing.T) {
	src := "- 父项\n- 分支\n    - 孙项\n- 后项"
	at := doc.RuneLen("- 父项\n- 分支")
	change, ok := listIndent(src, at, at, false)
	if !ok || change.text != "- 父项\n    - 分支\n        - 孙项\n- 后项" || change.a != change.b {
		t.Fatalf("subtree indentation %+v", change)
	}
	back, _ := listIndent(change.text, change.a, change.b, true)
	if back.text != src {
		t.Fatalf("outdent %+v", back)
	}
}

func TestCodeLanguageAndIndent(t *testing.T) {
	for _, fence := range []string{strings.Repeat(string(rune(96)), 4), "~~~"} {
		initial := fence + "go\nfunc main() {}\nprintln(\"中文\")\n" + fence
		e := New(doc.New(initial+"\n\n后文"), NewShared())
		e.Activate(0)
		tt := ui.NewTester(e.View, 820, 590)
		tt.Frame()
		tt.Frame()
		if !tt.HasText(locales.CodeLanguage()) {
			t.Fatal("missing language selector")
		}
		e.setCodeLanguage("Python")
		tt.Frame()
		if !strings.HasPrefix(e.doc.Source(), fence+"python\n") || !strings.HasSuffix(e.doc.Source(), "\n\n后文") {
			t.Fatalf("changing language damaged fences or adjacent text: %q", e.doc.Source())
		}
		e.Undo()
		tt.Frame()
		e.selectionAfter = &textSelection{doc.RuneLen(fence + "go\n"), doc.RuneLen(fence + "go\nfunc main() {}\nprintln(\"中文\")")}
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		if !strings.Contains(e.doc.Source(), "\n    func main() {}\n    println(\"中文\")\n") {
			t.Fatalf("code indentation: %q", e.doc.Source())
		}
		tt.Key(ui.Shift, ui.KeyTab)
		tt.Frame()
		if e.doc.Source() != initial+"\n\n后文" {
			t.Fatalf("code outdent: %q", e.doc.Source())
		}
	}
}

func TestCodeReturnAutoIndent(t *testing.T) {
	fence := strings.Repeat(string(rune(96)), 3)
	src := fence + "go\nfunc main() {}\n" + fence
	e := New(doc.New(src), NewShared())
	e.Activate(0)
	tt := ui.NewTester(e.View, 820, 590)
	tt.Frame()
	e.selectionAfter = &textSelection{doc.RuneLen(fence + "go\nfunc main() {"), doc.RuneLen(fence + "go\nfunc main() {")}
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Type("println(\"中文\")")
	tt.Frame()
	if got := e.doc.Source(); got != fence+"go\nfunc main() {\n    println(\"中文\")\n}\n"+fence {
		t.Fatalf("code return %q", got)
	}
}

func TestTypingPairsAndLiteralInput(t *testing.T) {
	t.Run("brackets", func(t *testing.T) {
		e := New(doc.New(""), NewShared())
		e.StartParagraph()
		tt := ui.NewTester(e.View, 700, 440)
		tt.Frame()
		tt.Frame()
		tt.Type("(")
		tt.Frame()
		if e.doc.Source() != "()" {
			t.Fatalf("pair not saved: %q", e.doc.Source())
		}
		tt.Type("中文")
		tt.Frame()
		tt.Type(")")
		tt.Frame()
		if e.doc.Source() != "(中文)" {
			t.Fatalf("closer duplicated: %q", e.doc.Source())
		}
		tt.Type("!")
		tt.Frame()
		if e.doc.Source() != "(中文)!" {
			t.Fatalf("caret stayed inside pair: %q", e.doc.Source())
		}
	})
	t.Run("markdownSelection", func(t *testing.T) {
		e := New(doc.New("中文文本"), NewShared())
		e.Activate(0)
		tt := ui.NewTester(e.View, 700, 440)
		tt.Frame()
		e.selectionAfter = &textSelection{0, 4}
		tt.Frame()
		tt.Type("*")
		tt.Frame()
		if e.doc.Source() != "*中文文本*" {
			t.Fatalf("selection wasn't wrapped: %q", e.doc.Source())
		}
		tt.Type("*")
		tt.Frame()
		if e.doc.Source() != "**中文文本**" {
			t.Fatalf("selection wasn't retained for bold: %q", e.doc.Source())
		}
	})
	t.Run("emptyPairBackspace", func(t *testing.T) {
		e := New(doc.New(""), NewShared())
		e.StartParagraph()
		tt := ui.NewTester(e.View, 700, 440)
		tt.Frame()
		tt.Type("[")
		tt.Frame()
		tt.Key(0, ui.KeyBackspace)
		tt.Frame()
		if e.doc.Source() != "" {
			t.Fatalf("empty closer remained: %q", e.doc.Source())
		}
	})
	t.Run("pasteAndComposition", func(t *testing.T) {
		e := New(doc.New(""), NewShared())
		e.StartParagraph()
		tt := ui.NewTester(e.View, 700, 440)
		tt.Frame()
		tt.SetClipboard("(")
		tt.Command("paste")
		tt.Frame()
		if e.doc.Source() != "(" {
			t.Fatalf("paste was changed: %q", e.doc.Source())
		}
		tt.Compose("中文", 2)
		tt.Frame()
		tt.Type("中文")
		tt.Frame()
		if e.doc.Source() != "(中文" {
			t.Fatalf("IME commit changed: %q", e.doc.Source())
		}
	})
}

func TestIndentCRLFPreservesSelection(t *testing.T) {
	src := "标题\r\n一行\r\n二行\r\n结尾"
	a, b := doc.RuneLen("标题\r\n"), doc.RuneLen("标题\r\n一行\r\n二行\r\n")
	change := indentLines(src, a, b, false, 0, len(src))
	if change.text != "标题\r\n    一行\r\n    二行\r\n结尾" {
		t.Fatalf("line endings changed %q", change.text)
	}
	back := indentLines(change.text, change.a, change.b, true, 0, len(change.text))
	if back.text != src {
		t.Fatalf("selection not stable after outdent %+v", back)
	}
}

func TestLanguagePickerChangesFenceThroughUI(t *testing.T) {
	fence := strings.Repeat(string(rune(96)), 3)
	initial := fence + "go\n中文代码\n" + fence
	e := New(doc.New(initial), NewShared())
	e.Activate(0)
	tt := ui.NewTester(e.View, 840, 660)
	tt.Frame()
	tt.Frame()
	var picker ui.Rect
	for _, control := range tt.AccessAll() {
		if control.Name == locales.CodeLanguage() && control.Focusable {
			picker = control.Bounds
			break
		}
	}
	if picker.W == 0 {
		t.Fatalf("language selector is not accessible: %+v", tt.AccessAll())
	}
	tt.ClickAt(picker.X+picker.W/2, picker.Y+picker.H/2)
	tt.Frame()
	// Home selects the first language option, which is plain text.
	tt.Key(0, ui.KeyHome)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if e.doc.Source() != fence+"\n中文代码\n"+fence {
		t.Fatalf("choosing plain text did not update only the language: %q (options %v)", e.doc.Source(), tt.Texts())
	}
	e.Undo()
	tt.Frame()
	if e.doc.Source() != initial {
		t.Fatal("language change did not undo")
	}
}

func TestTableToolbarPreservesCRLFAndUndo(t *testing.T) {
	initial := strings.ReplaceAll(tableSrc, "\n", "\r\n") + "\r\n\r\n后文\r\n"
	e := New(doc.New(initial), NewShared())
	e.Activate(0)
	tt := ui.NewTester(e.View, 800, 560)
	tt.Frame()
	tt.Frame()
	if err := tt.Click(locales.TableAlignCenter()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	want := strings.Replace(initial, "| --- | :-: |", "| :-: | :-: |", 1)
	if e.doc.Source() != want {
		t.Fatalf("table rebuilt line endings or changed other content: %q", e.doc.Source())
	}
	e.Undo()
	if e.doc.Source() != initial {
		t.Fatal("table alignment did not restore original bytes")
	}
}

func TestCodeIndentKeepsCRLFFence(t *testing.T) {
	fence := "~~~"
	s := fence + "python\r\n    if ready:\r\n        run()\r\n" + fence
	a := doc.RuneLen(fence + "python\r\n")
	b := doc.RuneLen(fence + "python\r\n    if ready:\r\n        run()\r\n")
	change, ok := codeIndent(s, a, b, true)
	if !ok || change.text != fence+"python\r\nif ready:\r\n    run()\r\n"+fence {
		t.Fatalf("CRLF code indentation changed the fence: %+v", change)
	}
}

func TestSourcePairsAndIndentUndo(t *testing.T) {
	e := New(doc.New("中文\n末尾"), NewShared())
	e.ToggleSource()
	tt := ui.NewTester(e.View, 700, 460)
	tt.Frame()
	tt.Frame()
	e.sourceSelection = &textSelection{0, 2}
	tt.Frame()
	tt.Type("（")
	tt.Frame()
	if e.doc.Source() != "（中文）\n末尾" {
		t.Fatalf("source wrapping: %q", e.doc.Source())
	}
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if e.doc.Source() != "    （中文）\n末尾" || e.sourceText != e.doc.Source() {
		t.Fatalf("source indentation lost synchronization: %q", e.doc.Source())
	}
	e.Undo()
	tt.Frame()
	if e.doc.Source() != "（中文）\n末尾" {
		t.Fatalf("undo also removed wrapped text: %q", e.doc.Source())
	}
}

func TestInlineCodeMarkerWrapAndLiteralFence(t *testing.T) {
	fence := strings.Repeat(string(rune(96)), 3)
	for _, text := range []string{fence, "- ", "* plain list", "I'm typing", "x := ()", "中文🙂"} {
		e := New(doc.New(""), NewShared())
		e.StartParagraph()
		tt := ui.NewTester(e.View, 700, 440)
		tt.Frame()
		tt.Type(text)
		tt.Frame()
		if e.doc.Source() != text {
			t.Errorf("literal input changed %q into %q", text, e.doc.Source())
		}
	}
}

func TestListIndentFindsActualParent(t *testing.T) {
	for _, tc := range []struct {
		src  string
		at   int
		want string
	}{
		{"- 父\n    - 第一个子项", doc.RuneLen("- 父\n    - 第一个子项"), "- 父\n    - 第一个子项"},
		{"10000. 父项\n10001. 后项", doc.RuneLen("10000. 父项\n10001. 后项"), "10000. 父项\n       10001. 后项"},
	} {
		change, ok := listIndent(tc.src, tc.at, tc.at, false)
		if !ok || change.text != tc.want {
			t.Errorf("indent %q gave %+v", tc.src, change)
		}
		if change.text != tc.src {
			back, _ := listIndent(change.text, change.a, change.b, true)
			if back.text != tc.src {
				t.Fatalf("outdent did not find long-marker parent: %+v", back)
			}
		}
	}
}

func TestPairingResumesAfterIMECommit(t *testing.T) {
	e := New(doc.New(""), NewShared())
	e.StartParagraph()
	tt := ui.NewTester(e.View, 700, 460)
	tt.Frame()
	tt.Compose("中文", 2)
	tt.Frame()
	tt.Type("中文")
	tt.Frame()
	tt.Type(" ")
	tt.Frame()
	tt.Type("(")
	tt.Frame()
	if e.doc.Source() != "中文 ()" {
		t.Fatalf("pairing did not resume after IME: %q", e.doc.Source())
	}
}

func TestEmptyNestedItemReturnOutdents(t *testing.T) {
	e := New(doc.New("- 父项\n    - \n- 后项"), NewShared())
	e.Activate(0)
	e.focusItem(1, true)
	tt := ui.NewTester(e.View, 700, 460)
	tt.Frame()
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if e.doc.Source() != "- 父项\n- \n- 后项" || e.itemLine != 1 {
		t.Fatalf("empty nested item didn't move out one level: %q (item %d)", e.doc.Source(), e.itemLine)
	}
}
