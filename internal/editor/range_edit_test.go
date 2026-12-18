package editor

import (
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"paperly/internal/doc"
	"paperly/locales"
)

func TestDragAcrossParagraphsAndReplace(t *testing.T) {
	e := New(doc.New(selDoc), NewShared())
	tt := ui.NewTester(e.View, 860, 800)
	tt.Frame()
	tt.Frame()
	dragSelect(t, e, tt)
	if e.pageEdit.rangeAt == nil || len(e.pageEdit.parts) != 3 {
		t.Fatalf("drag did not make an editable range: %+v", e.pageEdit.parts)
	}
	parts := e.pageEdit.parts
	start := doc.ByteOffset(parts[0].Text, parts[0].Start)
	last := strings.LastIndex(selDoc, parts[2].Text)
	end := last + doc.ByteOffset(parts[2].Text, parts[2].End)
	tt.Type("替换")
	tt.Frame()
	want := selDoc[:start] + "替换" + selDoc[end:]
	if got := e.doc.Source(); got != want {
		t.Fatalf("replaced %q, want %q", got, want)
	}
	if e.active < 0 {
		t.Fatal("replacement did not return to editing")
	}
	e.Undo()
	tt.Frame()
	if e.doc.Source() != selDoc {
		t.Fatal("undo did not restore the original source")
	}
	e.Redo()
	tt.Frame()
	if e.doc.Source() != want {
		t.Fatal("redo did not restore the replacement")
	}
}

func TestPageEditPreservesInlineFragmentsAndCRLF(t *testing.T) {
	src := "Intro **left text**\r\n\r\n```go\r\npackage main\r\n```\r\n\r\n[link right](https://example.com) end\r\n\r\nKeep"
	e := New(doc.New(src), NewShared())
	e.pageEdit.pointer = pagePointer{down: 0, up: 2}
	e.pageEdit.rangeAt = e.mapPageSelection([]ui.SelectedText{
		{ID: 1, Text: "Intro left text", Start: len("Intro left"), End: len("Intro left text")},
		{ID: 2, Text: "link right end", Start: 0, End: len("link ")},
	})
	if !e.replacePageRange("\n\n") {
		t.Fatal("formatted paragraph endpoints did not map")
	}
	want := "Intro **left**\r\n\r\n[right](https://example.com) end\r\n\r\nKeep"
	if got := e.doc.Source(); got != want {
		t.Fatalf("source = %q, want %q", got, want)
	}
}

