package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"paperly/internal/doc"
	"paperly/locales"
)

func TestQuickOpenByPathWithKeyboard(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"guide", "notes"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, "start.md"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	sh := NewShared()
	sh.Folder = root
	sh.RecentDocuments = func() []string { return []string{filepath.Join(root, "notes", "start.md")} }
	var picked string
	sh.Open = func(_ *mygo.Window, path string) { picked = path }
	e := New(doc.New(""), sh)
	defer e.quick.reset()
	e.OpenQuick()
	tt := ui.NewTester(e.View, 800, 600)
	waitForFrame(t, tt, func() bool { return len(e.quick.results) == 2 })
	if e.quick.results[0].folder != "notes" {
		t.Fatal("recent file was not listed first")
	}

	tt.Type("start")
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if picked != filepath.Join(root, "guide", "start.md") || e.quick.open {
		t.Fatalf("picked %q, panel open %v", picked, e.quick.open)
	}

	e.OpenQuick()
	waitForFrame(t, tt, func() bool { return len(e.quick.results) == 2 })
	tt.Type("guide start")
	tt.Frame()
	if len(e.quick.results) != 1 || e.quick.results[0].path != picked {
		t.Fatalf("path query returned %+v", e.quick.results)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if e.quick.open {
		t.Fatal("Escape did not dismiss quick open")
	}
}

func TestSidebarSortMenuUpdatesListAndTree(t *testing.T) {
	root := t.TempDir()
	a, z := filepath.Join(root, "a.md"), filepath.Join(root, "z.md")
	for _, path := range []string{a, z} {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(a, old, old); err != nil {
		t.Fatal(err)
	}
	e := New(doc.New(""), NewShared())
	e.sh.Folder, e.sh.Side = root, SideList
	saved := FileSort("unset")
	e.sh.OnFileSortChange = func() { saved = e.sh.FileSort }
	tt := ui.NewTester(e.View, 790, 570)
	tt.Frame()
	tt.Frame()
	sort, ok := tt.Access(locales.SortFiles())
	if !ok {
		t.Fatal("missing file sort button")
	}
	bounds := sort.Bounds
	tt.ClickAt(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	tt.Frame()
	if err := tt.Click(locales.SortNewest()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if e.folderFiles()[0].path != z || e.treeRows(root)[0].item.path != z || saved != SortNewest {
		t.Fatalf("sort did not reach both panes and the preferences callback: %s", saved)
	}
}

func TestTOCShowsUpdatedHeadingsAndJumps(t *testing.T) {
	e := New(doc.New("Intro\n\n# **First**\n\n"+strings.Repeat("text\n\n", 55)+"Second `item`\n---\n\n"+strings.Repeat("text\n\n", 20)), NewShared())
	e.Activate(0)
	e.InsertTOC()
	if !strings.HasPrefix(e.doc.Source(), "Intro\n\n[TOC]\n\n#") {
		t.Fatalf("unexpected directory location: %.60q", e.doc.Source())
	}
	tt := ui.NewTester(e.View, 820, 550)
	waitForFrame(t, tt, func() bool { return tt.HasText(locales.TableOfContents()) })
	if got := e.documentHeadings(); len(got) != 2 || got[0].text != "First" || got[1].text != "Second item" {
		t.Fatalf("incorrect heading labels: %+v", got)
	}
	e.doc.SetSource(strings.Replace(e.doc.Source(), "Second `item`", "Renamed", 1))
	tt.Frame()
	if err := tt.Click("Renamed"); err != nil {
		t.Fatal(err)
	}
	waitForFrame(t, tt, func() bool { return e.scroll.Y > 900 })
	if e.Active() >= 0 {
		t.Fatal("clicking a TOC link opened block editing")
	}
}
