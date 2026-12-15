package studio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"strings"
	"uuid"

	"github.com/trogonengine/core/contracts/platform"
	"github.com/trogonengine/editor/layout"
	"github.com/trogonengine/worlds"
)

// Layout keys: Ctrl+R lays the scene's layout out again with the next
// seed that solves (or adds one), Ctrl+L locks or unlocks the room of the
// selected entity. See package layout.
const (
	keyRegenerate = platform.KeyR
	keyLockRoom   = platform.KeyL
	seedTries     = 32 // seeds Ctrl+R tries before it reports the first diagnostic
)

// layoutState is the scene's layout as last read from its host, and the
// panel's state: the parameters it edits, why the last regeneration
// published nothing and the last route of each projection.
type layoutState struct {
	host    uuid.UUID
	l       *layout.Layout
	raw     []byte
	pieces  map[uuid.UUID]*layout.Piece
	cfg     layout.Config // the panel's parameters for the next regeneration
	problem string
	results [2]*layout.Result
}

// loadLayout reads the scene's layout again when its payload changed.
func (s *session) loadLayout() {
	if s.scene == nil {
		return
	}
	doc := s.scene.Document
	ids := doc.OpaqueEntities(layout.Component)
	if len(ids) == 0 {
		s.layout = nil
		return
	}
	raw, err := doc.Opaque(ids[0], layout.Component)
	if s.layout != nil && s.layout.host == ids[0] && bytes.Equal(raw, s.layout.raw) {
		return
	}
	// A changed payload starts the panel afresh, its parameters included.
	st := &layoutState{host: ids[0], raw: raw}
	if err == nil {
		st.l, err = layout.Parse(raw)
	}
	if err != nil {
		st.problem = err.Error()
		s.layout = st
		return
	}
	st.cfg = st.l.Config
	st.pieces = map[uuid.UUID]*layout.Piece{}
	for _, p := range st.l.Pieces(st.host) {
		st.pieces[p.ID] = &p
	}
	s.layout = st
}

// front is the projection the view in front shows.
func (s *session) front() layout.Projection {
	if s.flat {
		return layout.Flat
	}
	return layout.Space
}

func (st *layoutState) piece(id uuid.UUID) *layout.Piece {
	if st == nil {
		return nil
	}
	return st.pieces[id]
}

// tint colours a piece: locked rooms in violet.
func (st *layoutState) tint(p *layout.Piece) uint32 {
	if p == nil {
		return 0
	}
	locked := st.l.IsLocked(p.Room)
	switch p.Role {
	case layout.Wall:
		if locked {
			return 0x8a7fc4
		}
		return 0x5b6b7c
	case layout.Gate:
		return 0xd9534f
	case layout.Floor:
		return 0x26313c
	case layout.Room:
		if locked {
			return 0x3a2f63
		}
		return 0x1d3442
	case layout.Key:
		return 0xf2c94c
	case layout.Objective:
		return 0x8fd19e
	}
	return orange
}

// regenerate lays the layout out for seed and cfg, or for the next of
// tries seeds that the solver accepts, as one undo step. When none is
// accepted it reports the first seed's diagnostic and changes nothing.
func (e *studio) regenerate(seed uint64, cfg layout.Config, tries int) error {
	if e.play != nil {
		return errors.New("stop Play before regenerating the layout")
	}
	var first error
	for i := range tries {
		l, err := layout.Regenerate(context.Background(), e.scene.Document, seed+uint64(i), cfg)
		if _, ok := errors.AsType[*worlds.Diagnostic](err); ok {
			if first == nil {
				first = err
			}
			continue
		}
		if err != nil {
			first = err
			break
		}
		e.loadLayout()
		e.layout.problem = ""
		e.status = fmt.Sprintf("Layout seed %d    /    %d locked rooms kept    /    Ctrl+Z undoes it", l.Seed, len(l.Locked))
		if i > 0 {
			e.status = fmt.Sprintf("Layout seed %d    /    %d seeds had no solution, first: %v", l.Seed, i, first)
		}
		return nil
	}
	if e.layout != nil {
		e.layout.problem = first.Error()
		if _, ok := errors.AsType[*worlds.Diagnostic](first); ok {
			// Keep the parameters: Ctrl+R tries them with the next seeds.
			e.layout.cfg = cfg
		}
	}
	return fmt.Errorf("layout not regenerated    /    %w", first)
}

