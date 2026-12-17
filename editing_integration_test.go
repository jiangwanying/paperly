//go:build integration

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"paperly/locales"
)

func TestEditingCommandsSaveAndReopen(t *testing.T) {
	if nativeApp == nil {
		runNativeTest(t, t.TempDir(), "editing")
		return
	}
	fence := strings.Repeat(string(rune(96)), 3)
	initial := "| 姓名 | 说明 |\n| --- | --- |\n| 中文 | 正文 |\n\n" +
		"- 父项\n- 子项\n\n" + fence + "go\nvalue := 1\n" + fence + "\n"
	path := filepath.Join(t.TempDir(), "editor.md")
	if err := os.WriteFile(path, []byte(initial), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := nativeApp.docs.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ed := nativeApp.Editor(d.Window())
	var failed error
	mygo.RunOnMain(func() {
		ed.Activate(0)
		tt := ui.NewTester(ed.View, 900, 760)
		tt.Frame()
		tt.Frame()
		failed = tt.Click(locales.TableAlignCenter())
		if failed != nil {
			return
		}
		tt.Frame()
		ed.Activate(1)
		tt.Frame()
		tt.Key(0, ui.KeyEnd)
		tt.Frame()
		tt.Key(0, ui.KeyDown)
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		ed.Commit()
		ed.Activate(2)
		tt.Frame()
		tt.Frame()
		tt.Key(0, ui.KeyUp)
		tt.Frame()
		tt.Key(0, ui.KeyEnd)
		tt.Frame()
		tt.Key(0, ui.KeyTab)
		tt.Frame()
	})
	if failed != nil {
		t.Fatal(failed)
	}
	want := "| 姓名 | 说明 |\n| :-: | --- |\n| 中文 | 正文 |\n\n" +
		"- 父项\n    - 子项\n\n" + fence + "go\n    value := 1\n" + fence + "\n"
	if d.Content() != want || !d.IsEdited() {
		t.Fatalf("commands did not reach file binding:\ngot %q\nwant%q", d.Content(), want)
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	d.Window().Destroy()
	d, err = nativeApp.docs.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if d.Content() != want || d.IsEdited() {
		t.Fatalf("reopened file %q", d.Content())
	}
}
