package studio

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"uuid"

	"github.com/trogonengine/core"
	"github.com/trogonengine/core/contracts/platform"
	"github.com/trogonengine/editor/document"
	"github.com/trogonengine/editor/merge"
	"github.com/trogonengine/editor/project"
)

// rooms holds every open scene. The session's scene is the one in front.
type rooms struct {
	open   []*project.Scene
	picked map[string]uuid.UUID // selection of each scene, by path
	// A save waiting for explicit choices, and the choices made so far.
	conflict     *document.Conflict
	graphs       map[string]*graphPanel // by scene path, loaded on first view
	decisions    map[*document.Document]document.Resolution
	checkpointed bool
}

// The first scene of -scene names the session.
func (e *studio) key() string { return strings.Split(e.path, ",")[0] }

func (e *studio) docs() []*document.Document {
	docs := make([]*document.Document, len(e.open))
	for i, s := range e.open {
		docs[i] = s.Document
	}
	return docs
}

// openRooms opens the scenes of -scene. With -recover, it reopens those of
// the last session instead, with its scene in front and its selections,
// and asks for a choice where a scene changed on disk under unsaved edits.
func (e *studio) openRooms(a *core.App) error {
	root, err := filepath.Abs(e.root)
	if err != nil {
		return err
	}
	e.root = root
	names := strings.Split(e.path, ",")
	state := project.Session{SchemaVersion: 1, Open: names, Active: names[0]}
	restored := false
	if e.recover {
		s, err := project.ReadSession(e.root, e.key())
		if err == nil {
			state, restored = s, true
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	e.open, err = project.OpenSession(a, e.root, state, document.Recovery{Replay: e.recover})
	if err != nil {
		return err
	}
	e.picked = map[string]uuid.UUID{}
	for name, r := range state.Rooms {
		e.picked[name] = r.Selected
	}
	e.activate(state.Active)
	e.status = "Transform preview    /    Cubes mark entity positions"
	if restored {
		e.status = "Restored session    /    " + state.Active
	}
	for _, s := range e.open {
		c, err := s.Document.RecoveryConflict()
		if err != nil {
			e.status = s.Path + ": " + err.Error()
		}
		if c != nil {
			e.ask(c)
			break
		}
	}
	return nil
}

// activate brings the scene called name to the front with its selection.
func (e *studio) activate(name string) {
	for _, s := range e.open {
		if s.Path == name {
			if e.scene != nil && len(e.nodes) > 0 {
				e.picked[e.scene.Path] = e.current().id
			}
			e.scene, e.selected = s, 0
			e.graph = e.graphFor(s.Document, s.Path)
			e.refresh(e.picked[name])
			return
		}
	}
}

// nextRoom cycles the scene in front and returns its selected entity.
func (e *studio) nextRoom() uuid.UUID {
	for i, s := range e.open {
		if s == e.scene {
			e.activate(e.open[(i+1)%len(e.open)].Path)
			break
		}
	}
	e.status = "Scene    /    " + e.scene.Path
	return e.current().id
}

// navigate undoes or redoes the latest step of any open scene, in commit
// order, and brings that scene to the front.
func (e *studio) navigate(redo bool) (uuid.UUID, error) {
	revs := make([]uint64, len(e.open))
	for i, s := range e.open {
		revs[i] = s.Document.Revision()
	}
	if err := document.Navigate(e.docs(), redo); err != nil {
		return e.current().id, err
	}
	for i, s := range e.open {
		if s != e.scene && s.Document.Revision() != revs[i] {
			e.activate(s.Path)
			break
		}
	}
	return e.current().id, nil
}

// save writes every dirty scene at once, or asks for the choices a
// conflict with the disk needs. Nothing is written until all are made.
func (e *studio) save() {
	err := document.SaveResolved(e.docs(), e.decisions)
	if c, ok := errors.AsType[*document.Conflict](err); ok {
		e.ask(c)
		return
	}
	if err != nil {
		e.fail(err)
		return
	}
	e.conflict, e.decisions = nil, nil
	e.status = "Saved    /    " + e.path
}

func (e *studio) ask(c *document.Conflict) {
	e.conflict = c
	for _, s := range e.open {
		if s.Document == c.Document {
			e.activate(s.Path)
		}
	}
	e.prompt()
}

func undecided(c *document.Conflict) int {
	for i, f := range c.Fields {
		if c.Resolution.Choices[f.Path] == "" {
			return i
		}
	}
	return -1
}

func (e *studio) prompt() {
	c := e.conflict
	i := undecided(c)
	f := c.Fields[i]
	value := func(v []byte) string {
		var b bytes.Buffer
		if json.Compact(&b, v) != nil || b.Len() == 0 {
			return "none"
		}
		return b.String()
	}
	e.status = fmt.Sprintf("Disk changed %s %s (%d of %d)    /    1  Keep mine %s    2  Keep disk %s    Ctrl+1/2  All    Esc  Later",
		e.scene.Path, f.Path, i+1, len(c.Fields), value(f.Ours), value(f.Theirs))
}

// choose takes one side for the open conflict: 1 keeps the editor's value,
// 2 the disk's, with Ctrl for every field. Esc leaves both versions as
// they are. The save resumes once every field has a choice.
func (e *studio) choose(key platform.Key, ctrl bool) {
	c := e.conflict
	var side merge.Side
	switch key {
	case platform.Key1:
		side = merge.Ours
	case platform.Key2:
		side = merge.Theirs
	case platform.KeyEscape:
		e.conflict, e.decisions = nil, nil
		e.status = "Not saved    /    Both versions kept, Ctrl+S to choose"
		return
	default:
		e.prompt()
		return
	}
	if ctrl {
		c.Choose(side)
	} else {
		c.Resolution.Choices[c.Fields[undecided(c)].Path] = side
	}
	if undecided(c) >= 0 {
		e.prompt()
		return
	}
	if e.decisions == nil {
		e.decisions = map[*document.Document]document.Resolution{}
	}
	e.decisions[c.Document] = c.Resolution
	e.save()
}

// checkpoint records the open scenes, the one in front and the selections
// for -recover. Journals are written per edit before this runs. An
// untouched launch leaves an older session in place. Play records
// nothing: its selection and changes belong to the running copy.
func (e *studio) checkpoint() error {
	if e.play != nil {
		return nil
	}
	dirty := e.checkpointed
	for _, s := range e.open {
		dirty = dirty || s.Document.Dirty()
	}
	if !dirty {
		return nil
	}
	return e.writeSession()
}

func (e *studio) writeSession() error {
	if len(e.nodes) > 0 {
		e.picked[e.scene.Path] = e.current().id
	}
	s := project.Session{SchemaVersion: 1, Active: e.scene.Path, Rooms: map[string]project.Room{}}
	for _, r := range e.open {
		s.Open = append(s.Open, r.Path)
		if id := e.picked[r.Path]; id != (uuid.UUID{}) {
			s.Rooms[r.Path] = project.Room{Selected: id}
		}
	}
	if err := project.WriteSession(e.root, e.key(), s); err != nil {
		return err
	}
	e.checkpointed = true
	return nil
}
