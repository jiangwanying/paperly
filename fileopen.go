package main

import (
	"errors"
	"fmt"

	"github.com/egoist/mygo"

	"paperly/locales"
)

// fileDocument is the part of mygo.Document[string] used by the file panel.
type fileDocument interface {
	State() mygo.DocumentState
	Content() string
	Save() error
	Rename(string) error
	SetEdited(bool)
	Close()
}

const (
	switchSave = iota
	switchCancel
	switchDiscard
)

// switchTo asks before opening a replacement. A canceled close has no
// completion event in MyGo, so never leave an OnClosed handler waiting for
// a later, unrelated close. Keep the old window until the new file opens.
func (a *App) switchTo(win *mygo.Window, path string) {
	a.switchFile(win, path, func(name string) (int, error) {
		r, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: win, Type: mygo.MessageWarning, Title: name,
			Message: locales.SwitchPrompt(), Detail: locales.SwitchWarning(),
			Buttons:       []string{locales.SwitchSave(), locales.Cancel(), locales.SwitchDiscard()},
			DefaultButton: switchSave, CancelButton: switchCancel,
			DestructiveButtons: []int{switchDiscard},
		})
		return r.Button, err
	})
}

func (a *App) switchFile(win *mygo.Window, path string, ask func(string) (int, error)) {
	if a.docs == nil {
		return
	}
	if win == nil || a.set.OpenInNewWindow {
		a.openFileAt(path, 0)
		return
	}
	d := a.docs.ForWindow(win)
	if d == nil || d.Path() == path || a.switching[win] {
		return
	}
	a.switching[win] = true
	go func() {
		defer win.Update(func() { delete(a.switching, win) })
		finish, err := prepareSwitch(d, func() (int, error) { return ask(d.Name()) })
		if err != nil {
			showFileError(win, locales.OpFailed(), err)
			return
		}
		if win.IsDestroyed() {
			return
		}
		next, err := a.docs.Open(path)
		if err != nil {
			showOpenError(win, path, err)
			return
		}
		if next == d {
			return // another spelling or a hard link of the current file
		}
		win.Update(func() {
			if target := next.Window(); target != nil && !target.IsDestroyed() && !win.IsDestroyed() {
				finish()
			}
		})
	}()
}

// prepareSwitch returns the action to take on the UI thread after opening
// succeeds. Discard is consent for the exact text that was on screen when
// asked, never for a later edit made while the disk or dialog was busy.
func prepareSwitch(d fileDocument, ask func() (int, error)) (func(), error) {
	st, text := d.State(), d.Content()
	discard := false
	if st.Edited {
		choice, err := ask()
		if err != nil {
			return nil, err
		}
		if d.State() != st || d.Content() != text {
			return nil, mygo.ErrCanceled
		}
		switch choice {
		case switchSave:
			if err := d.Save(); err != nil {
				return nil, err
			}
			st, text = d.State(), d.Content()
			if st.Edited {
				return nil, mygo.ErrCanceled
			}
		case switchDiscard:
			discard = true
		default:
			return nil, mygo.ErrCanceled
		}
	}
	return func() {
		if d.State() != st || d.Content() != text {
			return
		}
		if discard {
			d.SetEdited(false)
		}
		d.Close()
	}, nil
}

// openFileAt opens a file and optionally jumps to a search result.
func (a *App) openFileAt(path string, line int) {
	go a.openFileTarget(path, line, "")
}

// Resolve anchors on the destination editor, including any unsaved changes.
func (a *App) openFileTarget(path string, line int, anchor string) {
	if a.docs == nil {
		return
	}
	d, err := a.docs.Open(path)
	if err != nil {
		showOpenError(nil, path, err)
		return
	}
	if w := d.Window(); w != nil && (line > 0 || anchor != "") {
		w.Update(func() {
			ed := a.Editor(w)
			if ed == nil || w.IsDestroyed() || ed.Path() != d.Path() {
				return
			}
			if anchor != "" {
				ed.JumpToAnchor(anchor)
			} else {
				ed.JumpTo(line)
			}
		})
	}
}

func showOpenError(win *mygo.Window, path string, err error) {
	showFileError(win, fmt.Sprintf("%s — %s", locales.OpenFailed(), path), err)
}

func showFileError(win *mygo.Window, message string, err error) {
	if errors.Is(err, mygo.ErrCanceled) {
		return
	}
	go func() {
		_, _ = mygo.Dialog.Message(mygo.MessageOptions{
			Parent: win, Type: mygo.MessageError, Title: locales.OpFailed(),
			Message: message, Detail: err.Error(), Buttons: []string{locales.Ok()},
		})
	}()
}