// regenerateNext is Ctrl+R: a first layout, or the next seed.
func (e *studio) regenerateNext() error {
	if e.layout == nil || e.layout.l == nil {
		if err := e.regenerate(1, layout.DefaultConfig(), seedTries); err != nil {
			return err
		}
		if e.flat {
			e.refresh(e.current().id)
			e.frameMap(e.layerSize())
		}
		return nil
	}
	return e.regenerate(e.layout.l.Seed+1, e.layout.cfg, seedTries)
}

// roomOf is the room of a node: a piece's own, or the one under it.
func (e *studio) roomOf(n node) (layout.Cell, error) {
	st := e.layout
	if st == nil || st.l == nil {
		return layout.Cell{}, layout.ErrNone
	}
	if n.piece != nil {
		return n.piece.Room, nil
	}
	size := float64(st.l.Config.RoomSize)
	z := n.pose.Position[2]
	if e.flat {
		z = n.pose.Position[1]
	}
	c := layout.Cell{X: int32(math.Floor(float64(n.pose.Position[0]) / size)), Z: int32(math.Floor(float64(z) / size))}
	if c.X < 0 || c.Z < 0 || c.X >= st.l.Config.Width || c.Z >= st.l.Config.Depth {
		return c, errors.New("select an entity in a room of the layout")
	}
	return c, nil
}

// lockRoom is Ctrl+L: it locks or unlocks the selected entity's room.
func (e *studio) lockRoom() error {
	if len(e.nodes) == 0 {
		return errors.New("select an entity in a room of the layout")
	}
	c, err := e.roomOf(e.current())
	if err != nil {
		return err
	}
	locked := !e.layout.l.IsLocked(c)
	if err := layout.SetLocked(e.scene.Document, c, locked); err != nil {
		return err
	}
	e.status = fmt.Sprintf("Unlocked room %d,%d    /    Regeneration replaces it", c.X, c.Z)
	if locked {
		e.status = fmt.Sprintf("Locked room %d,%d    /    Regeneration keeps its entities as they are", c.X, c.Z)
	}
	return nil
}

// startWalk prepares the layout route of the projection in front for Play.
func (e *studio) startWalk() error {
	e.walk = nil
	st := e.layout
	if st == nil || st.l == nil {
		return nil
	}
	run, err := layout.NewRun(st.l, st.host, e.front())
	if err != nil {
		return err
	}
	e.walk = run
	return nil
}

// walkStatus shows the layout route's result, and keeps it for the panel.
func (e *studio) walkStatus() string {
	r := e.walk.Result()
	if e.layout != nil {
		e.layout.results[r.Projection] = &r
	}
	return "Route " + r.String()
}

