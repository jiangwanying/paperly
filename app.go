package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"paperly/internal/editor"
	"paperly/locales"
)

// App is what every window shares: the documents, the settings, and the
// editor each window shows.
type App struct {
	shared *editor.Shared
	set    *Settings
	saver  *saver

	findWell    ui.Color              // the search color the settings' well shows, whole
	shortcuts   *mygo.Window          // the keyboard shortcuts window
	prefs       *mygo.Window          // the preferences window, while it is open
	about       *mygo.Window          // the about panel, while it is open
	switching   map[*mygo.Window]bool // UI thread, one switch per window
	trash       func(string) error    // the wastebasket, which a test takes in hand
	prefsParent *mygo.Window          // the window it was opened from
	prefsTab    string                // the category it shows
	prefsFilter string                // what its search field holds

	updateWindow   *mygo.Window // the Windows update result, while it is open
	updateChecking bool         // UI thread, one request at a time

	mu             sync.Mutex
	docs           *mygo.Documents[string]
	wins           map[*mygo.Window]*editor.Editor
	last           *mygo.Window
	lastClosedPath string
}

// NewApp makes the app's state. Call it before mygo.NewDocuments.
func NewApp(set *Settings, settingsPath string) *App {
	sh := editor.NewShared()
	sh.SideWidth = set.SidebarWidth
	sh.Size = set.FontSize
	sh.SideFont = set.SidebarFont
	sh.SideIcon = set.SidebarIcon
	sh.LineHeight = set.LineHeight
	sh.Measure = set.Measure
	sh.ShowStatusBar = set.ShowStatusBar == nil || *set.ShowStatusBar
	sh.Folder = set.Folder
	sh.FileSort = editor.FileSort(set.FileSort)
	sh.RecentDocuments = mygo.App.RecentDocuments
	sh.WrapCode = set.WrapCode
	sh.Math = set.Math == nil || *set.Math
	sh.ImageDir = set.ImageDir
	sh.ImagePath = set.ImagePath
	sh.PasteImage = set.PasteImage
	sh.ReadingSpeed = set.ReadingSpeed
	sh.Theme = set.Theme
	sh.FindColor = set.FindColor
	sh.FindCustom = editor.ColorOr(ui.RGBA(255, 120, 180, 0.35), set.FindCustom, 0.35)
	sh.Custom = editor.CustomTheme{
		Background: editor.ColorOr(ui.Color{}, set.ThemeColors.Background, 1),
		Text:       editor.ColorOr(ui.Color{}, set.ThemeColors.Text, 1),
		Accent:     editor.ColorOr(ui.Color{}, set.ThemeColors.Accent, 1),
		Surface:    editor.ColorOr(ui.Color{}, set.ThemeColors.Surface, 1),
		Border:     editor.ColorOr(ui.Color{}, set.ThemeColors.Border, 1),
	}
	switch {
	case !set.Sidebar:
		sh.Side = editor.SideNone
	case set.SidebarMode == "tree":
		sh.Side = editor.SideTree
	case set.SidebarMode == "list":
		sh.Side = editor.SideList
	default:
		sh.Side = editor.SideOutline
	}
	a := &App{
		shared:    sh,
		set:       set,
		saver:     newSaver(settingsPath, set),
		wins:      map[*mygo.Window]*editor.Editor{},
		findWell:  editor.Opaque(sh.FindCustom),
		switching: make(map[*mygo.Window]bool),
		trash:     mygo.Shell.TrashItem,
	}
	sh.OpenAnchor = func(_ *mygo.Window, path, anchor string) {
		go a.openFileTarget(path, 0, anchor)
	}
	// The folder the file panel shows is remembered too.
	sh.OnFolderChange = func() {
		a.set.Folder = sh.Folder
		a.saver.touch()
	}
	sh.OnFileSortChange = func() {
		a.set.FileSort = string(sh.FileSort)
		a.saver.touch()
	}
	// The panel is a setting: opening or closing it is remembered at once.
	sh.OnSideChange = func() {
		switch sh.Side {
		case editor.SideOutline:
			a.set.Sidebar, a.set.SidebarMode = true, "outline"
		case editor.SideTree:
			a.set.Sidebar, a.set.SidebarMode = true, "tree"
		case editor.SideList:
			a.set.Sidebar, a.set.SidebarMode = true, "list"
		default:
			a.set.Sidebar, a.set.SidebarMode = false, ""
		}
		a.set.SidebarWidth = sh.SideWidth
		a.saver.touch()
	}
	// The menu bar and the settings' title are native, and their words were
	// fixed when they were first made; the windows redraw themselves, for
	// they take their words each frame. A change of language, then, builds
	// them again. The listener runs where the change does, the main thread,
	// as the menu wants.
	mygo.App.OnLocaleChanged(func(string) { a.rebuildNative() })
	return a
}

// rebuildNative makes again the pieces the system draws once: the menu bar,
// and the settings window's title while it is open.
func (a *App) rebuildNative() {
	mygo.App.SetMenu(a.menu())
	if a.shortcuts != nil && !a.shortcuts.IsDestroyed() {
		a.shortcuts.SetTitle(locales.Shortcuts())
		a.shortcuts.Invalidate()
	}
	if a.prefs != nil && !a.prefs.IsDestroyed() {
		a.prefs.SetTitle(locales.Settings())
	}
}

// Editor is the editor of a window, or nil. Menu commands come with the
// window they act on; a menu item chosen while no window has the focus, as
// on macOS with every window closed, falls back to the last one.
func (a *App) Editor(win *mygo.Window) *editor.Editor {
	if win == nil {
		win = mygo.FocusedWindow()
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if win == nil {
		win = a.last
	}
	return a.wins[win]
}

func (a *App) register(win *mygo.Window, ed *editor.Editor) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.wins[win] = ed
	a.last = win
}

