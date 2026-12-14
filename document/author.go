package document

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"uuid"

	"github.com/trogonengine/core"
	"github.com/trogonengine/core/contracts/world"
)

// Undo with several authors (blueprint §10). History stays one journal;
// agent batches carry their receipt (agent, session, batch revision). The
// editor's Ctrl+Z walks the editor's own edits only, and an agent batch is
// undone, or a session rolled back, by a new step that reverts exactly the
// fields those edits wrote. Such a step applies only where every field
// still holds the value the reverted edit left; otherwise it is refused as
// a conflict naming the entities, and nothing changes.

// editorAuthor is the By value of a revert the editor asked for.
const editorAuthor = "editor"

// UndoConflictError lists the entities whose fields changed after the
// edits a revert would take back. Its code is [core.CodeConflict].
type UndoConflictError struct{ Entities []uuid.UUID }

func (e *UndoConflictError) Error() string {
	return fmt.Sprintf("%d entities changed since, first %s", len(e.Entities), e.Entities[0])
}

// applied is one forward record of the current history.
type applied struct {
	record
	pos int64 // one-based journal position, the record's identity
}

// agent reports an agent's batch that the human did not approve in the
// editor (Batch.Approved).
func (a applied) agent() bool {
	return a.Request != nil && a.Request.Agent != "" && !a.Request.Approved
}

// walk visits the records of the current history newest first, skipping
// those a later record reverted (and still reverts), until visit returns
// false.
func (d *Document) walk(visit func(applied) bool) error {
	reverted := make(map[int64]bool)
	for i := d.history.cursor - 1; i >= 0; i-- {
		s, err := d.at(i)
		if err != nil {
			return err
		}
		r, err := d.journal.read(s)
		if err != nil {
			return err
		}
		a := applied{r, s.offset + 1}
		if reverted[a.pos] {
			continue
		}
		for _, p := range r.Reverts {
			reverted[p] = true
		}
		if !visit(a) {
			return nil
		}
	}
	return nil
}

func (d *Document) top() (applied, bool, error) {
	if d.history.cursor == 0 {
		return applied{}, false, nil
	}
	s, err := d.at(d.history.cursor - 1)
	if err != nil {
		return applied{}, false, err
	}
	r, err := d.journal.read(s)
	return applied{r, s.offset + 1}, err == nil, err
}

// UndoOwn is the editor's Ctrl+Z. It steps back the editor's own edits
// only: when the newest edit is the editor's, it is [Document.Undo];
// when an agent batch is newer, it takes back the editor's latest edit
// still in effect as a new step and leaves the agent's work alone.
// [Document.Undo] stays plain navigation of the whole history.
// [UndoOwnChecked] does the same over every open document.
func (d *Document) UndoOwn() error {
	top, ok, err := d.top()
	if err != nil {
		return err
	}
	if !ok || top.own() {
		return d.navigate(-1) // the editor's own edit is newest: plain undo
	}
	return d.revertOwn(false)
}

// RedoOwn is the editor's Ctrl+Y, the counterpart of [Document.UndoOwn].
func (d *Document) RedoOwn() error {
	if d.history.cursor < d.history.count {
		return d.navigate(1)
	}
	return d.revertOwn(true)
}

// own reports whether a record is an original edit of the editor's.
func (a applied) own() bool { return !a.agent() && len(a.Reverts) == 0 }

// ownTarget finds what the editor's out-of-order undo (or redo) takes
// back: its latest edit still in effect, or for redo its latest undo of
// that kind still in effect. nil if there is none.
func (d *Document) ownTarget(redo bool) (*applied, error) {
	var target *applied
	err := d.walk(func(a applied) bool {
		if !redo {
			if !a.own() {
				return true
			}
			target = &a
			return false
		}
		switch {
		case a.agent() || a.By != "" && a.By != editorAuthor || a.Redo:
			return true // other authors' work, and redos already done
		case len(a.Reverts) > 0:
			target = &a // the editor's latest undo still in effect
		}
		return false // an original edit of the editor's ends redo
	})
	return target, err
}

