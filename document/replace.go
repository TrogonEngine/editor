package document

import (
	"errors"
	"fmt"
	"slices"
	"uuid"

	"github.com/trogonengine/core"
	"github.com/trogonengine/core/contracts/world"
)

// Replace takes out the entities remove and adds entities, each given
// with its ID and components, as one journal step: one undo restores the
// removed entities as they were and takes the added ones out again. An
// added entity may reuse the ID of a removed one. IDs in remove that the
// scene does not hold are ignored. Opaque components (with Raw set) are
// kept like those read from the scene file. At least one entity must be
// added.
func (d *Document) Replace(label string, remove []uuid.UUID, entities []world.SceneEntity) error {
	if len(entities) == 0 {
		return errors.New("nothing to add")
	}
	st, _ := world.StoreOf(d.w)
	var present []uuid.UUID
	for _, id := range remove {
		if _, ok := st.Lookup(id); ok && !slices.Contains(present, id) {
			present = append(present, id)
		}
	}
	r := record{Label: label}
	if len(present) > 0 {
		// Keep the removed entities as a save writes them, so that undo
		// restores fields the scene leaves out as left out.
		snap, err := d.Snapshot()
		if err != nil {
			return err
		}
		old, err := world.ParseScene(snap, st.Types(), world.SceneMigrations())
		if err != nil {
			return err
		}
		old.Instances = nil
		old.Entities = slices.DeleteFunc(old.Entities, func(e world.SceneEntity) bool { return !slices.Contains(present, e.ID) })
		if len(old.Entities) != len(present) {
			return fmt.Errorf("cannot replace prefab members")
		}
		if r.Replaced, err = world.MarshalScene(old, st.Types()); err != nil {
			return err
		}
	}
	sc := &world.Scene{}
	for _, e := range entities {
		// MarshalScene sorts both slices. Keep the caller's payload intact.
		cs := slices.Clone(e.Components)
		for j := range cs {
			cs[j].Fields = slices.Clone(cs[j].Fields)
		}
		sc.Entities = append(sc.Entities, world.SceneEntity{ID: e.ID, Components: cs})
	}
	data, err := world.MarshalScene(sc, st.Types())
	if err != nil {
		return err
	}
	r.Entities = data
	// Without removals this is a plain insert.
	_, err = d.insertRecord(r)
	return err
}

// applyReplace swaps the record's two entity sets: forward it removes
// Replaced and adds Entities, and with Remove set the other way round.
func (d *Document) applyReplace(r record) error {
	st, _ := world.StoreOf(d.w)
	parse := func(data []byte) (*world.Scene, error) {
		sc, err := world.ParseScene(data, st.Types(), world.SceneMigrations())
		if err == nil && (len(sc.Entities) == 0 || len(sc.Instances) > 0) {
			err = fmt.Errorf("invalid replace record")
		}
		return sc, err
	}
	added, err := parse(r.Entities)
	if err != nil {
		return err
	}
	replaced, err := parse(r.Replaced)
	if err != nil {
		return err
	}
	if len(r.Changes) > 0 {
		return fmt.Errorf("invalid replace record")
	}
	gone, come := replaced, added
	if r.Remove {
		gone, come = added, replaced
	}
	leaving := make(map[uuid.UUID]bool, len(gone.Entities))
	for _, e := range gone.Entities {
		if _, ok := st.Lookup(e.ID); !ok || d.IsInstance(e.ID) {
			return fmt.Errorf("replace conflict at %s", e.ID)
		}
		leaving[e.ID] = true
	}
	for _, e := range come.Entities {
		if _, ok := st.Lookup(e.ID); ok && !leaving[e.ID] || d.IsInstance(e.ID) {
			return fmt.Errorf("replace conflict at %s", e.ID)
		}
	}
	d.destroy(gone)
	if _, err := world.Instantiate(st, come, core.ScenePersist); err != nil {
		d.destroy(come)
		if _, undo := world.Instantiate(st, gone, core.ScenePersist); undo != nil {
			return errors.Join(err, undo)
		}
		return err
	}
	for id, scene := range come.Links {
		if d.links == nil {
			d.links = map[uuid.UUID]uuid.UUID{}
		}
		d.links[id] = scene
	}
	d.original.Entities = slices.DeleteFunc(d.original.Entities, func(e world.SceneEntity) bool { return leaving[e.ID] })
	d.original.Entities = append(d.original.Entities, come.Entities...)
	d.original.Sort()
	for _, e := range gone.Entities {
		d.rowChanged(e.ID)
	}
	for _, e := range come.Entities {
		d.rowChanged(e.ID)
	}
	d.structural++
	return nil
}

// destroy removes sc's entities from the store, where present.
func (d *Document) destroy(sc *world.Scene) {
	st, _ := world.StoreOf(d.w)
	for _, e := range sc.Entities {
		if obj, ok := st.Lookup(e.ID); ok {
			_ = st.Destroy(obj)
		}
	}
	st.HierarchyChanged()
	st.Propagate()
}
