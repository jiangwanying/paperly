package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"paperly/locales"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The project's home on GitHub, and the endpoint that names the newest
// release: the update check asks the latter about the former.
const (
	repoURL     = "https://github.com/jiangwanying/paperly"
	releasesURL = repoURL + "/releases/latest"
	releaseAPI  = "https://api.github.com/repos/jiangwanying/paperly/releases/latest"
)

type updateResult struct {
	message  string
	detail   string
	download bool
}

// checkForUpdates is called on the UI thread. Only the request and the
// blocking system dialog run in the worker.
func (a *App) checkForUpdates(parent *mygo.Window) {
	if a.updateWindow != nil && !a.updateWindow.IsDestroyed() {
		a.updateWindow.Show()
		return
	}
	if a.updateChecking {
		return
	}
	if parent == nil {
		parent = mygo.FocusedWindow()
	}
	a.updateChecking = true
	go func() {
		latest, err := fetchLatestRelease()
		result := updateResultForRelease(version, latest, err)
		if runtime.GOOS != "windows" {
			result.showSystemDialog()
		}
		mygo.RunOnMain(func() {
			a.updateChecking = false
			if runtime.GOOS == "windows" {
				a.showWindowsUpdate(parent, result)
			}
		})
	}()
}

func updateResultForRelease(current, latest string, err error) updateResult {
	switch {
	case err != nil:
		return updateResult{message: locales.UpdateFailed(), detail: locales.UpdateFailedDetail(err.Error())}
	case newerThan(current, latest):
		return updateResult{message: locales.UpdateFound(latest), detail: locales.UpdateFoundDetail(current, latest), download: true}
	default:
		return updateResult{message: locales.UpToDate(), detail: locales.UpToDateDetail(current)}
	}
}

func (r updateResult) showSystemDialog() {
	opts := mygo.MessageOptions{
		Title:   "Paperly",
		Message: r.message,
		Detail:  r.detail,
		Buttons: []string{locales.Ok()},
	}
	if r.download {
		opts.Buttons = []string{locales.OpenDownloadPage(), locales.Ok()}
		opts.CancelButton = 1
	}
	answer, err := mygo.Dialog.Message(opts)
	if err == nil && r.download && answer.Button == 0 {
		openURL(releasesURL)
	}
}

const updateWindowWidth, updateWindowHeight = 420, 230

// The Windows system dialog only exposes preset icons. Use a MyGo child
// window so the result can display the same Paperly icon as About.
func (a *App) showWindowsUpdate(parent *mygo.Window, result updateResult) {
	if parent == nil || parent.IsDestroyed() {
		parent = mygo.FocusedWindow()
	}
	var w *mygo.Window
	w = mygo.NewWindow(mygo.WindowOptions{
		Title:             "Paperly",
		Width:             updateWindowWidth,
		Height:            updateWindowHeight,
		UseContentSize:    true,
		Hidden:            true,
		DisableResize:     true,
		DisableFullScreen: true,
		Parent:            parent,
		Modal:             parent != nil,
		Content: ui.View(func(c *ui.Context) {
			a.updateView(c, result, func() { w.Close() }, func() { openURL(releasesURL) })
		}),
	})
	w.SetMenu(mygo.NewMenu(nil))
	w.OnClosed(func() { a.updateWindow = nil })
	a.updateWindow = w
	w.Show()
}

func (a *App) updateView(c *ui.Context, result updateResult, closePanel, openDownload func()) {
	c.SetTheme(a.shared.Look(c.Theme()))
	c.OnShortcut(0, ui.KeyEscape, closePanel)

	ui.Column(c).Fill().Padding(18, 24).Gap(12).Children(func() {
		if icon := appIcon(); icon != nil {
			ui.Image(c, icon).Width(48).Height(48).AlignSelf(ui.Center).Label("Paperly")
		}
		ui.Scroll(c).Grow(1).Children(func() {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Text(c, result.message).FillWidth().FontSize(18).Bold().TextAlign(ui.Center)
				ui.Text(c, result.detail).FillWidth().FontSize(14).TextAlign(ui.Center)
			})
		})
		ui.Row(c).Justify(ui.End).Gap(8).Children(func() {
			label, action := locales.Ok(), closePanel
			if result.download {
				ui.Button(c, locales.Ok()).OnClick(closePanel)
				label = locales.OpenDownloadPage()
				action = func() {
					closePanel()
					openDownload()
				}
			}
			ui.PrimaryButton(c, label).AutoFocus().OnClick(action)
		})
	})
}

// fetchLatestRelease asks the release API which version is newest. The
// answer's tag reads v0.1.1; only the numbers matter.
func fetchLatestRelease() (string, error) {
	req, err := http.NewRequest(http.MethodGet, releaseAPI, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "paperly-"+version)
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var body struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", err
	}
	if body.TagName == "" {
		return "", fmt.Errorf("%s", "the release names no version")
	}
	return strings.TrimPrefix(strings.TrimSpace(body.TagName), "v"), nil
}

// newerThan reports whether latest is a newer release than the build's own
// version: the three numbers count up, anything unreadable does not count.
func newerThan(current, latest string) bool {
	c, ok := parseSemver(current)
	if !ok {
		return false
	}
	l, ok := parseSemver(latest)
	if !ok {
		return false
	}
	return l[0] > c[0] || (l[0] == c[0] && (l[1] > c[1] ||
		(l[1] == c[1] && l[2] > c[2])))
}

// parseSemver reads "v1.2.3", "1.2.3" and the like into the three numbers;
// anything else is not a version.
func parseSemver(s string) ([3]int, bool) {
	var out [3]int
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if s == "" {
		return out, false
	}
	parts := strings.Split(s, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// openURL hands an address to the system, which opens it with whatever the
// platform opens addresses with.
func openURL(url string) {
	switch runtime.GOOS {
	case "darwin":
		exec.Command("open", url).Start()
	case "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	default:
		exec.Command("xdg-open", url).Start()
	}
}