func (a *App) unregister(win *mygo.Window, path string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if path != "" {
		a.lastClosedPath = path
	}
	delete(a.wins, win)
	delete(a.switching, win)
	if a.last == win {
		a.last = nil
	}
}

// cmd runs fn on the editor of win, when there is one.
func (a *App) cmd(win *mygo.Window, fn func(ed *editor.Editor)) {
	if ed := a.Editor(win); ed != nil {
		fn(ed)
	}
}

// cmdChecked runs fn and reports what it returns, for a menu item's check
// mark.
func (a *App) cmdChecked(win *mygo.Window, fn func(ed *editor.Editor) bool) bool {
	if ed := a.Editor(win); ed != nil {
		return fn(ed)
	}
	return false
}

// openFolder asks for a folder and shows it in the file panel, as Typora's
// 打开文件夹 does: the panel lists the Markdown files under it.
func (a *App) openFolder(_ *mygo.MenuItem, win *mygo.Window) {
	if win == nil {
		win = mygo.FocusedWindow()
	}
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    win,
			Title:     locales.OpenFolderTitle(),
			Directory: true,
			Message:   locales.ChooseFolder(),
		})
		if err != nil {
			showFileError(win, locales.OpenFailed(), err)
			return
		}
		if len(paths) == 0 {
			return
		}
		if win != nil {
			win.Update(func() {
				if !win.IsDestroyed() {
					a.shared.SetFolder(paths[0])
				}
			})
		} else {
			mygo.RunOnMain(func() { a.shared.SetFolder(paths[0]) })
		}
	}()
}

// lastPath prefers the active document. Closing the final window can start
// a quit after the editor has already been removed.
func (a *App) lastPath() string {
	if ed := a.Editor(nil); ed != nil {
		if p := ed.Path(); p != "" {
			return p
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastClosedPath
}

// The files of the panel are the app's to change on the disk: renaming
// brings the windows that show the file along, deleting moves it to the
// trash and closes those windows, and the hits of the folder's search open
// at the line they found.

// renameFile lets MyGo move a live document in place, retaining the undo
// history, change tracking and recovery copy. A directory move has no such
// API. Only clean documents can be reopened safely under their new names.
func (a *App) renameFile(oldPath, newPath string) error {
	var open []fileDocument
	if a.docs != nil {
		for _, d := range a.docs.Documents() {
			open = append(open, d)
		}
	}
	return renameInTree(oldPath, newPath, open, func(path string) error {
		_, err := a.docs.Open(path)
		return err
	})
}

func renameInTree(oldPath, newPath string, open []fileDocument, reopen func(string) error) error {
	if filepath.Dir(oldPath) != filepath.Dir(newPath) {
		return os.ErrInvalid
	}
	// Stat would overlook an existing symlink whose target no longer exists.
	if _, err := os.Lstat(newPath); err == nil {
		return errors.New(locales.NameExists())
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var exact fileDocument
	var children []fileDocument
	for _, d := range open {
		st := d.State()
		// A missing file can still have an open buffer at the destination.
		if underPath(st.Path, newPath) {
			return errors.New(locales.NameExists())
		}
		if st.Path == oldPath {
			if st.Conflict || st.Deleted {
				return mygo.ErrDocumentChanged
			}
			exact = d
		} else if underPath(st.Path, oldPath) {
			if st.Edited || st.Conflict || st.Deleted {
				return errors.New(locales.RenameBlocked())
			}
			children = append(children, d)
		}
	}
	if exact != nil {
		return exact.Rename(filepath.Base(newPath))
	}
	if err := os.Rename(oldPath, newPath); err != nil {
		return err
	}
	var failures []error
	for _, d := range children {
		old := d.State().Path
		path := renamedPath(old, oldPath, newPath)
		if path == "" {
			continue // already moved by the file watcher
		}
		if err := reopen(path); err != nil {
			failures = append(failures, err)
			continue
		}
		// Opening a window can process events, including typing in the old one.
		if st := d.State(); st.Path == old && !st.Edited && !st.Conflict {
			d.Close()
		}
	}
	return errors.Join(failures...)
}

// renamedPath is where a document goes when the file or the folder it was
// read from was renamed, "" when it was not touched.
func renamedPath(path, oldPath, newPath string) string {
	if path == oldPath {
		return newPath
	}
	if strings.HasPrefix(path, oldPath+string(os.PathSeparator)) {
		return newPath + path[len(oldPath):]
	}
	return ""
}

// deleteFile moves a file or a folder of the panel to the trash of the
// system, and closes the windows that show it. A document with something
// written but unsaved keeps the delete from happening, so that what was
// written is not thrown away with the file.
func (a *App) deleteFile(path string) error {
	a.mu.Lock()
	docs := a.docs
	a.mu.Unlock()
	if docs != nil {
		for _, d := range docs.Documents() {
			st := d.State()
			if (st.Edited || st.Conflict) && underPath(st.Path, path) {
				return fmt.Errorf("%s", locales.UnsavedBlock())
			}
		}
	}
	if err := a.trash(path); err != nil {
		return err
	}
	if docs != nil {
		for _, d := range docs.Documents() {
			if underPath(d.State().Path, path) {
				if w := d.Window(); w != nil {
					w.Close()
				}
			}
		}
	}
	return nil
}

// underPath tells whether path is dir itself or a file of it.
func underPath(path, dir string) bool {
	return path == dir || strings.HasPrefix(path, dir+string(os.PathSeparator))
}