func (d *Document) revertOwn(redo bool) error {
	target, err := d.ownTarget(redo)
	if err != nil {
		return err
	}
	if target == nil {
		return ErrHistory
	}
	label := "Undo "
	if redo {
		label = "Redo "
	}
	return d.revert([]applied{*target}, editorAuthor, redo, label+target.Label)
}

// UndoOwnChecked is the editor's Ctrl+Z (Ctrl+Y with redo) over the open
// documents, in the commit order [NavigateChecked] keeps. It never undoes
// an agent's batch. While the newest step of all documents is the
// editor's own, it is [NavigateChecked], with check, pairs and branches.
// Once an agent batch is newer, it takes back the editor's latest edit
// still in effect, in whichever document it is, as a new step; redo
// takes back the latest such undo.
func UndoOwnChecked(docs []*Document, redo bool, check func(*Document, string, []byte) error) error {
	if redo {
		if err := NavigateChecked(docs, true, check); !errors.Is(err, ErrHistory) {
			return err
		}
	} else {
		var newest *applied
		for _, d := range docs {
			top, ok, err := d.top()
			if err != nil {
				return err
			}
			if ok && (newest == nil || top.Order > newest.Order) {
				newest = &top
			}
		}
		if newest == nil || newest.own() {
			return NavigateChecked(docs, false, check)
		}
	}
	var chosen *Document
	var at *applied
	for _, d := range docs {
		t, err := d.ownTarget(redo)
		if err != nil {
			return err
		}
		if t != nil && (at == nil || t.Order > at.Order) {
			chosen, at = d, t
		}
	}
	if chosen == nil {
		return ErrHistory
	}
	return chosen.revertOwn(redo)
}

// UndoBatch takes back one agent batch, named by the revision its
// [BatchResult] reported (history.undo). by attributes the new step: an
// agent ID, or "" for the editor.
func (d *Document) UndoBatch(revision uint64, by string) error {
	var target *applied
	err := d.walk(func(a applied) bool {
		if a.agent() && a.Request.Revision == revision {
			target = &a
			return false
		}
		return true
	})
	if err != nil {
		return err
	}
	if target == nil {
		return core.Codef(core.CodeNotFound, "no batch %d in effect", revision)
	}
	return d.revert([]applied{*target}, cmpOr(by, editorAuthor), false, "Undo "+target.Label)
}

// RevertSession takes back, as one step, every batch of agent's session
// (any session when session is 0) at or after revision since that is still
// in effect (history.revert_session). by attributes the step as in
// [Document.UndoBatch]. It reports how many batches it reverted.
func (d *Document) RevertSession(agent string, session uint32, since uint64, by string) (int, error) {
	var targets []applied
	err := d.walk(func(a applied) bool {
		if a.agent() && a.Request.Agent == agent && (session == 0 || a.Request.Session == session) && a.Request.Revision >= since {
			targets = append(targets, a)
		}
		return true
	})
	if err != nil || len(targets) == 0 {
		return 0, err
	}
	label := fmt.Sprintf("Revert %s session %d", agent, session)
	return len(targets), d.revert(targets, cmpOr(by, editorAuthor), false, label)
}