func TestPageEditRepeatedParagraphs(t *testing.T) {
	original := "重复。\n\n不要改这里。\n\n重复。\n\n替换这段。\n\n重复。"
	e := New(doc.New(original), NewShared())
	tt := ui.NewTester(e.View, 860, 800)
	tt.Frame()
	tt.Frame()
	// All occurrences have the same text. Drag from the second one into
	// the row after it. The first and last occurrence must both survive.
	start, end := 2, 3
	tt.Press(295, e.tops[start]+8)
	tt.Move(300, e.tops[end]+8)
	tt.Release(300, e.tops[end]+8)
	tt.Frame()
	if r := e.pageEdit.rangeAt; r == nil || r.span.Start <= strings.Index(original, "不要改这里。") {
		t.Fatalf("selected the wrong occurrence: %+v, %+v", r, e.pageEdit.parts)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if got := e.doc.Source(); !strings.HasPrefix(got, "重复。\n\n不要改这里。\n\n") || !strings.HasSuffix(got, "\n\n重复。") {
		t.Fatalf("neighboring paragraphs changed: %q", got)
	}
}

func TestCutAndPasteAcrossParagraphs(t *testing.T) {
	e := New(doc.New(selDoc), NewShared())
	tt := ui.NewTester(e.View, 860, 800)
	tt.Frame()
	tt.Frame()
	dragSelect(t, e, tt)
	tt.Command("cut")
	tt.Frame()
	if got := tt.Clipboard(); !strings.Contains(got, "第二段") || strings.Contains(e.doc.Source(), "第二段") {
		t.Fatalf("cut left %q and copied %q", e.doc.Source(), got)
	}
	e.Undo()
	tt.Frame()
	dragSelect(t, e, tt)
	tt.SetClipboard("新的内容")
	tt.Command("paste")
	tt.Frame()
	if got := e.doc.Source(); !strings.Contains(got, "新的内容") || strings.Contains(got, "第二段") {
		t.Fatalf("paste left %q", got)
	}
}

func TestSelectDocumentDuringEditingWithIME(t *testing.T) {
	src := "# 第一段\n\n![image](diagram.png)\n\n```go\npackage main\n```\n"
	e := New(doc.New(src), NewShared())
	e.Activate(0)
	tt := ui.NewTester(e.View, 860, 800)
	tt.Frame()
	e.SelectDocument()
	tt.Frame()
	tt.Frame()
	tt.Compose("xin", 3)
	tt.Frame()
	if !e.pageEdit.whole || e.pageEdit.composing != "xin" || e.doc.Source() != src {
		t.Fatalf("composition edited the document early: %q, state %+v", e.doc.Source(), e.pageEdit)
	}
	tt.Type("新内容")
	tt.Frame()
	if got := e.doc.Source(); got != "新内容" {
		t.Fatalf("selected document became %q", got)
	}
	e.Undo()
	tt.Frame()
	if got := e.doc.Source(); got != src {
		t.Fatalf("undo restored %q", got)
	}
}

func TestPageRangeContinuesTypingAtReplacement(t *testing.T) {
	e := New(doc.New(selDoc), NewShared())
	tt := ui.NewTester(e.View, 860, 800)
	tt.Frame()
	tt.Frame()
	dragSelect(t, e, tt)
	tt.Type("A")
	tt.Frame()
	tt.Type("B")
	tt.Frame()
	if got := e.doc.Source(); !strings.Contains(got, "AB里。") {
		t.Fatalf("typing resumed somewhere else: %q", got)
	}
}

func TestCodeTextCannotMapToLookalikeParagraph(t *testing.T) {
	e := New(doc.New("hello\n\n```\nhello\n```\n\nlast"), NewShared())
	e.pageEdit.pointer = pagePointer{down: 1, up: 2}
	parts := []ui.SelectedText{{ID: 1, Text: "hello", End: 5}, {ID: 2, Text: "last", End: 2}}
	if got := e.mapPageSelection(parts); got != nil {
		t.Fatalf("mapped a code endpoint to another block: %+v", got)
	}
}

func TestCrossParagraphIMECommitCancelUndoAndRedo(t *testing.T) {
	e := New(doc.New(selDoc), NewShared())
	tt := ui.NewTester(e.View, 860, 800)
	tt.Frame()
	tt.Frame()
	dragSelect(t, e, tt)
	r := e.pageEdit.rangeAt
	if r == nil {
		t.Fatal("missing editable selection")
	}
	if _, active := tt.TextCaret(); !active {
		t.Fatal("cross-paragraph selection did not activate native text input")
	}
	tt.Compose("zhong", 5)
	tt.Frame()
	if e.doc.Source() != selDoc || e.pageEdit.composing != "zhong" || len(e.desc) != 0 {
		t.Fatal("preedit changed the source or created an undo step")
	}
	tt.Compose("", 0)
	tt.Frame()
	if e.pageEdit.composing != "" || e.doc.Source() != selDoc || e.pageEdit.rangeAt == nil || e.pageEdit.rangeAt.span != r.span {
		t.Fatal("cancel lost or replaced the selection")
	}
	tt.Compose("zhongwen", 8)
	tt.Compose("", 0)
	tt.Type("中文")
	tt.Frame()
	want := selDoc[:r.span.Start] + "中文" + selDoc[r.span.End:]
	if e.doc.Source() != want || e.pageEdit.composing != "" || len(e.desc) != 1 {
		t.Fatalf("commit got %q (%d undo steps)", e.doc.Source(), len(e.desc))
	}
	e.Undo()
	tt.Frame()
	if e.doc.Source() != selDoc || e.pageEdit.rangeAt == nil || e.pageEdit.rangeAt.span != r.span {
		t.Fatal("undo did not restore source and selection together")
	}
	if _, active := tt.TextCaret(); !active {
		t.Fatal("restored selection cannot accept native input")
	}
	e.Redo()
	tt.Frame()
	if e.doc.Source() != want || e.selA != doc.RuneLen(selDoc[:r.span.Start]+"中文") || e.selA != e.selB {
		t.Fatalf("redo got %q and caret %d..%d", e.doc.Source(), e.selA, e.selB)
	}
}

func TestUndoRestoresCaretInsideParagraph(t *testing.T) {
	e := New(doc.New("one 😀 three"), NewShared())
	e.Activate(0)
	e.caret = 5
	tt := ui.NewTester(e.View, 860, 800)
	tt.Frame()
	tt.Frame()
	tt.Type("second")
	tt.Frame()
	if e.doc.Source() != "one 😀second three" {
		t.Fatalf("inserted at wrong caret: %q", e.doc.Source())
	}
	e.Undo()
	tt.Frame()
	if e.doc.Source() != "one 😀 three" || e.selA != 5 || e.selB != 5 {
		t.Fatalf("did not restore original caret: %q, %d..%d", e.doc.Source(), e.selA, e.selB)
	}
	e.Redo()
	tt.Frame()
	if e.doc.Source() != "one 😀second three" || e.selA != 11 || e.selB != 11 {
		t.Fatalf("did not restore new caret: %q, %d..%d", e.doc.Source(), e.selA, e.selB)
	}
}

func TestUndoKeyboardPasteRestoresSelection(t *testing.T) {
	const source = "abcdefghij"
	e := New(doc.New(source), NewShared())
	e.Activate(0)
	e.selectionAfter = &textSelection{2, 5}
	tt := ui.NewTester(e.View, 860, 700)
	tt.Frame()
	tt.SetClipboard("xy")
	mod := ui.Ctrl
	if runtime.GOOS == "darwin" {
		mod = ui.Cmd
	}
	tt.Key(mod, ui.KeyV)
	tt.Frame()
	if got := e.doc.Source(); got != "abxyfghij" {
		t.Fatalf("paste got %q", got)
	}
	e.Undo()
	tt.Frame()
	if e.doc.Source() != source || e.inputAnchor != 2 || e.inputHead != 5 {
		t.Fatalf("undo got %q, selection %d..%d", e.doc.Source(), e.inputAnchor, e.inputHead)
	}
}

func TestPageEditKeepsPartiallyReplacedReferenceLink(t *testing.T) {
	const src = "First beginning.\n\n[long link][] remains.\n\n[long link]: #end\n\n# End"
	e := New(doc.New(src), NewShared())
	e.pageEdit.pointer = pagePointer{down: 0, up: 1}
	e.pageEdit.rangeAt = e.mapPageSelection([]ui.SelectedText{
		{ID: 1, Text: "First beginning.", Start: 6, End: 16},
		{ID: 2, Text: "long link remains.", End: 5},
	})
	if !e.replacePageRange("\n\n") {
		t.Fatal("no mapped range")
	}
	const want = "First \n\n[link](<#end>) remains.\n\n[long link]: #end\n\n# End"
	if e.doc.Source() != want {
		t.Fatalf("retained link target changed: %q", e.doc.Source())
	}
	e.Undo()
	if e.doc.Source() != src {
		t.Fatal("the replacement and its link fix must undo together")
	}
}

func TestRightClickOutsideRangeTargetsItsOwnBlock(t *testing.T) {
	const extra = "第四段，这段从未被选择。"
	e := New(doc.New(selDoc+"\n"+extra), NewShared())
	tt := ui.NewTester(e.View, 860, 700)
	tt.Frame()
	tt.Frame()
	dragSelect(t, e, tt)
	r, ok := tt.Find(extra)
	if !ok || e.pageEdit.rangeAt == nil {
		t.Fatal("missing last paragraph or initial selection")
	}
	tt.RightClickAt(r.X+38, r.Y+r.H/2)
	tt.Frame()
	menu := tt.Menu()
	if !slices.Contains(menu, locales.DeleteBlock()) || slices.Contains(menu, locales.Cut()) {
		t.Fatalf("right-click outside a selection showed its Cut command: %q", menu)
	}
}
