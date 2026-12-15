package studio

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"uuid"

	"github.com/go-gl/mathgl/mgl32"
	"github.com/trogonengine/core"
	"github.com/trogonengine/core/contracts/physics"
	"github.com/trogonengine/core/contracts/platform"
	"github.com/trogonengine/core/contracts/world"
	"github.com/trogonengine/editor/inspector"
	"github.com/trogonengine/editor/layout"
	"github.com/trogonengine/editor/map2d"
	"github.com/trogonengine/render/scene2d"
)

// The 2D view shows the scene's XY plane from the side, through a
// scene2d camera, with X right and Y up. Box colliders are tiles, box
// triggers goals and a character body the player; see package map2d.
// Studio paints the sprites into its overlay with scene2d's order and
// hit tests the same pixel rectangles.
const keyFlat = platform.KeyV

// flatDirections are the arrow keys of the 2D view: X and Y.
var flatDirections = [2][2]platform.Key{{platform.KeyLeft, platform.KeyRight}, {platform.KeyDown, platform.KeyUp}}

// camera2D maps the plane to the overlay's points in vp. The view's
// distance is the height it shows, in metres, around its focus.
func (e *studio) camera2D(vp image.Rectangle) scene2d.Camera {
	s := float32(vp.Dy()) / e.view.distance
	return scene2d.Camera{Scale: s,
		OffsetX: float32(vp.Min.X+vp.Max.X)/2 - float32(e.view.focus[0]*s),
		OffsetY: float32(vp.Min.Y+vp.Max.Y)/2 + float32(e.view.focus[1]*s)}
}

// plane returns the point of the plane under pt.
func (e *studio) plane(vp image.Rectangle, pt image.Point) vec {
	c := e.camera2D(vp)
	return vec{(float32(pt.X) - c.OffsetX) / c.Scale, -(float32(pt.Y) - c.OffsetY) / c.Scale, 0}
}

// sprite returns the scene2d sprite of a node: scene2d's Y grows down.
func sprite(n node) scene2d.Sprite {
	b := n.box
	layer := [...]int32{map2d.Marker: 2, map2d.Solid: 0, map2d.Goal: 1, map2d.Player: 3, map2d.Unsupported: 2}[n.role]
	c := [...]uint32{map2d.Marker: 0x7088a8, map2d.Solid: 0x5b6b7c, map2d.Goal: 0x8fd19e, map2d.Player: orange, map2d.Unsupported: 0xff6b6b}[n.role]
	if n.role == map2d.Marker && n.kind != authored {
		c = []uint32{white, 0x8fd19e, orange, 0xff6b6b}[n.kind]
	}
	if n.tint != 0 {
		c = n.tint
	}
	if n.piece != nil && n.piece.Role == layout.Room {
		layer = -1 // a room's checkpoint lies under its walls and items
	}
	return scene2d.Sprite{Name: n.name, Rect: scene2d.Rect{X: b.MinX, Y: -b.MaxY, W: b.MaxX - b.MinX, H: b.MaxY - b.MinY},
		Layer: layer, Color: color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 255}}
}

// flatScene has one sprite per node, in node order.
func (e *studio) flatScene(vp image.Rectangle) *scene2d.Scene {
	s := &scene2d.Scene{Camera: e.camera2D(vp)}
	for _, n := range e.nodes {
		s.Sprites = append(s.Sprites, sprite(n))
	}
	return s
}

// pickFlat returns the topmost node drawn under pt, or -1.
func (e *studio) pickFlat(vp image.Rectangle, pt image.Point) int {
	if !pt.In(vp) {
		return -1
	}
	return e.flatScene(vp).Hit(float32(pt.X), float32(pt.Y))
}

