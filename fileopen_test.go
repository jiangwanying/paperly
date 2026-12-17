package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

type panelDocument struct {
	state     mygo.DocumentState
	text      string
	saveErr   error
	renameErr error
	closed    bool
}

func (d *panelDocument) State() mygo.DocumentState { return d.state }
func (d *panelDocument) Content() string           { return d.text }
func (d *panelDocument) SetEdited(v bool)          { d.state.Edited = v }
func (d *panelDocument) Close()                    { d.closed = true }
func (d *panelDocument) Save() error {
	if d.saveErr == nil {
		d.state.Edited = false
	}
	return d.saveErr
}

func (d *panelDocument) Rename(name string) error {
	if d.renameErr != nil {
		return d.renameErr
	}
	to := filepath.Join(filepath.Dir(d.state.Path), name)
	if err := os.Rename(d.state.Path, to); err != nil {
		return err
	}
	d.state.Path = to
	return nil
}

func TestSwitchCanceledOrSaveFailed(t *testing.T) {
	for _, tc := range []struct {
		name          string
		choice        int
		saveErr, want error
	}{
		{"cancel", switchCancel, nil, mygo.ErrCanceled},
		{"dismiss", -1, nil, mygo.ErrCanceled},
		{"save dialog canceled", switchSave, mygo.ErrCanceled, mygo.ErrCanceled},
		{"write failed", switchSave, os.ErrPermission, os.ErrPermission},
		{"file conflict", switchSave, mygo.ErrDocumentChanged, mygo.ErrDocumentChanged},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &panelDocument{state: mygo.DocumentState{Edited: true}, text: "draft", saveErr: tc.saveErr}
			finish, err := prepareSwitch(d, func() (int, error) { return tc.choice, nil })
			if !errors.Is(err, tc.want) || finish != nil || d.closed || !d.state.Edited || d.text != "draft" {
				t.Fatalf("unexpected continuation or lost changes: err=%v, doc=%+v", err, d)
			}
		})
	}
}

func TestSwitchWaitsForSuccessfulOpenAndRejectsStaleDiscard(t *testing.T) {
	for _, choice := range []int{switchDiscard, switchSave} {
		d := &panelDocument{state: mygo.DocumentState{Edited: true}, text: "draft"}
		ask := func() (int, error) { return choice, nil }
		finish, err := prepareSwitch(d, ask)
		if err != nil || d.closed || d.state.Edited != (choice == switchDiscard) {
			t.Fatalf("source closed or discarded before open: %+v %v", d, err)
		}
		// A failed open leaves the action unused. Even a successful one
		// can't close the old window if another edit arrived meanwhile.
		d.text, d.state.Edited = "new draft", true
		finish()
		if d.closed || !d.state.Edited {
			t.Fatalf("later edit was lost: %+v", d)
		}
		finish, err = prepareSwitch(d, ask)
		if err != nil {
			t.Fatal(err)
		}
		finish()
		if !d.closed || d.state.Edited {
			t.Fatalf("successful switch left source open: %+v", d)
		}
	}
}

func TestRenameOpenDraftUsesDocumentWithoutSaving(t *testing.T) {
	dir := t.TempDir()
	old, next := filepath.Join(dir, "old.md"), filepath.Join(dir, "new.md")
	if err := os.WriteFile(old, []byte("disk"), 0600); err != nil {
		t.Fatal(err)
	}
	d := &panelDocument{state: mygo.DocumentState{Path: old, Edited: true}, text: "draft", renameErr: os.ErrPermission}
	move := func() error { return renameInTree(old, next, []fileDocument{d}, nil) }
	if err := move(); !errors.Is(err, os.ErrPermission) || d.closed || !d.state.Edited || d.text != "draft" {
		t.Fatalf("failed rename changed the document: %+v %v", d, err)
	}
	d.renameErr = nil
	d.state.Conflict = true
	if err := move(); !errors.Is(err, mygo.ErrDocumentChanged) {
		t.Fatalf("conflict: %v", err)
	}
	d.state.Conflict = false
	if err := move(); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(next); err != nil || string(b) != "disk" ||
		d.closed || !d.state.Edited || d.state.Path != next || d.text != "draft" {
		t.Fatalf("draft and saved version must remain distinct: %q %+v %v", b, d, err)
	}
}

func TestRenameDirectoryProtectsOpenChildren(t *testing.T) {
	root := t.TempDir()
	old, next := filepath.Join(root, "old"), filepath.Join(root, "new")
	if err := os.Mkdir(old, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(old, "a.md")
	if err := os.WriteFile(path, []byte("saved"), 0600); err != nil {
		t.Fatal(err)
	}
	d := &panelDocument{state: mygo.DocumentState{Path: path, Edited: true}, text: "draft"}
	for _, state := range []mygo.DocumentState{{Path: path, Edited: true}, {Path: path, Conflict: true}, {Path: path, Deleted: true}} {
		d.state = state
		if err := renameInTree(old, next, []fileDocument{d}, nil); err == nil || d.closed || d.state != state {
			t.Fatalf("folder moved despite unresolved document: %+v %v", d, err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("folder changed: %v", err)
		}
	}
	d.state = mygo.DocumentState{Path: path}
	err := renameInTree(old, next, []fileDocument{d}, func(p string) error {
		if p != filepath.Join(next, "a.md") {
			t.Errorf("reopening %q", p)
		}
		return os.ErrPermission
	})
	if !errors.Is(err, os.ErrPermission) || d.closed {
		t.Fatalf("failed reopen should keep source visible: %+v %v", d, err)
	}
}

func TestRenameRejectsMissingButOpenDestination(t *testing.T) {
	dir := t.TempDir()
	old, next := filepath.Join(dir, "old.md"), filepath.Join(dir, "open.md")
	if err := os.WriteFile(old, []byte("saved"), 0600); err != nil {
		t.Fatal(err)
	}
	dest := &panelDocument{state: mygo.DocumentState{Path: next, Deleted: true, Edited: true}}
	if err := renameInTree(old, next, []fileDocument{dest}, nil); err == nil {
		t.Fatal("replaced an open missing file")
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatal(err)
	}
}

func TestAppRestoresMathPreference(t *testing.T) {
	s := DefaultSettings()
	if !NewApp(s, "").shared.Math {
		t.Fatal("math should default to on")
	}
	off := false
	s.Math = &off
	if NewApp(s, "").shared.Math {
		t.Fatal("disabled math should survive restart")
	}
}
