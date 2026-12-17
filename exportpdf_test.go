package main

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"paperly/internal/editor"
)

// A document goes out as a PDF: one page for each picture, with the pages
// numbered and the headings bookmarked.
func TestWritePDF(t *testing.T) {
	src := "# 第一章\n\n" + strings.Repeat("这一页要写得很长，好让导出分成好几页来看。\n\n", 12) +
		"## 第二节\n\n" + strings.Repeat("又一段文字，继续把页面填下去。\n\n", 12)
	ex, err := editor.NewExporter(src, "", editor.NewShared(), editor.PageOptions{
		Width: 480, Height: 620, Scale: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ex.Pages() < 2 {
		t.Fatalf("%d pages", ex.Pages())
	}
	pages := make([]pdfPage, 0, ex.Pages())
	for i := 0; i < ex.Pages(); i++ {
		p := ex.Page(i)
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, p.Image, &jpeg.Options{Quality: 88}); err != nil {
			t.Fatal(err)
		}
		pages = append(pages, pdfPage{jpeg: buf.Bytes(), headings: p.Heading})
	}
	path := filepath.Join(t.TempDir(), "测试📚.pdf")
	if err := writePDF(path, pages); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "%PDF-") {
		t.Fatalf("not a PDF: %q", string(data[:8]))
	}
	re := regexp.MustCompile(`/Type\s*/Page[^s]`)
	if got := len(re.FindAll(data, -1)); got != len(pages) {
		t.Errorf("%d page objects for %d pages", got, len(pages))
	}
	// The bookmarks are named as PDFs name things beyond Latin: UTF-16
	// with the byte order mark, so that a reader shows the words.
	for _, want := range []string{"第一章", "第二节"} {
		if !bytes.Contains(data, []byte(utf16be(want))) {
			t.Errorf("%q is not in the outline as UTF-16", want)
		}
	}
	// A bookmark at level 1 without a level 0 parent refers to itself.
	root := regexp.MustCompile(`(\d+) 0 obj\s*<</Type /Outlines /First (\d+) 0 R`).FindSubmatch(data)
	first := regexp.MustCompile(`(\d+) 0 obj\s*<</Title \([^)]*\)\s*/Parent (\d+) 0 R`).FindSubmatch(data)
	if root == nil || first == nil || !bytes.Equal(first[2], root[1]) || !bytes.Equal(first[1], root[2]) {
		t.Fatalf("invalid outline: root %q, first %q", root, first)
	}
	// The page pictures are JPEGs. The compressed content streams hold
	// the footers as text, one stream per page.
	streams := regexp.MustCompile(`/FlateDecode[^\n]*\nstream\n`).FindAllIndex(data, -1)
	if len(streams) != len(pages) {
		t.Fatalf("got %d content streams for %d pages", len(streams), len(pages))
	}
	for i, stream := range streams {
		zr, err := zlib.NewReader(bytes.NewReader(data[stream[1]:]))
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(zr)
		zr.Close()
		if err != nil {
			t.Fatal(err)
		}
		number := fmt.Sprintf("(%d / %d)", i+1, len(pages))
		if !bytes.Contains(content, []byte(number)) {
			t.Errorf("missing footer %s", number)
		}
	}
	if len(data) < 10_000 {
		t.Errorf("the PDF is %d bytes, too small to hold the pages", len(data))
	}
	// A directory cannot be replaced by a regular file. The temporary
	// file must be removed even when the final rename fails.
	blocked := filepath.Join(filepath.Dir(path), "blocked.pdf")
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	if err := writePDF(blocked, pages[:1]); err == nil {
		t.Fatal("replaced directory")
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 2 {
		t.Fatalf("unexpected files after failed rename: %v, %v", entries, err)
	}
	t.Logf("%d pages, %d bytes", len(pages), len(data))
}

func TestWritePDFPreservesExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "old.pdf")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := writePDF(path, []pdfPage{{jpeg: []byte("invalid JPEG")}}); err == nil {
		t.Fatal("accepted invalid image")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "original" {
		t.Fatalf("existing document changed: %q, %v", got, err)
	}
}