// revert applies one step that takes back targets, newest first. Only
// field edits, and one added set of entities on its own, can be taken
// back out of order.
func (d *Document) revert(targets []applied, by string, redo bool, label string) error {
	if t := targets[0]; len(targets) == 1 && len(t.Entities) > 0 && t.Peer == "" && t.Opaque == nil && len(t.Lights) == 0 {
		return d.revertEntities(t, by, redo, label)
	}
	st, _ := world.StoreOf(d.w)
	cur := st.(core.CommandTarget)
	want := make(map[core.FieldRef]core.Value)
	var order []core.FieldRef
	var stale []uuid.UUID
	for _, t := range targets {
		if t.Opaque != nil || len(t.Lights) > 0 || len(t.Entities) > 0 || len(t.Parents) > 0 || t.Peer != "" || len(t.Changes) == 0 {
			return core.Codef(core.CodeConflict, "%q is not a field edit and can only be undone in order", t.Label)
		}
		after, err := d.commands(t.record, false)
		if err != nil {
			return err
		}
		before, err := d.commands(t.record, true) // reversed: before[i] undoes after[n-1-i]
		if err != nil {
			return err
		}
		for i := len(after) - 1; i >= 0; i-- {
			ref := after[i].Field
			v, ok := want[ref]
			if !ok {
				if v, err = cur.ReadField(ref); err != nil {
					stale = append(stale, ref.Entity)
					continue
				}
				order = append(order, ref)
			}
			if !sameValue(v, after[i].Value) {
				stale = append(stale, ref.Entity)
			}
			want[ref] = before[len(after)-1-i].Value
		}
	}
	if len(stale) > 0 {
		slices.SortFunc(stale, uuid.UUID.Compare)
		return &core.CodedError{Code: core.CodeConflict, Msg: "undo refused", Err: &UndoConflictError{slices.Compact(stale)}}
	}
	cmds := make([]core.Command, 0, len(order))
	for _, ref := range order {
		cmds = append(cmds, core.Command{Field: ref, Value: want[ref]})
	}
	author := core.Author{Kind: core.AuthorEditor}
	if by != editorAuthor {
		author.Kind = core.AuthorAgent
	}
	if err := d.applyCommands(&core.Batch{Author: author, Label: label, Commands: cmds}); err != nil {
		return err
	}
	r := record{Label: label, By: by, Redo: redo}
	for _, t := range targets {
		r.Reverts = append(r.Reverts, t.pos)
	}
	d.current = uint64(d.journal.end) + 1
	return d.appendFields(r)
}

func cmpOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// revertEntities takes back one entity record out of order: entities an
// agent's batch (or a paste) added are removed, and the undo of such a
// removal puts them back. It refuses while an added entity changed since,
// or another entity refers to it, so no later edit is lost with it.
func (d *Document) revertEntities(t applied, by string, redo bool, label string) error {
	st, _ := world.StoreOf(d.w)
	types := st.Types()
	sc, err := world.ParseScene(t.Entities, types, world.SceneMigrations())
	if err != nil {
		return err
	}
	remove := !t.Remove
	ids := make(map[uuid.UUID]bool, len(sc.Entities))
	for _, e := range sc.Entities {
		ids[e.ID] = true
	}
	var stale []uuid.UUID
	if remove {
		encode := func(e world.SceneEntity) []byte {
			b, err := world.MarshalScene(&world.Scene{Entities: []world.SceneEntity{e}}, types)
			if err != nil {
				return nil
			}
			return b
		}
		was := make(map[uuid.UUID][]byte, len(sc.Entities))
		for _, e := range sc.Entities {
			was[e.ID] = encode(e)
		}
		schemas := d.w.App().Schemas()
		seen := 0
		for _, e := range world.Capture(st, core.ScenePersist).Entities {
			if ids[e.ID] {
				seen++
				if b := encode(e); b == nil || !bytes.Equal(b, was[e.ID]) {
					stale = append(stale, e.ID)
				}
				continue
			}
			for _, c := range e.Components {
				ct, ok := types.ByName(c.Name)
				if !ok {
					continue
				}
				for _, f := range c.Fields {
					if fs, ok := schemas.Field(ct.ID(), f.ID); ok && fs.Reference == "entity" {
						for ref := range entityRefs(f.Value) {
							if ids[ref] {
								stale = append(stale, e.ID)
							}
						}
					}
				}
			}
		}
		if seen != len(ids) {
			for id := range ids {
				if _, ok := st.Lookup(id); !ok {
					stale = append(stale, id)
				}
			}
		}
	} else {
		for id := range ids {
			if _, ok := st.Lookup(id); ok {
				stale = append(stale, id)
			}
		}
	}
	if len(stale) > 0 {
		slices.SortFunc(stale, uuid.UUID.Compare)
		return &core.CodedError{Code: core.CodeConflict, Msg: "undo refused", Err: &UndoConflictError{slices.Compact(stale)}}
	}
	r := record{Label: label, By: by, Redo: redo, Reverts: []int64{t.pos}, Entities: t.Entities, Remove: remove, Links: t.Links}
	if err := d.applyEntities(r); err != nil {
		return err
	}
	d.current = uint64(d.journal.end) + 1
	return d.appendRecord(r)
}
