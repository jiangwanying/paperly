package main

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"

	"paperly/locales"
)

func TestUpdateResultView(t *testing.T) {
	a := NewApp(DefaultSettings(), "")
	const current, newer = "0.2.1", "0.2.2"
	networkErr := errors.New("network unavailable")
	for _, tc := range []struct {
		name, latest, title, detail string
		fetchErr                    error
		wantDownload                bool
	}{
		{"current", current, locales.UpToDate(), locales.UpToDateDetail(current), nil, false},
		{"newer", newer, locales.UpdateFound(newer), locales.UpdateFoundDetail(current, newer), nil, true},
		{"failed", "", locales.UpdateFailed(), locales.UpdateFailedDetail(networkErr.Error()), networkErr, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := updateResultForRelease(current, tc.latest, tc.fetchErr)
			if result.download != tc.wantDownload {
				t.Fatalf("download available = %v, want %v", result.download, tc.wantDownload)
			}
			var closed, downloaded int
			newDialog := func() *ui.Tester {
				tt := ui.NewTester(func(c *ui.Context) {
					a.updateView(c, result, func() { closed++ }, func() { downloaded++ })
				}, updateWindowWidth, updateWindowHeight)
				tt.Frame()
				tt.Frame()
				return tt
			}
			tt := newDialog()
			if icon, ok := tt.AccessByRole(ui.RoleImage, "Paperly"); !ok || icon.Bounds.W <= 0 || icon.Bounds.H <= 0 {
				t.Fatal("Paperly icon is missing from the update result")
			}
			for _, label := range []string{tc.title, tc.detail, locales.Ok()} {
				if bounds, ok := tt.Find(label); !ok || bounds.W <= 0 || bounds.H <= 0 {
					t.Errorf("%q is missing from the update result", label)
				}
			}
			if _, ok := tt.AccessByRole(ui.RoleButton, locales.OpenDownloadPage()); ok != tc.wantDownload {
				t.Errorf("download button visible = %v, want %v", ok, tc.wantDownload)
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if closed != 1 || downloaded != 0 {
				t.Fatalf("Escape closed %d times and opened %d downloads", closed, downloaded)
			}
			tt = newDialog()
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			wantDownloads := 0
			if tc.wantDownload {
				wantDownloads = 1
			}
			if closed != 2 || downloaded != wantDownloads {
				t.Fatalf("Enter brought the totals to %d closes and %d downloads", closed, downloaded)
			}
		})
	}
}

// newerThan compares the build's version with the newest release's: the
// three numbers count up, unreadable ones never count as newer.
func TestNewerThan(t *testing.T) {
	same := []string{"0.1.0", "v0.1.0", "0.1"}
	for _, cur := range same {
		if newerThan(cur, cur) {
			t.Errorf("v%s counts as newer than itself", cur)
		}
	}
	for _, c := range []struct{ cur, latest string }{
		{"0.1.0", "0.1.1"}, {"0.1.0", "0.2.0"}, {"0.1.0", "1.0.0"},
		{"0.1.0", "v1.0.0"}, {"0.9.9", "1.0.0"},
	} {
		if !newerThan(c.cur, c.latest) {
			t.Errorf("v%s missed that v%s is newer", c.cur, c.latest)
		}
	}
	// Lower or unreadable is not newer.
	for _, c := range []struct{ cur, latest string }{
		{"0.2.0", "0.1.0"}, {"1.0.0", "0.9.9"}, {"0.1.0", "abc"},
		{"0.1.0", "v"}, {"0.1.0", ""}, {"0.1.0", "0.1.0-beta"},
	} {
		if newerThan(c.cur, c.latest) {
			t.Errorf("v%s took v%s as newer", c.cur, c.latest)
		}
	}
}

// parseSemver reads the shapes a release tag arrives in.
func TestParseSemver(t *testing.T) {
	if v, ok := parseSemver("v0.1.1"); !ok || v != [3]int{0, 1, 1} {
		t.Errorf("v0.1.1 is %v %v", v, ok)
	}
	if v, ok := parseSemver("1.2"); !ok || v != [3]int{1, 2, 0} {
		t.Errorf("1.2 is %v %v", v, ok)
	}
	for _, bad := range []string{"", "v", "abc", "1.2.x", "-1.0.0", "1.2.3.4"} {
		if _, ok := parseSemver(bad); ok {
			t.Errorf("%q parsed as a version", bad)
		}
	}
}