// paintLayout draws the layout panel in place of the graph panel.
func (e *studio) paintLayout(p painter, size image.Point) {
	st := e.layout
	w, h := size.X, size.Y
	x0 := e.viewRect(size).Max.X
	p.fill(image.Rect(x0, 57, w-233, h-56), rail)
	p.fill(image.Rect(x0, 57, x0+1, h-56), line)
	x, x1 := x0+12, w-245
	if st.l == nil {
		p.heading(x, 77, "LAYOUT")
		p.text(image.Rect(x, 104, x1, 128), st.problem, 11, orange, rail, false)
		return
	}
	l := st.l
	p.heading(x, 77, fmt.Sprintf("LAYOUT    /    %s view", e.front()))
	y := 108
	type param struct {
		name  string
		value int64
		set   func(c *layout.Config, seed *uint64, v int64)
	}
	params := []param{
		{"Seed", int64(l.Seed), func(_ *layout.Config, seed *uint64, v int64) { *seed = uint64(max(v, 0)) }},
		{"Width", int64(st.cfg.Width), func(c *layout.Config, _ *uint64, v int64) { c.Width = int32(v) }},
		{"Depth", int64(st.cfg.Depth), func(c *layout.Config, _ *uint64, v int64) { c.Depth = int32(v) }},
		{"Room size", int64(st.cfg.RoomSize), func(c *layout.Config, _ *uint64, v int64) { c.RoomSize = int32(v) }},
		{"Locks", int64(st.cfg.Locks), func(c *layout.Config, _ *uint64, v int64) { c.Locks = int(v) }},
		{"Loops", int64(st.cfg.Loops), func(c *layout.Config, _ *uint64, v int64) { c.Loops = int(v) }},
	}
	for _, pr := range params {
		p.text(image.Rect(x, y, x+96, y+26), pr.name, 12, muted, rail, false)
		p.text(image.Rect(x+90, y, x1-62, y+26), fmt.Sprint(pr.value), 12, white, rail, true)
		if e.play == nil {
			for i, dir := range []int64{-1, 1} {
				b := image.Rect(x1-56+30*i, y, x1-30+30*i, y+26)
				p.fill(b, line)
				p.text(b.Inset(1), []string{"-", "+"}[i], 13, white, field, true)
				e.buttons = append(e.buttons, button{bounds: b, field: "layout/" + pr.name, step: int(dir), do: func() {
					cfg, seed := st.cfg, l.Seed
					pr.set(&cfg, &seed, pr.value+dir)
					if err := e.regenerate(seed, cfg, 1); err != nil {
						e.status = err.Error()
					}
					e.refresh(e.current().id)
					e.remember()
				}})
			}
		}
		y += 30
	}
	locked := make([]string, len(l.Locked))
	for i, c := range l.Locked {
		locked[i] = fmt.Sprintf("%d,%d", c.X, c.Z)
	}
	list := "none    Ctrl+L locks the selected room"
	if len(locked) > 0 {
		list = strings.Join(locked, "   ")
	}
	p.text(image.Rect(x, y+4, x1, y+26), "Locked    "+list, 11, 0xb3a8f0, rail, false)
	y += 34
	if st.problem != "" {
		p.text(image.Rect(x, y, x1, y+22), "NOT REGENERATED", 12, orange, rail, true)
		lines := wrap(st.problem, 34)
		for i, part := range lines[:min(4, len(lines))] {
			p.text(image.Rect(x, y+24+18*i, x1, y+42+18*i), part, 10, muted, rail, false)
		}
		y += 24 + 18*4
	}
	p.heading(x, y, "ROUTE")
	for i, r := range st.results {
		line := fmt.Sprintf("%s    not played", layout.Projection(i))
		if r != nil {
			end := "stopped"
			if r.Reached {
				end = "objective"
			}
			line = fmt.Sprintf("%s    %d checkpoints    %s", r.Projection, len(r.Checkpoints), end)
		}
		p.text(image.Rect(x, y+26+20*i, x1, y+46+20*i), line, 11, white, rail, false)
	}
	if a, b := st.results[0], st.results[1]; a != nil && b != nil {
		verdict, fg := "Same checkpoints in 2D and 3D", uint32(cyan)
		if same, diff := layout.Same(*a, *b); !same {
			verdict, fg = diff, orange
		}
		p.text(image.Rect(x, y+68, x1, y+88), verdict, 11, fg, rail, true)
	}
	if e.play == nil {
		p.button(x, h-140, x1-x, "Regenerate     Ctrl+R", keyRegenerate, true, white, field)
		p.button(x, h-100, x1-x, "Lock room        Ctrl+L", keyLockRoom, true, 0xb3a8f0, field)
	}
}
