// Package map2d reads a side-view 2D map from a scene's entities and walks
// a scripted route across it, tick by tick, with the same result every
// time the same map and route run.
//
// The map is the engine's physics components seen on the XY plane (X
// right, Y up, Z ignored): a box [physics.Collider] is a solid tile, or a
// goal when it is a trigger, and the first [physics.CharacterBody] by
// stable ID is the player, its origin at the feet. Nothing here is a new
// scene format: the map saves, reloads, undoes and merges like any scene.
//
// The engine has no 2D physics (see docs/2d.md), so [Run] moves the player
// itself: an axis-aligned box swept along X, then Y, against the solids,
// with gravity and jumps as gameplay code. It runs as a Play step on the
// running copy and never touches the authored scene.
package map2d

import (
	"bytes"
	"errors"
	"slices"
	"uuid"

	"github.com/trogonengine/core"
	"github.com/trogonengine/core/contracts/physics"
	"github.com/trogonengine/core/contracts/world"
)

// Plugin registers the physics components a map is authored with, for an
// App without the physics plugin, such as the editor's.
type Plugin struct{ core.BasePlugin }

// ID implements [core.Plugin].
func (Plugin) ID() string { return "map2d.types" }

// Requires implements [core.Plugin].
func (Plugin) Requires() []core.Capability { return []core.Capability{world.Capability} }

// Build registers [physics.Collider] and [physics.CharacterBody].
func (Plugin) Build(a *core.App) error {
	return world.Register(a,
		world.Define[physics.Collider](physics.DefaultCollider()),
		world.Define[physics.CharacterBody](physics.DefaultCharacterBody()))
}

// Role is what an entity is in the map.
type Role uint8

// Roles.
const (
	Marker      Role = iota // no collider or character: drawn, ignored by the route
	Solid                   // a box collider that blocks the player
	Goal                    // a box trigger the route must reach
	Player                  // a character body
	Unsupported             // a sphere, capsule or mesh collider: no 2D shape yet
)

// Box is a rectangle on the XY plane, in metres.
type Box struct {
	ID                     uuid.UUID
	MinX, MinY, MaxX, MaxY float32
}

func (b Box) overlaps(o Box) bool {
	return b.MinX < o.MaxX-eps && b.MaxX > o.MinX+eps && b.MinY < o.MaxY-eps && b.MaxY > o.MinY+eps
}

// Bounds returns e's rectangle and role. A marker is a half-metre square
// at its position. Rotation is ignored: there are no slopes.
func Bounds(st world.Store, e world.Entity) (Box, Role) {
	g, _ := world.WorldTransform(st, e)
	p, s := g.Position, g.Scale
	b := Box{ID: st.ID(e)}
	half := func(cx, cy, hx, hy float32) {
		b.MinX, b.MaxX = cx-hx, cx+hx
		b.MinY, b.MaxY = cy-hy, cy+hy
	}
	if c, ok := st.Get(e, physics.CharacterBodyComponentID).(*physics.CharacterBody); ok {
		hw, h := c.Radius*abs(s[0]), (c.Height+2*c.Radius)*abs(s[1])
		b.MinX, b.MaxX, b.MinY, b.MaxY = p[0]-hw, p[0]+hw, p[1], p[1]+h
		return b, Player
	}
	if c, ok := st.Get(e, physics.ColliderComponentID).(*physics.Collider); ok {
		cx, cy := p[0]+float32(c.Center[0]*s[0]), p[1]+float32(c.Center[1]*s[1])
		if c.Shape != physics.ShapeBox {
			half(cx, cy, .25, .25)
			return b, Unsupported
		}
		half(cx, cy, c.HalfExtents[0]*abs(s[0]), c.HalfExtents[1]*abs(s[1]))
		if c.Trigger {
			return b, Goal
		}
		return b, Solid
	}
	half(p[0], p[1], .25, .25)
	return b, Marker
}

func abs(v float32) float32 { return max(v, -v) }

// Map is the part of a scene the route needs, sorted by stable ID.
type Map struct {
	Player        uuid.UUID
	Body          Box        // the player's box
	Feet          [2]float32 // the player's origin
	Mask          uint32
	Solids, Goals []Box
	Unsupported   int // colliders without a 2D shape, left out
}

// ErrNoPlayer is returned by [Read] for a map without a character body.
var ErrNoPlayer = errors.New("the map has no player: add one with Ctrl+P")

// Read collects the map from st, propagating transforms first.
func Read(st world.Store) (Map, error) {
	st.Propagate()
	var m Map
	var solids []Box
	var masks []uint32
	found := false
	for i := range st.Len() {
		e := st.At(i)
		b, role := Bounds(st, e)
		switch role {
		case Player:
			if !found || bytes.Compare(b.ID[:], m.Player[:]) < 0 {
				g, _ := world.WorldTransform(st, e)
				m.Player, m.Body, m.Feet, found = b.ID, b, [2]float32{g.Position[0], g.Position[1]}, true
				m.Mask = st.Get(e, physics.CharacterBodyComponentID).(*physics.CharacterBody).Mask
			}
		case Goal:
			m.Goals = append(m.Goals, b)
		case Solid:
			solids = append(solids, b)
			masks = append(masks, st.Get(e, physics.ColliderComponentID).(*physics.Collider).Layer)
		case Unsupported:
			m.Unsupported++
		}
	}
	if !found {
		return m, ErrNoPlayer
	}
	for i, b := range solids {
		if masks[i]&m.Mask != 0 {
			m.Solids = append(m.Solids, b)
		}
	}
	byID := func(a, b Box) int { return bytes.Compare(a.ID[:], b.ID[:]) }
	slices.SortFunc(m.Solids, byID)
	slices.SortFunc(m.Goals, byID)
	return m, nil
}

// Floor returns the lowest solid edge: below it by [FallDepth] the player
// has fallen off the map. Without solids it is the player's feet.
func (m Map) Floor() float32 {
	if len(m.Solids) == 0 {
		return m.Body.MinY
	}
	y := m.Solids[0].MinY
	for _, s := range m.Solids[1:] {
		y = min(y, s.MinY)
	}
	return y
}
