package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"

	"paperly/internal/doc"
)

func TestTyporaReferencesResolveAcrossBlocks(t *testing.T) {
	source := "# 原稿\r\n\r\n打开 [外部文档][Guide]，看看 [目标][] 和 [目标]。\r\n\r\n" +
		"[guide]: <https://example.com/a?q=x&y=z> \"说明\"\r\n[目标]: #章节\r\n\r\n## 章节\r\n"
	editor := New(doc.New(source), NewShared())
	tt := ui.NewTester(editor.View, 800, 480)
	tt.Frame()
	if tt.HasText("[Guide]") || !tt.HasText("打开 外部文档，看看 目标 和 目标。") {
		t.Fatalf("unresolved reference: %q", tt.Texts())
	}
	if displayed, _ := editor.previewBlockSource(1); !strings.Contains(displayed, "https://example.com/a?q=x&amp;y=z") ||
		strings.Count(displayed, "#章节") != 2 {
		t.Fatalf("wrong destinations: %s", displayed)
	}
	editor.findText = "外部"
	editor.OpenFind(false)
	tt.Frame()
	if displayed, marked := editor.previewBlockSource(1); !marked ||
		!strings.Contains(displayed, "<mark>外部</mark>文档](<https://example.com/") {
		t.Fatalf("search markup broke reference resolution: %q", displayed)
	}
	updated := strings.Replace(source, "#章节\r\n", "#新节\r\n", 1)
	editor.doc.SetSource(updated)
	tt.Frame()
	if displayed, _ := editor.previewBlockSource(1); strings.Count(displayed, "#新节") != 2 {
		t.Fatalf("source edit left stale reference destinations: %q", displayed)
	}
	if editor.doc.Source() != updated {
		t.Fatalf("preview changed the source: %q", editor.doc.Source())
	}
}

func TestTyporaFootnotesKeepNumbersAndNavigate(t *testing.T) {
	source := "正文[^second]。\n\n再看[^first]。\n\n" + strings.Repeat("填充段落。\n\n", 70) +
		"[^first]: 第一条注释。\n\n    继续说明。\n\n[^second]: 第二条注释。"
	editor := New(doc.New(source), NewShared())
	tt := ui.NewTester(editor.View, 800, 420)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("正文2。") || !tt.HasText("再看1。") {
		t.Fatalf("footnote citations missing: %q", tt.Texts())
	}
	first, _ := editor.previewBlockSource(0)
	second, _ := editor.previewBlockSource(1)
	if !strings.Contains(first, footnoteAnchor+"2") || !strings.Contains(second, footnoteAnchor+"1") {
		t.Fatalf("wrong citation targets: %q and %q", first, second)
	}
	if err := tt.Click("2"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !tt.HasText("第二条注释。") || editor.scroll.Y < 1 {
		t.Fatalf("citation did not reveal the note (scroll %f): %q", editor.scroll.Y, tt.Texts())
	}
	if editor.doc.Source() != source {
		t.Fatal("navigating to a footnote changed Markdown")
	}
}

func TestTyporaFrontmatterStaysSeparateDuringEditingAndExport(t *testing.T) {
	source := "---\r\ntitle: 标题\r\nowner: Paperly\r\n---\r\n\r\n# 正文\r\n\r\n可见内容。\r\n"
	editor := New(doc.New(source), NewShared())
	b, ok := editor.doc.Block(0)
	if !ok || b.Kind != parser.Frontmatter || source[b.Start:b.End] != strings.TrimSuffix(strings.SplitN(source, "\r\n\r\n", 2)[0], "\r\n") {
		t.Fatalf("incorrect metadata block: %+v", b)
	}
	tt := ui.NewTester(editor.View, 800, 420)
	tt.Frame()
	if tt.HasText("title: 标题") || !tt.HasText("正文") {
		t.Fatalf("metadata is not separate from body content: %q", tt.Texts())
	}
	editor.Activate(0)
	tt.Frame()
	if got := editor.Draft(); got != source[b.Start:b.End] {
		t.Fatalf("opening YAML to edit changed its bytes: %q", got)
	}
	editor.Commit()
	if editor.doc.Source() != source {
		t.Fatal("opening and committing YAML changed the document")
	}
	editor.Activate(0)
	editor.caret = doc.RuneLen("---\r\ntitle: 标题")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Type("tags: [writing]")
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	want := strings.Replace(source, "title: 标题\r\n", "title: 标题\r\ntags: [writing]\r\n", 1)
	if got := editor.doc.Source(); got != want {
		t.Fatalf("editing YAML escaped the block or changed line endings: got %q, want %q", got, want)
	}
	export, err := NewExporter(want, "", editor.sh, PageOptions{Width: 580, Height: 400, Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	page := export.Page(0)
	if export.Pages() != 1 || page.From != 1 || len(page.Heading) != 1 || page.Heading[0].Text != "正文" {
		t.Fatalf("unexpected PDF content: pages %d, source blocks %d–%d, headings %+v", export.Pages(), page.From, page.To, page.Heading)
	}
}

func TestLeadingHorizontalRuleDoesNotHideBodyAsMetadata(t *testing.T) {
	for _, source := range []string{
		"---\n\n# Overview\n\nThis stays visible.\n\n---\n",
		"---\n# Overview\n---\n",
	} {
		d := doc.New(source)
		b, _ := d.Block(0)
		if b.Kind != parser.ThematicBreak {
			t.Fatalf("ordinary section swallowed by metadata block: %+v", b)
		}
		ex, err := NewExporter(source, "", NewShared(), PageOptions{Width: 580, Height: 400, Scale: 1})
		if err != nil {
			t.Fatal(err)
		}
		if page := ex.Page(0); len(page.Heading) != 1 || page.Heading[0].Text != "Overview" {
			t.Fatalf("opening rule hid PDF body: %+v", page.Heading)
		}
	}
}
