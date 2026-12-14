package screens

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/trogonengine/core"
	"github.com/trogonengine/editor/document"
)

// Editor is an open screen. Every edit is one undo step, written to the
// project journal before Edit returns, through the same journal, recovery
// and save markers as scenes and materials ([document.FileJournal]).
type Editor struct {
	root, name string
	journal    *document.FileJournal
	doc        *Doc
}

// Open opens the project-relative .screen file name, creating an empty
// screen there if it does not exist. With recovery.Replay it replays the
// edits a crash left unsaved; without it, such edits are an error
// wrapping [document.ErrRecovery].
func Open(app *core.App, root, name string, recovery document.Recovery) (*Editor, error) {
	if filepath.Ext(name) != ".screen" || !filepath.IsLocal(name) {
		return nil, errors.New("expected a project-relative .screen path")
	}
	name = filepath.Clean(name)
	path := filepath.Join(root, name)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		if data, err = New().Marshal(); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		err = os.WriteFile(path, data, 0o644)
	}
	if err != nil {
		return nil, err
	}
	if _, err := Parse(data); err != nil {
		return nil, err
	}
	j, err := document.OpenScreenJournal(app, root, name, data, recovery)
	if err != nil {
		return nil, err
	}
	e := &Editor{root: root, name: name, journal: j}
	if err := e.reload(); err != nil {
		return nil, errors.Join(err, j.Document().Close())
	}
	return e, nil
}

func (e *Editor) reload() error {
	data, err := e.journal.Current()
	if err != nil {
		return err
	}
	d, err := Parse(data)
	if err != nil {
		return err
	}
	e.doc = d
	return nil
}

// Path is the screen's project-relative path.
func (e *Editor) Path() string { return e.name }

// Doc is the current screen. Change it only through Edit.
func (e *Editor) Doc() *Doc { return e.doc }

// Edit applies change to a copy of the screen and records the result as
// one undo step called label. A failed change, or one that changes
// nothing, records nothing.
func (e *Editor) Edit(label string, change func(*Doc) error) error {
	d := e.doc.Clone()
	if err := change(d); err != nil {
		return err
	}
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if _, err := Parse(data); err != nil {
		return err
	}
	return errors.Join(e.journal.Edit(label, data), e.reload())
}

// Undo takes back the latest step.
func (e *Editor) Undo() error { return errors.Join(e.journal.Document().Undo(), e.reload()) }

// Redo applies the step Undo took back.
func (e *Editor) Redo() error { return errors.Join(e.journal.Document().Redo(), e.reload()) }

// Dirty reports edits since the last save.
func (e *Editor) Dirty() bool { return e.journal.Document().Dirty() }

// Snapshot is the canonical JSON of the current screen. Equal snapshots
// are equal screens.
func (e *Editor) Snapshot() ([]byte, error) { return e.journal.Current() }

// Records is the number of journal records, saved or not.
func (e *Editor) Records() int {
	n, _, _ := e.journal.Document().JournalStatus()
	return n
}

// Revision changes with every edit, undo and redo.
func (e *Editor) Revision() uint64 { return e.journal.Document().Revision() }

// Save writes the screen beside the source and renames it into place.
func (e *Editor) Save() error {
	data, err := e.doc.Marshal()
	if err != nil {
		return err
	}
	return e.journal.Save(data, func() error { return e.publish(data) })
}

func (e *Editor) publish(data []byte) error {
	path := filepath.Join(e.root, e.name)
	var b [8]byte
	_, _ = rand.Read(b[:])
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".tmp."+hex.EncodeToString(b[:]))
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return errors.Join(err, os.Remove(tmp))
	}
	return nil
}

// Close closes the journal. Unsaved edits stay in it for recovery.
func (e *Editor) Close() error { return e.journal.Document().Close() }
