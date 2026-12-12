package main

import (
	"errors"
	"fmt"
	"uuid"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/trogonengine/core"
	"github.com/trogonengine/core/contracts/world"
	"github.com/trogonengine/editor/project"
)

// Only values cross from a document or play world to the window. A store
// component pointer may become invalid on the very next structural edit.
type node struct {
	id    uuid.UUID
	name  string
	local mgl32.Vec3
	pose  world.GlobalTransform
}

type session struct {
	scene    *project.Scene
	play     *core.World
	nodes    []node
	selected int
}

func (s *session) store() world.Store {
	w := s.play
	if w == nil {
		w = s.scene.Document.World()
	}
	st, _ := world.StoreOf(w)
	return st
}

func (s *session) refresh(focus uuid.UUID) {
	st := s.store()
	st.Propagate()
	s.nodes = s.nodes[:0]
	for i := range st.Len() {
		e := st.At(i)
		tr, ok := st.Get(e, world.TransformComponentID).(*world.Transform)
		if !ok {
			continue
		}
		id := st.ID(e)
		name := id.String()[:8]
		if n, ok := st.Get(e, world.NameComponentID).(*world.Name); ok && n.Text.String() != "" {
			name = n.Text.String()
		}
		if id == focus {
			s.selected = len(s.nodes)
		}
		global, _ := world.WorldTransform(st, e)
		s.nodes = append(s.nodes, node{id, name, tr.Position, global})
	}
	s.selected = max(0, min(s.selected, len(s.nodes)-1))
}

func (s *session) current() node {
	if len(s.nodes) == 0 {
		return node{}
	}
	return s.nodes[s.selected]
}

func (s *session) toggle() error {
	if s.play == nil {
		w, err := s.scene.Play()
		if err != nil {
			return err
		}
		s.play = w
	} else {
		w := s.play
		s.play = nil
		if err := w.App().DestroyWorld(w); err != nil {
			return err
		}
	}
	return nil
}

func (s *session) move(axis int, delta float32) error {
	if len(s.nodes) == 0 {
		return errors.New("select a marker first")
	}
	n := s.current()
	n.local[axis] += delta
	if s.play != nil {
		// Play uses a disposable world, including any unsaved authoring edits.
		st := s.store()
		obj, ok := st.Lookup(n.id)
		if !ok {
			return errors.New("missing play entity")
		}
		st.Get(obj, world.TransformComponentID).(*world.Transform).Position = n.local
		st.Touch()
		return nil
	}
	return s.scene.Document.Edit("Move marker", core.SetField(n.id, world.TransformComponentID, 1, core.Vec3Value(n.local)))
}

func (s *session) add() (uuid.UUID, error) {
	occupied := make(map[mgl32.Vec3]bool, len(s.nodes))
	for _, n := range s.nodes {
		occupied[n.pose.Position] = true
	}
	var p mgl32.Vec3
	for i := 1; occupied[p]; i++ {
		p[0] = float32(i) * 1.5
	}
	name := fmt.Sprintf("Marker %d", len(s.nodes)+1)
	return s.scene.Document.Spawn("Add marker", []world.SceneComponent{
		{Name: "world.name", Fields: []world.SceneField{{ID: 1, Value: core.TextValue(core.MustText(name))}}},
		{Name: "world.transform", Fields: []world.SceneField{{ID: 1, Value: core.Vec3Value(p)}}},
	})
}