func (e *studio) paintFlat(fill func(image.Rectangle, uint32), vp image.Rectangle) {
	fill(vp, 0x0e151d)
	c := e.camera2D(vp)
	lo, hi := e.plane(vp, vp.Min), e.plane(vp, vp.Max)
	for x := math.Ceil(float64(lo[0])); x <= float64(hi[0]); x++ {
		px := c.Pixels(scene2d.Rect{X: float32(x)}).Min.X
		col := uint32(0x1b2733)
		if x == 0 {
			col = 0x14757f
		}
		fill(image.Rect(px, vp.Min.Y, px+1, vp.Max.Y), col)
	}
	for y := math.Ceil(float64(hi[1])); y <= float64(lo[1]); y++ {
		py := c.Pixels(scene2d.Rect{Y: -float32(y)}).Min.Y
		col := uint32(0x1b2733)
		if y == 0 {
			col = 0xb03621
		}
		fill(image.Rect(vp.Min.X, py, vp.Max.X, py+1), col)
	}
	s := e.flatScene(vp)
	for _, q := range s.Quads(nil) {
		fill(q.Rect.Intersect(vp), uint32(q.Color.R)<<16|uint32(q.Color.G)<<8|uint32(q.Color.B))
	}
	outline := func(i int, col uint32) {
		r := c.Pixels(s.Sprites[i].Rect)
		for _, edge := range []image.Rectangle{
			{Min: r.Min, Max: image.Pt(r.Max.X, r.Min.Y+2)}, {Min: image.Pt(r.Min.X, r.Max.Y-2), Max: r.Max},
			{Min: r.Min, Max: image.Pt(r.Min.X+2, r.Max.Y)}, {Min: image.Pt(r.Max.X-2, r.Min.Y), Max: r.Max},
		} {
			fill(edge.Intersect(vp), col)
		}
	}
	for i, n := range e.nodes {
		if i != e.selected && e.marked(n.id) {
			outline(i, 0x2a8f88)
		}
	}
	if len(e.nodes) > 0 {
		outline(e.selected, cyan)
	}
}

// frameMap fits every node in the 2D view of a viewport of size.
func (e *studio) frameMap(size image.Point) {
	if len(e.nodes) == 0 {
		e.view.focus, e.view.distance = vec{}, 8
		return
	}
	b := e.nodes[0].box
	for _, n := range e.nodes[1:] {
		b.MinX, b.MinY = min(b.MinX, n.box.MinX), min(b.MinY, n.box.MinY)
		b.MaxX, b.MaxY = max(b.MaxX, n.box.MaxX), max(b.MaxY, n.box.MaxY)
	}
	vp := e.viewRect(size)
	e.view.focus = vec{(b.MinX + b.MaxX) / 2, (b.MinY + b.MaxY) / 2, 0}
	e.view.distance = min(100, max(4, b.MaxY-b.MinY+2, (b.MaxX-b.MinX+2)*float32(vp.Dy())/float32(vp.Dx())))
}

// layerSize is the overlay's size, or the default window's before the
// first paint.
func (e *studio) layerSize() image.Point {
	if e.painted != (image.Point{}) {
		return e.painted
	}
	return image.Pt(1280, 800)
}

// addPiece spawns a tile, a goal or the player at the 2D view's focus, as
// one undo step. A map has one player.
func (e *studio) addPiece(role map2d.Role) (uuid.UUID, error) {
	occupied := map[mgl32.Vec2]bool{}
	for _, n := range e.nodes {
		if n.role == map2d.Player && role == map2d.Player {
			return n.id, errors.New("the map already has a player")
		}
		occupied[mgl32.Vec2{n.pose.Position[0], n.pose.Position[1]}] = true
	}
	p := vec{snap(e.view.focus[0]), snap(e.view.focus[1]), 0}
	for occupied[mgl32.Vec2{p[0], p[1]}] {
		p[0]++
	}
	name := fmt.Sprintf("Tile %d", len(e.nodes)+1)
	var c world.SceneComponent
	switch role {
	case map2d.Player:
		name = "Player"
		c = world.SceneComponent{Name: "physics.character"}
	default:
		c = world.SceneComponent{Name: "physics.collider", Fields: []world.SceneField{
			{ID: 1, Value: core.UintValue(uint64(physics.ShapeBox))},
			{ID: 3, Value: core.Vec3Value([3]float32{.5, .5, .5})},
			{ID: 7, Value: core.BoolValue(role == map2d.Goal)},
		}}
		if role == map2d.Goal {
			name = "Goal"
		}
	}
	return e.scene.Document.Spawn("Add "+strings.ToLower(strings.Fields(name)[0]), []world.SceneComponent{
		{Name: "world.name", Fields: []world.SceneField{{ID: 1, Value: core.TextValue(core.MustText(name))}}},
		{Name: "world.transform", Fields: []world.SceneField{{ID: 1, Value: core.Vec3Value(p)}}},
		c,
	})
}

// fieldRow is one line of the 2D inspector: a component heading, or a
// lane of a field with its component's name.
type fieldRow struct {
	heading   string
	component string
	f         inspector.Field
}

