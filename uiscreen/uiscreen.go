// Package uiscreen is an open screen file of package ui/screen: the layout
// of any program, be it a game or not. The visual editor changes it, and the
// project journal keeps every change, so that a crash loses nothing.
package uiscreen

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/gogpu/ui/screen"
	"github.com/gogpu/ui/screen/designer"
	"github.com/trogonengine/core"
	"github.com/trogonengine/editor/document"
)

// Session is a screen being edited.
type Session struct {
	*designer.Editor

	root, name string
	journal    *document.TextJournal
	recorded   string // the text the journal has
	warned     string // a change on the disk that Save has reported
}

// ErrChanged means that somebody else has changed the file since it was
// opened or saved. Saving again replaces that change.
var ErrChanged = errors.New("the file has changed on the disk    /    save again to replace it")

// Is reports whether a file is a screen of package ui/screen. Those of
// package screens are JSON. One that does not exist or is empty is, as a new
// one will be.
func Is(root, name string) (bool, error) {
	data, err := os.ReadFile(filepath.Join(root, name))
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	return !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")), err
}

// Open opens a screen file relative to root; one that does not exist is
// created when it is saved. o may leave out Files, which is the folder of the
// file: forms and pictures are there. With recovery.Replay it brings back the edits
// that a crash left unsaved; without it, such edits are an error wrapping
// [document.ErrRecovery].
func Open(app *core.App, root, name string, o screen.Options, recovery document.Recovery) (*Session, error) {
	if filepath.Ext(name) != screen.Ext || !filepath.IsLocal(name) {
		return nil, errors.New("expected a project-relative .screen path")
	}
	name = filepath.Clean(name)
	data, err := os.ReadFile(filepath.Join(root, name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	disk := string(data)
	j, err := document.OpenTextJournal(app, root, name, disk, recovery)
	if err != nil {
		return nil, err
	}
	text, err := j.Text()
	if err != nil {
		return nil, errors.Join(err, j.Document().Close())
	}
	if o.Files == nil {
		o.Files = os.DirFS(filepath.Dir(filepath.Join(root, name)))
	}
	ed := designer.NewEditor(filepath.Base(name), text, o)
	ed.Saved(disk)
	return &Session{Editor: ed, root: root, name: name, journal: j, recorded: text}, nil
}

// Path returns the project-relative path.
func (s *Session) Path() string { return s.name }

// Record writes the changes since the last call to the journal, as one step.
// Call it when a change is complete, not for every move of a drag.
func (s *Session) Record() error {
	if s.Text() == s.recorded {
		return nil
	}
	if err := s.journal.Edit("Edit "+filepath.Base(s.name), s.Text()); err != nil {
		return err
	}
	s.recorded = s.Text()
	return nil
}

// Save writes the file. See [ErrChanged].
func (s *Session) Save() error {
	path := filepath.Join(s.root, s.name)
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if disk := string(data); disk != s.SavedText() && disk != s.Text() && disk != s.warned {
		s.warned = disk
		return ErrChanged
	}
	if err := s.Record(); err != nil {
		return err
	}
	text := s.Text()
	if err := s.journal.Save(text, func() error { return publish(path, text) }); err != nil {
		return err
	}
	s.warned = ""
	s.Saved(text)
	return nil
}

// publish writes beside the file and renames it into place.
func publish(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp.*")
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	if err = errors.Join(err, f.Chmod(0o644), f.Sync(), f.Close()); err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return nil
}

// Close closes the journal. Unsaved edits stay in it for recovery.
func (s *Session) Close() error { return s.journal.Document().Close() }
