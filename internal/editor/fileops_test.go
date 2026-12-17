package editor

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"paperly/internal/doc"
	"paperly/locales"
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
	tt.Frame()
	tt.Frame()
	for _, part := range []string{"K", "中文", "k"} {
		if !slices.Contains(tt.Texts(), part) {
			t.Errorf("missing %q in %q", part, tt.Texts())
		}
	}
}

func TestSearchLimitsOnlyWhenTruncated(t *testing.T) {
	ed := New(doc.New(""), NewShared())
	ed.sh.Folder = t.TempDir()
	ed.filter = "hit"
	write := func(i int, text string) {
		t.Helper()
		path := filepath.Join(ed.sh.Folder, fmt.Sprintf("%02d-hit.md", i))
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for i := range searchFileLimit {
		write(i, "hit\nhit\nhit\nother")
	}
	tt := ui.NewTester(func(c *ui.Context) { ed.searchResults(c, c.Theme()) }, 460, 500)
	for _, limited := range []bool{false, true} {
		if limited {
			write(0, "hit\nhit\nhit\nother\nhit")
			write(searchFileLimit, "hit")
			ed.searchQ = ""
		}
		tt.Frame()
		tt.Frame()
		hits := ed.searchFor(ed.filter)
		if len(hits) != searchFileLimit || len(hits[0].lines) != searchLineLimit {
			t.Fatal("unexpected number of search results")
		}
		for _, label := range []string{locales.SearchFilesLimited(searchFileLimit), locales.SearchLinesLimited(searchLineLimit)} {
			if slices.Contains(tt.Texts(), label) != limited {
				t.Errorf("expected %q visible=%v", label, limited)
			}
		}
	}
}

// searchFor looks the folder through: a file matches by its name, or by
// the lines that hold the word; a binary file and a huge one stay out.
func TestSearchFor(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "组"), 0o755)
	os.WriteFile(filepath.Join(dir, "指南.md"), []byte("# 标题\n\n这里是苹果的说明\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "组", "笔记.md"), []byte("banana and apple\nnothing here\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "无关.md"), []byte("nothing at all\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "坏.md"), []byte("md\x00binary apple\n"), 0o644)

	ed := New(doc.New("x"), NewShared())
	ed.sh.Folder = dir
	ed.filter = "苹果"
	hits := ed.searchFor("苹果")
	if len(hits) != 1 || hits[0].name != "指南.md" || len(hits[0].lines) != 1 || hits[0].lines[0].no != 3 {
		t.Fatalf("the content hit is %+v", hits)
	}

	ed.filter = "apple"
	hits = ed.searchFor("apple")
	if len(hits) != 1 || hits[0].name != "笔记.md" {
		t.Fatalf("the deep hit is %+v", hits)
	}
	if len(hits[0].lines) != 1 || hits[0].lines[0].no != 1 {
		t.Errorf("the lines are %+v", hits[0].lines)
	}

	// A name that matches brings the file even when no line does.
	ed.filter = "指南"
	hits = ed.searchFor("指南")
	if len(hits) != 1 || hits[0].name != "指南.md" {
		t.Fatalf("the name hit is %+v", hits)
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
