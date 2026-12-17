package editor

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"paperly/locales"

	"paperly/internal/doc"
)

func TestSearchUnicodeHighlight(t *testing.T) {
	ed := New(doc.New(""), NewShared())
	ed.sh.Folder = t.TempDir()
	ed.filter = "K"
	path := filepath.Join(ed.sh.Folder, "example.md")
	if err := os.WriteFile(path, []byte("K中文k"), 0o600); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func(c *ui.Context) {
		ed.searchResults(c, c.Theme())
	}, 460, 200)
	waitForFrame(t, tt, func() bool { return !ed.search.busy })
	defer ed.search.reset()
	for _, part := range []string{"K", "中文", "k"} {
		if !slices.Contains(tt.Texts(), part) {
			t.Errorf("missing %q in %q", part, tt.Texts())
		}
	}
}

func waitForFrame(t *testing.T, tt *ui.Tester, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		tt.Frame()
		if done() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("condition not reached; view text: %q", tt.Texts())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestFolderSearchPaginatesAndOpensMatchingLine(t *testing.T) {
	ed := New(doc.New(""), NewShared())
	defer ed.search.reset()
	dir := t.TempDir()
	ed.sh.Folder, ed.filter = dir, "hit"
	for i := range searchFileLimit + 1 {
		path := filepath.Join(dir, fmt.Sprintf("%02d.md", i))
		body := "hit"
		if i == 0 {
			body = "hit one\nhit two\nhit three\nother\nhit five"
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Scroll(c).Fill().Children(func() { ed.searchResults(c, c.Theme()) })
	}, 440, 500)
	waitForFrame(t, tt, func() bool { return len(ed.search.hits) > 0 })
	if len(ed.search.hits) != searchFileLimit || !ed.search.more {
		t.Fatalf("first page: got %d results, more %v", len(ed.search.hits), ed.search.more)
	}
	if err := tt.Click(locales.SearchMoreLines()); err != nil {
		t.Fatal(err)
	}
	waitForFrame(t, tt, func() bool { return tt.HasText(" five") })
	var path string
	var line int
	ed.sh.OpenAt = func(_ *mygo.Window, p string, n int) { path, line = p, n }
	if err := tt.Click(" five"); err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, "00.md") || line != 5 {
		t.Fatalf("opened %q line %d", path, line)
	}

	tt.Scroll(200, 300, 0, 10000)
	tt.Frame()
	if err := tt.Click(locales.SearchMoreFiles()); err != nil {
		t.Fatal(err)
	}
	waitForFrame(t, tt, func() bool { return len(ed.search.hits) > searchFileLimit })
	if len(ed.search.hits) != searchFileLimit+1 || ed.search.more {
		t.Fatalf("last page: got %d results, more %v", len(ed.search.hits), ed.search.more)
	}
}

func TestFolderSearchCancelsPreviousQuery(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"fruit.md": "苹果", "notes.md": "banana", "broken.md": "x\x00banana", ".hidden.md": "banana"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ed := New(doc.New(""), NewShared())
	defer ed.search.reset()
	ed.sh.Folder = dir
	ed.filter = "苹果"
	tt := ui.NewTester(func(c *ui.Context) { ed.searchResults(c, c.Theme()) }, 440, 350)
	tt.Frame()
	stale := ed.search.ctx
	ed.filter = "banana"
	waitForFrame(t, tt, func() bool { return !ed.search.busy })
	if stale.Err() != context.Canceled || len(ed.search.hits) != 1 || ed.search.hits[0].name != "notes.md" {
		t.Fatalf("old scan %v, current results %+v", stale.Err(), ed.search.hits)
	}
}

// JumpTo reveals the block that holds the line.
func TestJumpTo(t *testing.T) {
	ed := New(doc.New("# 一\n\npara one\npara one more\n\n## 二\n\nsecond body"), NewShared())
	ed.JumpTo(3) // para one
	if ed.scrollTo != 1 {
		t.Errorf("line 3 revealed block %d, want 1", ed.scrollTo)
	}
	ed.JumpTo(8) // second body
	if ed.scrollTo != 3 {
		t.Errorf("line 8 revealed block %d, want 3", ed.scrollTo)
	}
	ed.JumpTo(0)
	if ed.scrollTo != 3 {
		t.Errorf("line 0 changed the view to %d", ed.scrollTo)
	}
}
