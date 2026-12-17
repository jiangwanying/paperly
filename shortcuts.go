package main

import (
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"paperly/locales"
)

type keyBinding struct{ action, keys string }

type keyGroup struct {
	title string
	keys  []keyBinding
}

func (a *App) showShortcuts(_ *mygo.MenuItem, win *mygo.Window) {
	if a.shortcuts != nil && !a.shortcuts.IsDestroyed() {
		a.shortcuts.Show()
		a.shortcuts.Focus()
		return
	}
	w := mygo.NewWindow(mygo.WindowOptions{
		Title: locales.Shortcuts(), Parent: win, Width: 540, Height: 610,
		MinWidth: 390, MinHeight: 360, DisableFullScreen: true,
		Content: ui.View(a.shortcutsView),
	})
	a.shortcuts = w
	w.OnClosed(func() { a.shortcuts = nil })
}

func (a *App) shortcutsView(c *ui.Context) {
	m := mygo.App.Menu()
	if m == nil {
		return
	}
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		ui.Text(c, locales.Shortcuts()).FontSize(21).Bold().Padding(19, 24, 13, 24)
		ui.Box(c).Height(1).AlignSelf(ui.Stretch).Background(t.Border)
		ui.Scroll(c).Grow(1).Padding(8, 24, 24, 24).Children(func() {
			for _, group := range shortcutGroups(m.Items(), runtime.GOOS == "darwin") {
				ui.Text(c, group.title).FontSize(13).Bold().TextColor(t.TextMuted).Padding(15, 0, 5, 0)
				for _, key := range group.keys {
					ui.Row(c).AlignSelf(ui.Stretch).AlignItems(ui.Center).Gap(16).Padding(6, 0).Children(func() {
						ui.Text(c, key.action).Grow(1)
						ui.Text(c, key.keys).Shrink(0).Padding(3, 7).Radius(4).Background(t.Surface)
					})
				}
			}
		})
	})
}

// The prepared native menu includes MyGo's default shortcuts for roles
// such as Save and Copy. Reading it here keeps the help in sync.
func shortcutGroups(items []*mygo.MenuItem, mac bool) []keyGroup {
	var out []keyGroup
	for _, menu := range items {
		if menu == nil || menu.Hidden {
			continue
		}
		group := keyGroup{title: menu.Label}
		for _, item := range menu.Submenu {
			if item != nil && !item.Hidden && item.Accelerator != "" {
				group.keys = append(group.keys, keyBinding{item.Label, formatShortcut(item.Accelerator, mac)})
			}
		}
		if group.title == locales.MenuEdit() {
			group.keys = append(group.keys, keyBinding{locales.LeaveBlock(), "Esc"})
		}
		if len(group.keys) != 0 {
			out = append(out, group)
		}
	}
	return out
}

func formatShortcut(accel string, mac bool) string {
	parts := strings.Split(accel, "+")
	for i, part := range parts {
		switch part {
		case "CmdOrCtrl":
			if mac {
				parts[i] = "⌘"
			} else {
				parts[i] = "Ctrl"
			}
		case "Alt":
			if mac {
				parts[i] = "⌥"
			}
		case "Shift":
			if mac {
				parts[i] = "⇧"
			}
		case "Ctrl", "Control":
			if mac {
				parts[i] = "⌃"
			}
		case "Cmd", "Command":
			if mac {
				parts[i] = "⌘"
			}
		case "Plus":
			parts[i] = "+"
		}
	}
	if mac {
		return strings.Join(parts, "")
	}
	return strings.Join(parts, "+")
}
