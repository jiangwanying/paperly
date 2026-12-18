//go:build integration

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Run a fresh native event loop in each child. Exiting without the normal
// quit handlers simulates a crash, leaving the timed recovery copy behind.
var nativeApp *App

func TestMain(m *testing.M) {
	dir := os.Getenv("PAPERLY_TEST_PROFILE")
	if dir == "" {
		os.Exit(m.Run())
	}
	mygo.App.SetPath(mygo.PathUserData, dir)
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyProhibited)
	mygo.App.SetOpenFileExtensions("md", "markdown")
	mygo.App.OnWindowAllClosed(func() {})
	set := DefaultSettings()
	if os.Getenv("PAPERLY_TEST_STAGE") == "recover" {
		set.RestoreLast = true
		set.LastFile = filepath.Join(dir, "写作.md")
		os.Args = startupArgs(os.Args, set)
	}
	nativeApp = NewApp(set, filepath.Join(dir, "settings.json"))
	opts := nativeApp.documentOptions()
	opts.NoUntitled = os.Getenv("PAPERLY_TEST_STAGE") != "recover"
	opts.Window = func(d *mygo.Document[string]) *mygo.Window {
		return nativeApp.documentWindow(d, mygo.WindowOptions{Hidden: true, Width: 800, Height: 600})
	}
	nativeApp.docs = mygo.NewDocuments(opts)
	mygo.App.WhenReady(func() { go func() { os.Exit(m.Run()) }() })
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(1)
}

func runNativeTest(t *testing.T, dir, stage string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
	cmd.Env = append(os.Environ(), "PAPERLY_TEST_PROFILE="+dir, "PAPERLY_TEST_STAGE="+stage, "HOME="+dir, "CFFIXED_USER_HOME="+dir)
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()) {
		t.Fatalf("%s: %v\n%s", stage, err, out)
	}
}

