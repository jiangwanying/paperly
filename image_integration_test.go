//go:build integration

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"paperly/internal/editor"
	"paperly/locales"
)

func TestImageDropSaveReopenAndPDF(t *testing.T) {
	if nativeApp == nil {
		runNativeTest(t, t.TempDir(), "images")
		return
	}
	dir := t.TempDir()
	src := t.TempDir()
	names := []string{"red picture", "green (photo)", "blue% figure"}
	var paths []string
	for i, name := range names {
		path := filepath.Join(src, name+".png")
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		bounds := image.Rect(0, 0, 80, 22)
		img := image.NewRGBA(bounds)
		ink := []color.RGBA{{170, 30, 50, 255}, {30, 155, 70, 255}, {50, 65, 210, 255}}[i]
		for y := range bounds.Dy() {
			for x := range bounds.Dx() {
				img.SetRGBA(x, y, ink)
			}
		}
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	path := filepath.Join(dir, "pictures.md")
	const initial = "Before pictures\r\n\r\nAfter pictures\r\n"
	if err := os.WriteFile(path, []byte(initial), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := nativeApp.docs.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ed := nativeApp.Editor(d.Window())
	var tt *ui.Tester
	var dropped bool
	mygo.RunOnMain(func() {
		tt = ui.NewTester(ed.View, 800, 700)
		tt.Frame()
		tt.Frame()
		if r, ok := tt.Find("Before pictures"); ok {
			dropped = tt.DropFiles(r.X+8, r.Y+r.H/2, paths...)
		}
	})
	if !dropped {
		t.Fatal("editor did not accept OS file list")
	}
	deadline := time.Now().Add(5 * time.Second)
	for !d.IsEdited() && time.Now().Before(deadline) {
		time.Sleep(15 * time.Millisecond)
	}
	if !d.IsEdited() {
		t.Fatal("completion did not update the attached document")
	}
	var menuErr error
	mygo.RunOnMain(func() {
		tt.Frame()
		for i, name := range names {
			for _, choice := range [][2]string{
				{locales.ImageSize(), []string{"25%", "50%", "75%"}[i]},
				{locales.ImageAlignment(), []string{locales.ImageAlignLeft(), locales.ImageAlignCenter(), locales.ImageAlignRight()}[i]},
			} {
				if r, ok := tt.Find(name); ok {
					tt.RightClickAt(r.X+r.W/2, r.Y+r.H/2)
					menuErr = tt.ChooseMenuItem(choice[0], choice[1])
					if menuErr != nil {
						return
					}
					tt.Frame()
				}
			}
		}
	})
	if menuErr != nil {
		t.Fatal(menuErr)
	}
	want := "Before pictures\r\n\r\n" +
		"![red picture](assets/red%20picture.png) <!-- paperly:image width=25 align=left -->\r\n\r\n" +
		"![green (photo)](assets/green%20%28photo%29.png) <!-- paperly:image width=50 align=center -->\r\n\r\n" +
		"![blue% figure](assets/blue%25%20figure.png) <!-- paperly:image width=75 align=right -->\r\n\r\n" +
		"After pictures\r\n"
	if d.Content() != want {
		t.Fatalf("unexpected source after image layout edits: %q", d.Content())
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	d.Window().Destroy()
	reopened, err := nativeApp.docs.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Content() != want || reopened.IsEdited() {
		t.Fatalf("unexpected reopened source %q", reopened.Content())
	}
	var pages []pdfPage
	mygo.RunOnMain(func() {
		ex, err := editor.NewExporter(reopened.Content(), dir, nativeApp.shared, editor.PageOptions{Width: 400, Height: 600, Scale: 1})
		if err != nil {
			menuErr = err
			return
		}
		for i := range ex.Pages() {
			p := ex.Page(i)
			var jpegData bytes.Buffer
			if menuErr = jpeg.Encode(&jpegData, p.Image, &jpeg.Options{Quality: 90}); menuErr != nil {
				return
			}
			pages = append(pages, pdfPage{jpeg: jpegData.Bytes(), headings: p.Heading})
		}
	})
	if menuErr != nil {
		t.Fatal(menuErr)
	}
	pdf := filepath.Join(dir, "pictures.pdf")
	if err := writePDF(pdf, pages); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(pdf)
	if err != nil || len(pages) != 1 || !bytes.HasPrefix(b, []byte("%PDF-")) || !strings.Contains(string(b), "/Subtype /Image") {
		t.Fatalf("invalid picture PDF, %d pages, %v", len(pages), err)
	}
}