// rows lists the selected entity's authored fields that the XY plane
// uses, from the inspector's own field list: X and Y lanes, scalars,
// flags and switches. Rotations, Z lanes, names and references stay in
// the 3D inspector.
func (e *studio) rows() []fieldRow {
	if len(e.nodes) == 0 {
		return nil
	}
	st := e.store()
	var out []fieldRow
	last := core.ComponentID(0)
	for _, f := range inspector.Common(st, []uuid.UUID{e.current().id}) {
		switch f.Schema.Kind {
		case core.KindQuat, core.KindText, core.KindUUID, core.KindArray:
			continue
		}
		if f.Lane < 0 || f.Lane > 1 {
			continue
		}
		ct, _ := st.Types().ByID(f.Component)
		if f.Component != last {
			out = append(out, fieldRow{heading: ct.Name()})
			last = f.Component
		}
		out = append(out, fieldRow{component: ct.Name(), f: f})
	}
	return out
}

// name is the row's field and lane, such as half_extents.x.
func (r fieldRow) name() string {
	if r.f.Schema.Kind == core.KindVec2 || r.f.Schema.Kind == core.KindVec3 || r.f.Schema.Kind == core.KindVec4 {
		return r.f.Schema.Name + "." + string("xyzw"[r.f.Lane])
	}
	return r.f.Schema.Name
}

// value is the row's value as the inspector shows it, with enum names.
func (r fieldRow) value() string {
	f := r.f
	switch {
	case f.Schema.Kind == core.KindBool && f.Value == "true":
		return "on"
	case f.Schema.Kind == core.KindBool:
		return "off"
	case f.Schema.Enum != "":
		names := strings.Split(f.Schema.Enum, "|")
		var i int
		if _, err := fmt.Sscan(f.Value, &i); err == nil && i < len(names) {
			return names[i]
		}
	}
	return f.Value
}

// step is a row's -/+ increment: the grid for lengths.
func step(f inspector.Field) float64 {
	switch {
	case f.Schema.Kind == core.KindInt || f.Schema.Kind == core.KindUint:
		return 1
	case f.Schema.Unit == "m":
		return gridStep
	}
	return .05
}

// nudge changes one field lane of entity id by one step in direction
// dir, through the inspector's own parser and bounds. It is one undo
// step, or during Play a change to the running copy only.
func (e *studio) nudge(id uuid.UUID, r fieldRow, dir int) error {
	f := r.f
	st := e.store()
	obj, ok := st.Lookup(id)
	if !ok {
		return errors.New("missing entity")
	}
	ct, _ := st.Types().ByID(f.Component)
	c := st.Get(obj, f.Component)
	old, _ := ct.GetField(c, f.Schema.ID)
	var v core.Value
	var err error
	if f.Schema.Kind == core.KindBool {
		v, err = f.Replace(old, fmt.Sprint(dir > 0))
	} else {
		v, err = f.Offset(old, float64(dir)*step(f))
	}
	if err != nil || v == old {
		return err
	}
	if e.play != nil {
		if err := ct.SetField(c, f.Schema.ID, v); err != nil {
			return err
		}
		st.Touch()
		return nil
	}
	return e.scene.Document.Edit("Set "+r.name(), core.SetField(id, f.Component, f.Schema.ID, v))
}

// paintFields draws the 2D inspector from y down to bottom, a page at a
// time: PgUp and PgDn scroll it.
func (e *studio) paintFields(p painter, x, y, bottom int) {
	rows := e.rows()
	fits := max(1, (bottom-y-30)/28)
	e.fieldTop = max(0, min(e.fieldTop, len(rows)-fits))
	title := "FIELDS"
	if len(rows) > fits {
		title = fmt.Sprintf("FIELDS    %d-%d / %d    PgUp / PgDn", e.fieldTop+1, min(len(rows), e.fieldTop+fits), len(rows))
	}
	p.heading(x, y, title)
	y += 30
	id := e.current().id
	for _, r := range rows[e.fieldTop:min(len(rows), e.fieldTop+fits)] {
		if r.heading != "" {
			p.text(image.Rect(x, y+6, x+202, y+26), r.heading, 11, cyan, rail, true)
			y += 28
			continue
		}
		p.text(image.Rect(x, y, x+98, y+26), r.name(), 12, muted, rail, false)
		p.text(image.Rect(x+92, y, x+148, y+26), r.value(), 12, white, rail, true)
		for i, dir := range []int{-1, 1} {
			b := image.Rect(x+150+28*i, y, x+176+28*i, y+26)
			p.fill(b, line)
			p.text(b.Inset(1), []string{"-", "+"}[i], 13, white, field, true)
			e.buttons = append(e.buttons, button{bounds: b, field: r.component + "/" + r.name(), step: dir, do: func() {
				err := e.nudge(id, r, dir)
				e.status = fmt.Sprintf("Set %s    /    %s", r.name(), r.component)
				if err != nil {
					e.status = err.Error()
				}
				e.refresh(id)
				e.remember()
			}})
		}
		y += 28
	}
}
