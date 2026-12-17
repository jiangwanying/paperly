package editor

import (
	"cmp"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"paperly/locales"
)

type FileSort string

const (
	SortName     FileSort = ""
	SortNameDesc FileSort = "name-desc"
	SortNewest   FileSort = "newest"
	SortOldest   FileSort = "oldest"
)

func (sh *Shared) SetFileSort(order FileSort) {
	if sh.FileSort == order {
		return
	}
	sh.FileSort = order
	if sh.OnFileSortChange != nil {
		sh.OnFileSortChange()
	}
}

func sortFiles(files []fileItem, order FileSort) {
	slices.SortFunc(files, func(a, b fileItem) int {
		switch order {
		case SortNewest, SortOldest:
			// An unavailable modification time always sorts last.
			if a.mod.IsZero() != b.mod.IsZero() {
				if a.mod.IsZero() {
					return 1
				}
				return -1
			}
			if byDate := a.mod.Compare(b.mod); byDate != 0 {
				if order == SortNewest {
					return -byDate
				}
				return byDate
			}
		}
		byName := cmp.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
		if byName == 0 {
			byName = cmp.Compare(a.name, b.name)
		}
		if order == SortNameDesc {
			return -byName
		}
		return byName
	})
}

func (e *Editor) fileSortButton(c *ui.Context, t *ui.Theme) {
	button := ui.ButtonBase(c.Key("file-sort")).Width(36).Height(40).
		AlignItems(ui.Center).Justify(ui.Center).Label(locales.SortFiles())
	open := ui.Local(button, "open", func() bool { return false })
	if button.Hovered() || *open {
		button.Background(t.SurfaceHover)
	}
	button.OnClick(func() { *open = !*open })
	button.Children(func() { ui.Text(c, "↕").FontSize(e.sh.SideIcon).TextColor(t.TextMuted) })
	ui.Popover(c, button, open, func() {
		ui.Column(c).MinWidth(144).Children(func() {
			for _, item := range []struct {
				order FileSort
				label string
			}{
				{SortName, locales.SortNameAsc()},
				{SortNameDesc, locales.SortNameDesc()},
				{SortNewest, locales.SortNewest()},
				{SortOldest, locales.SortOldest()},
			} {
				row := ui.ButtonBase(c.Key(item.order)).AlignSelf(ui.Stretch).Padding(6, 10).Radius(4).
					OnClick(func() {
						e.sh.SetFileSort(item.order)
						*open = false
					})
				on := item.order == e.sh.FileSort
				if on || row.Hovered() {
					row.Background(t.SurfaceHover)
				}
				row.Children(func() {
					label := ui.Text(c, item.label).FontSize(e.sideSize(-1)).TextColor(t.Text)
					if on {
						label.Bold()
					}
				})
			}
		})
	})
}
