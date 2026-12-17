//go:build integration

package main

import (
	"bytes"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"paperly/internal/editor"
	"paperly/locales"
)

func TestMermaidDocumentSaveReopenAndExport(t *testing.T) {
	if nativeApp == nil {
		runNativeTest(t, t.TempDir(), "mermaid")
		return
	}
	fence := strings.Repeat(string(rune(96)), 3)
	initial := "# 离线图表\n\n" + fence + "mermaid\nflowchart LR\nsubgraph client[客户端]\nA[草稿]\nend\nA --> B[保存]\n" + fence + "\n\n" +
		fence + "mermaid\nsequenceDiagram\nactor U as 用户\nU->>S: 提交\nS-->>U: 完成\n" + fence + "\n\n" +
		fence + "mermaid\nstateDiagram-v2\n[*] --> Ready\nReady --> [*]: 完成\n" + fence + "\n"
	dir := t.TempDir()
	path := filepath.Join(dir, "diagrams.md")
	if err := os.WriteFile(path, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := nativeApp.docs.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ed := nativeApp.Editor(d.Window())
	updated := strings.Replace(initial, "草稿", "审批申请", 1)
	var clickErr error
	var restored bool
	mygo.RunOnMain(func() {
		tt := ui.NewTester(ed.View, 800, 700)
		tt.Frame()
		tt.Frame()
		clickErr = tt.Click(locales.MermaidFlowchart())
		if clickErr != nil {
			return
		}
		tt.Frame()
		tt.Command("selectAll")
		tt.Frame()
		first := strings.Split(updated, "\n\n")[1]
		tt.Type(first)
		tt.Frame()
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		restored = tt.HasText(locales.MermaidFlowchart())
	})
	if clickErr != nil || !restored || d.Content() != updated {
		t.Fatalf("click=%v, preview=%v, content=%q", clickErr, restored, d.Content())
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	win := d.Window()
	mygo.RunOnMain(func() { win.Destroy() })
	reopened, err := nativeApp.docs.Open(path)
	if err != nil || reopened.Content() != updated {
		t.Fatalf("reopen: %v", err)
	}

	var export *editor.Exporter
	mygo.RunOnMain(func() {
		export, err = editor.NewExporter(reopened.Content(), dir, nativeApp.shared, editor.PageOptions{
			Width:  float32(pdfPageW-2*pdfSide) / pointsPerDIP,
			Height: float32(pdfPageH-pdfTop-pdfFoot) / pointsPerDIP,
			Scale:  1,
		})
	})
	if err != nil || export == nil || export.Pages() == 0 {
		t.Fatalf("paginate: %v", err)
	}
	out := filepath.Join(dir, "diagrams.pdf")
	if err := writePDFPages(out, export.Pages(), func(i int) (pdfPage, error) {
		var page editor.PageImage
		mygo.RunOnMain(func() { page = export.Page(i) })
		var data bytes.Buffer
		err := jpeg.Encode(&data, page.Image, nil)
		return pdfPage{jpeg: data.Bytes(), headings: page.Heading}, err
	}); err != nil {
		t.Fatal(err)
	}
	pdf, err := os.ReadFile(out)
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-")) || !bytes.Contains(pdf, []byte("/Subtype /Image")) {
		t.Fatalf("invalid exported PDF: %v, %d bytes", err, len(pdf))
	}
}
