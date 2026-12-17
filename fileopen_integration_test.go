//go:build integration

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// Use real MyGo documents, hidden windows and a temporary application
// profile. Only the user's reply to the save prompt is supplied by the test.
func TestNativePanelFileOps(t *testing.T) {
	if nativeApp == nil {
		runNativeTest(t, t.TempDir(), "fileopen")
		return
	}
	a := nativeApp
	dir := t.TempDir()
	folder := filepath.Join(dir, "folder")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(folder, "original.md")
	renamed := filepath.Join(folder, "renamed.md")
	skipped := filepath.Join(dir, "skipped.md")
	target := filepath.Join(dir, "target.md")
	for _, p := range []string{old, skipped, target} {
		if err := os.WriteFile(p, []byte("saved"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	d, err := a.docs.Open(old)
	if err != nil {
		t.Fatal(err)
	}
	win := d.Window()
	mygo.RunOnMain(func() { a.Editor(win).Doc().SetSource("draft") })
	rename := func(from, to string) error {
		var err error
		mygo.RunOnMain(func() { err = a.renameFile(from, to) })
		return err
	}
	if err := rename(old, renamed); err != nil {
		t.Fatal(err)
	}
	if d.Path() != renamed || d.Window() != win || !d.IsEdited() || d.Content() != "draft" {
		t.Fatalf("renaming an open draft lost its window or edits: %+v %q", d.State(), d.Content())
	}
	if b, err := os.ReadFile(renamed); err != nil || string(b) != "saved" {
		t.Fatalf("rename modified disk contents: %q %v", b, err)
	}
	if err := rename(folder, filepath.Join(dir, "new")); err == nil || !d.IsEdited() {
		t.Fatal("folder rename did not protect open draft")
	}
	if err := a.deleteFile(renamed); err == nil || !d.IsEdited() {
		t.Fatal("trash did not protect open draft")
	}
	switchFile := func(path string, reply int) {
		t.Helper()
		mygo.RunOnMain(func() {
			a.switchFile(win, path, func(string) (int, error) { return reply, nil })
		})
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			var done bool
			mygo.RunOnMain(func() { done = !a.switching[win] })
			if done {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("file switch timed out")
	}
	switchFile(skipped, switchCancel)
	if win.IsDestroyed() || !d.IsEdited() || len(a.docs.Documents()) != 1 {
		t.Fatal("canceling switched away from the draft")
	}
	switchFile(target, switchSave)
	docs := a.docs.Documents()
	if !win.IsDestroyed() || len(docs) != 1 || docs[0].Path() != target {
		t.Fatalf("switch opened a canceled selection or left the old window: %v %v", win.IsDestroyed(), docs)
	}
	if b, err := os.ReadFile(renamed); err != nil || string(b) != "draft" {
		t.Fatalf("saved to wrong file after rename: %q %v", b, err)
	}
}