func TestLastFileAfterClosingDocumentWindow(t *testing.T) {
	dir := os.Getenv("PAPERLY_TEST_PROFILE")
	if nativeApp == nil {
		runNativeTest(t, t.TempDir(), "close-document")
		return
	}
	path := filepath.Join(dir, "上次打开.md")
	if err := os.WriteFile(path, []byte("# Last opened\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d, err := nativeApp.docs.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	win := d.Window()
	win.Close()
	var closed bool
	var got string
	mygo.RunOnMain(func() {
		closed = win.IsDestroyed()
		got = nativeApp.lastPath()
	})
	if !closed {
		t.Fatal("document window did not close")
	}
	if got != path {
		t.Fatalf("last file after closing the document window = %q, want %q", got, path)
	}
}

func TestDocumentRoundTrip(t *testing.T) {
	dir := os.Getenv("PAPERLY_TEST_PROFILE")
	if nativeApp == nil {
		dir = t.TempDir()
		runNativeTest(t, dir, "edit")
		runNativeTest(t, dir, "recover")
		return
	}
	file := filepath.Join(dir, "写作.md")
	const saved = "已保存 📝"
	const pending = "未保存的修改"
	const untitled = "新建未命名的草稿"
	checkFile := func(want string) {
		b, err := os.ReadFile(file)
		if err != nil || string(b) != want {
			t.Fatalf("disk %q, want %q: %v", b, want, err)
		}
	}
	waitFor := func(label string, ok func() bool) {
		deadline := time.Now().Add(10 * time.Second)
		for !ok() {
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %s", label)
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	if os.Getenv("PAPERLY_TEST_STAGE") == "recover" {
		waitFor("recovered window", func() bool {
			ds := nativeApp.docs.Documents()
			return len(ds) == 2 && ds[0].Window() != nil && ds[1].Window() != nil
		})
		ds := nativeApp.docs.Documents()
		d, fresh := ds[0], ds[1]
		if d.Path() == "" {
			d, fresh = fresh, d
		}
		if d.Path() == "" || fresh.Path() != "" || !fresh.IsEdited() || fresh.Content() != untitled {
			t.Fatalf("unexpected recovered documents %q, %q", d.Content(), fresh.Content())
		}
		if !d.State().Edited || !strings.Contains(d.Content(), pending) || !strings.Contains(d.Content(), saved) {
			t.Fatalf("recovered %q, edited=%v", d.Content(), d.State().Edited)
		}
		checkFile(saved)
		if err := d.Save(); err != nil {
			t.Fatal(err)
		}
		checkFile(d.Content())
		return
	}
	d := nativeApp.docs.New()
	ed := nativeApp.Editor(d.Window())
	mygo.RunOnMain(func() {
		ed.StartParagraph()
		tt := ui.NewTester(ed.View, 800, 600)
		tt.Frame()
		tt.Frame()
		tt.Type(saved)
		tt.Frame()
	})
	if d.Content() != saved || !d.State().Edited {
		t.Fatalf("before Esc: MyGo content %q, edited=%v, editor %q", d.Content(), d.State().Edited, ed.Doc().Source())
	}
	if err := d.SaveAs(file); err != nil {
		t.Fatal(err)
	}
	checkFile(saved)
	if d.State().Edited {
		t.Fatal("dirty after save")
	}
	d.Window().Destroy()
	d, err := nativeApp.docs.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	ed = nativeApp.Editor(d.Window())
	mygo.RunOnMain(func() {
		ed.Activate(0)
		ed.DeleteBlock(0)
	})
	if !d.State().Edited || d.Content() != "" {
		t.Fatal("deletion did not edit the file")
	}
	mygo.RunOnMain(ed.Undo)
	if d.State().Edited || d.Content() != saved {
		t.Fatal("undo to saved state stayed dirty")
	}
	mygo.RunOnMain(ed.Redo)
	if err := d.Revert(); err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() {
		ed.Undo()
		ed.ToggleSource()
		tt := ui.NewTester(ed.View, 800, 600)
		tt.Frame()
		tt.Frame()
		tt.Type(pending)
		tt.Frame()
	})
	if !strings.Contains(d.Content(), pending) || !strings.Contains(d.Content(), saved) {
		t.Fatalf("after revert + typing: %q", d.Content())
	}
	fresh := nativeApp.docs.New()
	mygo.RunOnMain(func() {
		e := nativeApp.Editor(fresh.Window())
		e.StartParagraph()
		tt := ui.NewTester(e.View, 800, 600)
		tt.Frame()
		tt.Frame()
		tt.Type(untitled)
		tt.Frame()
	})
	waitFor("both recovery copies", func() bool {
		indices, _ := filepath.Glob(filepath.Join(dir, "Recovery", "*", "*", "index.json"))
		for _, p := range indices {
			b, _ := os.ReadFile(p)
			var entries []json.RawMessage
			if json.Unmarshal(b, &entries) == nil && len(entries) == 2 {
				return true
			}
		}
		return false
	})
	checkFile(saved)
}

func TestExternalEditAndSaveBoundary(t *testing.T) {
	if nativeApp == nil {
		runNativeTest(t, t.TempDir(), "external")
		return
	}
	path := filepath.Join(t.TempDir(), "文件.md")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("初始")
	d, err := nativeApp.docs.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ed := nativeApp.Editor(d.Window())
	mygo.RunOnMain(func() { ed.Activate(0) })
	reloaded := make(chan struct{}, 1)
	d.OnReload(func() {
		select {
		case reloaded <- struct{}{}:
		default:
		}
	})
	const external = "外部编辑后的内容\n"
	write(external)
	select {
	case <-reloaded:
	case <-time.After(8 * time.Second):
		t.Fatal("clean document did not follow the external edit")
	}
	var text string
	mygo.RunOnMain(func() {
		ed.Commit()
		text = ed.Doc().Source()
	})
	if text != external || d.IsEdited() {
		t.Fatalf("stale draft after reload: %q", text)
	}
	var tt *ui.Tester
	mygo.RunOnMain(func() {
		ed.ToggleSource()
		tt = ui.NewTester(ed.View, 800, 600)
		tt.Frame()
		tt.Frame()
		tt.Type("甲")
		tt.Frame()
	})
	saved := d.Content()
	if !strings.Contains(saved, "甲") {
		t.Fatalf("no first edit: %q", saved)
	}
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	mygo.RunOnMain(func() {
		tt.Type("乙")
		tt.Frame()
	})
	draft := d.Content()
	if !strings.Contains(draft, "乙") || !d.IsEdited() {
		t.Fatalf("no second edit: %q", draft)
	}
	mygo.RunOnMain(ed.Undo)
	if d.Content() != saved || d.IsEdited() {
		t.Fatalf("undo jumped over save point: got %q, want %q", d.Content(), saved)
	}
	mygo.RunOnMain(ed.Redo)
	write("另一份修改")
	deadline := time.Now().Add(8 * time.Second)
	for !d.State().Conflict && time.Now().Before(deadline) {
		time.Sleep(25 * time.Millisecond)
	}
	mygo.RunOnMain(func() {
		ed.ToggleSource()
		text = ed.Doc().Source()
	})
	if !d.State().Conflict || d.Content() != draft || text != draft {
		t.Fatalf("unsaved changes overwritten during conflict: %q, %q, %+v", d.Content(), text, d.State())
	}
}

func TestTaskToggleSavesOnDisk(t *testing.T) {
	if nativeApp == nil {
		runNativeTest(t, t.TempDir(), "writing")
		return
	}
	const src = "# Tasks\r\n\r\n- [ ] Send draft\r\n"
	const edited = "# Tasks\r\n\r\n- [x] Send draft\r\n"
	path := filepath.Join(t.TempDir(), "tasks.md")
	if err := os.WriteFile(path, []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := nativeApp.docs.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ed := nativeApp.Editor(d.Window())
	var found bool
	mygo.RunOnMain(func() {
		tt := ui.NewTester(ed.View, 800, 500)
		tt.Frame()
		tt.Frame()
		for _, control := range tt.AccessAll() {
			if control.Role == ui.RoleCheckBox && control.Name == "Send draft" {
				r := control.Bounds
				tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
				tt.Frame()
				found = true
				break
			}
		}
	})
	if !found || d.Content() != edited || !d.IsEdited() {
		t.Fatalf("checkbox failed to edit the document: %q", d.Content())
	}
	mygo.RunOnMain(ed.Undo)
	if d.IsEdited() || d.Content() != src {
		t.Fatal("undo did not return to the saved document")
	}
	mygo.RunOnMain(ed.Redo)
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	d.Window().Destroy()
	reopened, err := nativeApp.docs.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Content() != edited || reopened.IsEdited() {
		t.Fatalf("reopened %q, edited %v", reopened.Content(), reopened.IsEdited())
	}
}
