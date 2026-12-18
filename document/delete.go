package document

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"uuid"

	"github.com/trogonengine/core"
	"github.com/trogonengine/core/contracts/world"
)

// DeleteLeaf removes one unlocked authored entity in a single undo step.
// Include unloaded scenes and unsaved edits in reference checks. A keyboard
// delete never cascades to descendants or clears another entity's fields.
func (d *Document) DeleteLeaf(id uuid.UUID) error {
	st, _ := world.StoreOf(d.w)
	obj, ok := st.Lookup(id)
	if !ok || d.IsInstance(id) || d.root == "" {
		return fmt.Errorf("select an authored project entity")
	}
	if info, ok := st.Get(obj, world.EditorInfoComponentID).(*world.EditorInfo); ok && info.Locked {
		return fmt.Errorf("entity is locked")
	}
	f, err := d.readPrefabs()
	if err != nil {
		return err
	}
	open := map[string]*Document{}
	for _, peer := range d.projectDocuments() {
		if err := peer.checkSources(f); err != nil {
			return err
		}
		path, err := filepath.Abs(peer.path)
		if err != nil {
			return err
		}
		open[path] = peer
	}
	index := world.NewRefIndex()
	root, err := os.OpenRoot(d.root)
	if err != nil {
		return err
	}
	defer root.Close()
	var owner uuid.UUID
	for i, name := range f.scenes {
		data, err := root.ReadFile(name)
		if err != nil {
			return err
		}
		// The index is local to this check. Distinct keys also cover files
		// without sidecars. References use the entities' stable UUIDs.
		var key uuid.UUID
		binary.BigEndian.PutUint64(key[8:], uint64(i+1))
		if peer := open[filepath.Join(d.root, name)]; peer != nil {
			if sha256.Sum256(data) != peer.base {
				return fmt.Errorf("%s: %w", name, ErrExternal)
			}
			store, _ := world.StoreOf(peer.w)
			index.SetScene(key, world.Capture(store, core.ScenePersist), f.types)
			if peer == d {
				owner = key
			}
		} else if err := index.IndexFile(key, data, f.types, world.SceneMigrations(), f.source); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	plan, err := index.PlanDelete([]uuid.UUID{id}, world.RefsFail)
	if err != nil {
		return err
	}
	if owner == (uuid.UUID{}) || len(plan.Entities) != 1 || plan.Entities[0] != (world.EntityRef{Scene: owner, ID: id}) {
		return fmt.Errorf("select a leaf in this scene")
	}
	const label = "Delete entity"
	return d.restructure(nil, []uuid.UUID{id}, &core.Batch{Label: label, Author: core.Author{Kind: core.AuthorEditor}}, record{Label: label})
}
