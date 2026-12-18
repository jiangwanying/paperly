package main

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

func TestStartupArgsSkipsMissingLastFile(t *testing.T) {
	args := []string{"Paperly"}
	set := &Settings{RestoreLast: true, LastFile: filepath.Join(t.TempDir(), "removed.md")}
	if got := startupArgs(args, set); !slices.Equal(got, args) {
		t.Fatalf("startup arguments = %q, want %q for a missing file", got, args)
	}
}

// Settings survive a round trip, and a broken file leaves the defaults.
func TestSettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := DefaultSettings()
	s.Language = "en"
	s.Sidebar = false
	s.SidebarWidth = 260
	s.Theme = "dark"
	s.SidebarFont = 16
	s.SidebarIcon = 18
	if err := SaveSettings(path, s); err != nil {
		t.Fatal(err)
	}

	got := LoadSettings(path)
	if got.Language != "en" || got.Sidebar || got.SidebarWidth != 260 || got.Theme != "dark" {
		t.Errorf("read back %+v", got)
	}
	if got.SidebarFont != 16 || got.SidebarIcon != 18 {
		t.Errorf("the panel's sizes came back as %v / %v", got.SidebarFont, got.SidebarIcon)
	}

	// No temporary file is left behind.
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("a temporary file is left: %v", err)
	}
}

func TestSettingsDefaults(t *testing.T) {
	dir := t.TempDir()

	missing := LoadSettings(filepath.Join(dir, "none.json"))
	// A first run opens on the page alone: no panel until it is asked for.
	if missing.Language != "zh-Hans" || missing.Sidebar || missing.Theme != "auto" {
		t.Errorf("missing file gives %+v", missing)
	}

	broken := filepath.Join(dir, "broken.json")
	if err := os.WriteFile(broken, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := LoadSettings(broken)
	if got.Language != "zh-Hans" || got.SidebarWidth != 270 {
		t.Errorf("broken file gives %+v", got)
	}
}

// The search paints pink until another color is chosen, and both the color
// of the user's own and the colors of their theme survive a round trip.
func TestSettingsColors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := DefaultSettings()
	if s.FindColor != "pink" || s.FindCustom == "" {
		t.Fatalf("a first run starts with %q / %q", s.FindColor, s.FindCustom)
	}
	s.FindColor = "custom"
	s.FindCustom = "#abcdef"
	s.Theme = "custom"
	s.ThemeColors = ThemeColors{
		Background: "#101010",
		Text:       "#eeeeee",
		Accent:     "#123456",
		Surface:    "#181818",
		Border:     "#303030",
	}
	if err := SaveSettings(path, s); err != nil {
		t.Fatal(err)
	}
	got := LoadSettings(path)
	if got.FindColor != "custom" || got.FindCustom != "#abcdef" {
		t.Errorf("the search color came back as %q / %q", got.FindColor, got.FindCustom)
	}
	if got.Theme != "custom" || got.ThemeColors.Accent != "#123456" || got.ThemeColors.Text != "#eeeeee" {
		t.Errorf("the theme colors came back as %+v", got.ThemeColors)
	}
}

// The timer must own the settings as they stood at the last touch, including
// optional booleans. Changing live fields later must not affect its write.
func TestSaverDebouncedSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	synctest.Test(t, func(t *testing.T) {
		s := DefaultSettings()
		sv := newSaver(path, s)
		sv.touch()
		time.Sleep(300 * time.Millisecond)
		s.Language = "en"
		s.Math = new(false)
		s.ShowStatusBar = new(true)
		sv.touch()
		s.Language = "zh-Hans"
		*s.Math = true
		*s.ShowStatusBar = false
		time.Sleep(300 * time.Millisecond)
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("saved too early: %v", err)
		}
		time.Sleep(201 * time.Millisecond)
		synctest.Wait()
		got := LoadSettings(path)
		if got.Language != "en" || got.Math == nil || *got.Math || got.ShowStatusBar == nil || !*got.ShowStatusBar {
			t.Fatalf("delayed write did not keep its snapshot: %+v", got)
		}
	})
}

func TestSettingsConcurrentWrites(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(path+".tmp", []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 12 {
		wg.Go(func() {
			s := DefaultSettings()
			s.ReadingSpeed = 500 + i
			if err := SaveSettings(path, s); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if speed := LoadSettings(path).ReadingSpeed; speed < 500 || speed >= 512 {
		t.Fatalf("incomplete settings: speed %d", speed)
	}
	if p, err := os.ReadFile(path + ".tmp"); err != nil || string(p) != "unrelated" {
		t.Fatalf("unrelated temp file changed: %q, %v", p, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 2 {
		t.Fatalf("files left behind: %v, %v", entries, err)
	}
}

// Simulate an expired timer that only gets the write lock after the UI
// has scheduled another edit or flushed the final state for quit.
func TestSaverRejectsStaleWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	synctest.Test(t, func(t *testing.T) {
		s := DefaultSettings()
		sv := newSaver(path, s)
		sv.touch()
		old := sv.pending
		s.Theme = "dark"
		sv.touch()
		if err := sv.write(old); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		if got := LoadSettings(path).Theme; got != "dark" {
			t.Fatalf("new timer canceled: %q", got)
		}

		sv.touch()
		old = sv.pending
		s.LastFile = "latest.md"
		if err := sv.flush(); err != nil {
			t.Fatal(err)
		}
		if err := sv.write(old); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		if got := LoadSettings(path).LastFile; got != "latest.md" {
			t.Fatalf("quit state overwritten: %q", got)
		}
	})
}
