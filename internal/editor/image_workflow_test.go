package editor

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"paperly/internal/doc"
	"paperly/locales"
)

func TestImageLayoutPreservesMarkdown(t *testing.T) {
	original := "![中文 \\[说明\\]](<a%20b.png> \"原始标题\")"
	src := original + " <!-- paperly:image width=75 align=right -->\n"
	p, ok := readImageBlock(src)
	if !ok || p.title != "原始标题" || p.address != "a%20b.png" ||
		p.alt != "中文 说明" || p.layout != (imageLayout{75, "right"}) {
		t.Fatalf("image block parsed as %+v (ok=%v)", p, ok)
	}
	e := New(doc.New(src), NewShared())
	e.setImageLayout(0, imageLayout{0, "center"})
	if e.Doc().Source() != original+"\n" {
		t.Fatalf("reset changed the image Markdown: %q", e.Doc().Source())
	}
	e.Undo()
	if e.Doc().Source() != src {
		t.Fatal("undo lost the image layout")
	}
}

func TestImageImportRollsBackOnlyNewCopies(t *testing.T) {
	dir := t.TempDir()
	src := t.TempDir()
	e := New(doc.New(""), NewShared())
	e.sh.Folder = dir
	destination := e.imageDestination()
	if err := os.MkdirAll(destination.folder, 0700); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(destination.folder, "first.png")
	first := filepath.Join(src, "first.png")
	for path, body := range map[string]string{keep: "existing", first: "new"} {
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := copyImageFiles(destination, []string{first, filepath.Join(src, "missing.png")}); err == nil {
		t.Fatal("import accepted a missing file")
	}
	entries, err := os.ReadDir(destination.folder)
	if err != nil || len(entries) != 1 || entries[0].Name() != "first.png" {
		t.Fatalf("rollback left an asset behind: %v (%v)", entries, err)
	}
	if data, err := os.ReadFile(keep); err != nil || string(data) != "existing" {
		t.Fatalf("import damaged a pre-existing asset: %q (%v)", data, err)
	}
}

func TestDropAndResizeThreeImages(t *testing.T) {
	dir := t.TempDir()
	src := t.TempDir()
	names := []string{"红色 图.png", "蓝图(2).png", "绿%3 图.png"}
	inks := []color.RGBA{{210, 20, 30, 255}, {25, 55, 215, 255}, {25, 180, 65, 255}}
	var paths []string
	for i, name := range names {
		path := filepath.Join(src, name)
		if err := os.WriteFile(path, fixturePNG(t, inks[i]), 0600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	e := New(doc.New("放在此段之后\n\n后续正文"), NewShared())
	e.sh.Folder = dir
	tt := ui.NewTester(e.View, 800, 760)
	tt.Frame()
	tt.Frame()
	at, ok := tt.Find("放在此段之后")
	if !ok || !tt.DropFiles(at.X+10, at.Y+at.H/2, paths...) {
		t.Fatalf("editor did not accept image drop at %+v", at)
	}
	tt.Frame()
	tt.Frame()
	if e.doc.Len() != 5 {
		t.Fatalf("drop did not insert three blocks: %q", e.Doc().Source())
	}
	if e.doc.Source() == "放在此段之后\n\n后续正文" {
		t.Fatal("drop did not update the document")
	}
	batch := e.doc.Source()
	e.Undo()
	if e.doc.Source() != "放在此段之后\n\n后续正文" {
		t.Fatalf("one undo did not remove the whole batch: %q", e.doc.Source())
	}
	e.Redo()
	if e.doc.Source() != batch {
		t.Fatal("redo did not restore the batch")
	}
	tt.Frame()
	for _, change := range []struct {
		name, width, alignment string
	}{
		{"红色 图", "25%", locales.ImageAlignLeft()},
		{"蓝图(2)", "50%", locales.ImageAlignCenter()},
		{"绿%3 图", "75%", locales.ImageAlignRight()},
	} {
		picture, ok := tt.Find(change.name)
		if !ok {
			t.Fatalf("missing image %q: %v", change.name, tt.Texts())
		}
		tt.RightClickAt(picture.X+picture.W/2, picture.Y+picture.H/2)
		if err := tt.ChooseMenuItem(locales.ImageSize(), change.width); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		picture, ok = tt.Find(change.name)
		if !ok {
			t.Fatal("resizing did not preserve a visible image")
		}
		tt.RightClickAt(picture.X+picture.W/2, picture.Y+picture.H/2)
		if err := tt.ChooseMenuItem(locales.ImageAlignment(), change.alignment); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	persisted := e.Doc().Source()
	notes := filepath.Join(dir, "notes.md")
	if err := os.WriteFile(notes, []byte(persisted), 0600); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(notes)
	if err != nil {
		t.Fatal(err)
	}
	reopened := New(doc.New(string(b)), e.sh)
	for i, name := range names {
		block, _ := reopened.doc.Block(i + 1)
		p, ok := readImageBlock(string(b[block.Start:block.End]))
		if !ok || p.layout != (imageLayout{(i + 1) * 25, []string{"left", "center", "right"}[i]}) ||
			p.address != "assets/"+mdImagePath(name) {
			t.Fatalf("image %d after reopening: %+v (read=%v)", i, p, ok)
		}
		if stored, err := os.ReadFile(filepath.Join(dir, "assets", name)); err != nil || !bytes.Equal(stored, fixturePNG(t, inks[i])) {
			t.Fatalf("asset %q missing or changed: %v", name, err)
		}
	}
	const width = 400
	ex, err := NewExporter(string(b), dir, NewShared(), PageOptions{Width: width, Height: 500, Scale: 1})
	if err != nil || ex.Pages() != 1 {
		t.Fatalf("unexpected pagination: %v", err)
	}
	img := ex.Page(0).Image
	for i, ink := range inks {
		wantL := []int{0, 100, 100}[i]
		wantR := []int{100, 300, 400}[i]
		r := pixelsOf(img, ink)
		if r.Empty() || absInt(r.Min.X-wantL) > 4 || absInt(r.Max.X-wantR) > 4 {
			t.Fatalf("image %d drawn at %v, want x from %d to %d", i, r, wantL, wantR)
		}
	}
}

func TestRemoteImagePreviewAndFallback(t *testing.T) {
	var gets atomic.Int32
	ink := color.RGBA{200, 35, 90, 255}
	body := fixturePNG(t, ink)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gets.Add(1)
		if r.URL.Path == "/broken" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	addr := srv.URL + "/image?name=img%23a"
	broken := srv.URL + "/broken"
	s := "![远程图](" + addr + ") <!-- paperly:image width=50 align=right -->\n\n![说明文字](" + broken + ")"
	e := New(doc.New(s), NewShared())
	tt := ui.NewTester(e.View, 600, 450)
	tt.Frame()
	tt.Frame()
	images := e.LoadExportImages(s)
	tt.Frame()
	tt.Frame()
	if len(images) != 1 || images[addr] == nil || gets.Load() != 2 {
		t.Fatalf("network cache did not share loads: %v, %d requests", images, gets.Load())
	}
	if pixelsOf(tt.Image(), ink).Empty() || !tt.HasText("说明文字") || e.doc.Source() != s {
		t.Fatalf("network image or fallback failed: %v", tt.Texts())
	}
	ex, err := NewExporter(s, "", e.sh, PageOptions{Width: 300, Height: 350, Scale: 1, RemoteImages: images})
	if err != nil || pixelsOf(ex.Page(0).Image, ink).Min.X < 145 {
		t.Fatalf("network image missing or wrongly aligned in export: %v", err)
	}
	if !strings.Contains(s, "?name=img%23a") || e.doc.Source() != s {
		t.Fatal("URL was rewritten")
	}
}

func TestRemoteImageRejectsNonImages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "file:///etc/hosts", http.StatusFound)
	}))
	defer srv.Close()
	client := &http.Client{Timeout: time.Second, CheckRedirect: remoteImageHTTP.CheckRedirect}
	if img, err := fetchRemoteImage(client, srv.URL); err == nil || img != nil {
		t.Fatalf("unsupported redirect was accepted: %v, %v", img, err)
	}
}

func fixturePNG(t *testing.T, ink color.RGBA) []byte {
	t.Helper()
	pic := image.NewRGBA(image.Rect(0, 0, 90, 24))
	for y := range 24 {
		for x := range 90 {
			pic.SetRGBA(x, y, ink)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, pic); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func pixelsOf(img image.Image, ink color.RGBA) image.Rectangle {
	var out image.Rectangle
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			p, ok := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			if ok && absInt(int(p.R)-int(ink.R)) <= 5 &&
				absInt(int(p.G)-int(ink.G)) <= 5 && absInt(int(p.B)-int(ink.B)) <= 5 {
				out = out.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return out
}

func absInt(i int) int {
	return max(i, -i)
}
