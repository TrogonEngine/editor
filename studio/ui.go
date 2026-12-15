package studio

import (
	"fmt"
	"image"
	"math"
	"path/filepath"
	"slices"

	"github.com/trogonengine/core/contracts/platform"
	"github.com/trogonengine/editor/extension"
)

const keyPlay = platform.KeyF1 + 4

type button struct {
	bounds image.Rectangle
	key    platform.Key
	ctrl   bool
	index  int
	do     func()             // a panel action, when key is 0
	field  string             // the 2D inspector's component/field.lane, for do
	step   int                // its direction, -1 or 1
	extend *extension.Command // a plugin command, run on the selection
}

func logical(w, h int, scale float64) image.Point {
	s := max(1/max(1, scale), 960/float64(w), 600/float64(h))
	return image.Pt(int(math.Round(float64(w)*s)), int(math.Round(float64(h)*s)))
}

func viewportRect(size image.Point) image.Rectangle {
	return image.Rect(222, 57, size.X-234, size.Y-56)
}

func (e *studio) panel(w, h int) image.Rectangle {
	if w < 1 || h < 1 {
		return image.Rectangle{}
	}
	size := logical(w, h, e.win.ScaleFactor())
	points, pixels := e.mapping(w, h, size)
	physical := func(p image.Point) image.Point {
		return image.Pt((p.X*pixels.X+points.X/2)/points.X, (p.Y*pixels.Y+points.Y/2)/points.Y)
	}
	r := e.viewRect(size)
	return image.Rectangle{Min: physical(r.Min), Max: physical(r.Max)}
}

// mapping returns how many points span how many pixels on each axis of a w
// by h window that shows size points. The CPU layer is stretched over the
// window, so its axes differ by the rounding of size. The canvas has one
// scale: the larger one, which leaves no uncovered edge.
func (e *studio) mapping(w, h int, size image.Point) (points, pixels image.Point) {
	switch {
	case e.gpu == nil:
		return size, image.Pt(w, h)
	case w*size.Y >= h*size.X:
		return image.Pt(size.X, size.X), image.Pt(w, w)
	}
	return image.Pt(size.Y, size.Y), image.Pt(h, h)
}

// logicalAt converts a physical pointer position to the overlay's points.
func (e *studio) logicalAt(x, y float32) (pt, size image.Point, ok bool) {
	w, h := e.win.FramebufferSize()
	if w < 1 || h < 1 || e.painted == (image.Point{}) {
		return pt, size, false
	}
	points, pixels := e.mapping(w, h, e.painted)
	return image.Pt(int(x*float32(points.X)/float32(pixels.X)), int(y*float32(points.Y)/float32(pixels.Y))), e.painted, true
}

func (e *studio) click(x, y float32, ctrl bool) {
	if pt, size, ok := e.logicalAt(x, y); ok {
		e.hit(pt, size, ctrl)
	}
}

func (e *studio) pointer(x, y float32) {
	if e.drag == nil && e.ui.drag == nil {
		return
	}
	if pt, size, ok := e.logicalAt(x, y); ok {
		if e.ui.drag != nil {
			e.dragWidget(pt)
			return
		}
		e.dragTo(pt, size)
	}
}

// hit acts on a click. With ctrl, a hierarchy row or a marker joins or
// leaves the selection instead of replacing it.
func (e *studio) hit(pt, size image.Point, ctrl bool) {
	for _, b := range e.buttons {
		if !pt.In(b.bounds) {
			continue
		}
		if b.key != 0 {
			e.execute(b.key, b.ctrl)
			return
		}
		if b.do != nil {
			b.do()
			e.redraw()
			return
		}
		if b.extend != nil {
			e.extend(*b.extend)
			return
		}
		e.pick(b.index, ctrl)
		e.remember()
		e.redraw()
		return
	}
	if e.ui.on {
		if e.ui.entry == nil && e.pickWidget(pt) {
			e.redraw()
		}
		return
	}
	pick := e.view.pick(e.nodes, e.viewRect(size), pt)
	if e.flat {
		pick = e.pickFlat(e.viewRect(size), pt)
	}
	if i := pick; i >= 0 {
		e.pick(i, ctrl)
		if !ctrl {
			e.grab(pt, size)
		}
		e.remember()
		e.redraw()
	}
}

const (
	ink    = 0x0b1017
	rail   = 0x141c26
	field  = 0x212e3d
	line   = 0x344656
	white  = 0xe5edf5
	muted  = 0xa0b1c2
	cyan   = 0x56e0cf
	orange = 0xff903e
)

// paint draws the UI for a window of size points: into a new layer, or as
// the GPU UI's next frame. It also lays out the buttons.
func (e *studio) paint(size image.Point) {
	w, h := size.X, size.Y
	var s surface
	if e.gpu != nil {
		e.gpu.ops = e.gpu.ops[:0]
		s = e.gpu
	} else {
		e.layer = image.NewRGBA(image.Rectangle{Max: size})
		s = raster{e.layer}
	}
	e.painted = size
	e.buttons = e.buttons[:0]
	fill, text := s.fill, s.text
	buttonAt := func(x, y, width int, label string, key platform.Key, ctrl bool, fg, bg uint32) {
		r := image.Rect(x, y, x+width, y+32)
		e.buttons = append(e.buttons, button{bounds: r, key: key, ctrl: ctrl})
		fill(r, line)
		text(r.Inset(1), label, 13, fg, bg, true)
	}
	heading := func(x, y int, name string) {
		text(image.Rect(x, y, x+200, y+26), name, 12, muted, rail, true)
	}

	if e.ui.on || e.char.on || e.flat {
		fill(image.Rect(0, 0, w, h), ink)
	} else {
		// The scene shows through the viewport, so nothing may be drawn
		// there. The strips overlap at the corners: at a fractional scale
		// their edges blend.
		v := e.viewRect(size)
		fill(image.Rect(0, 0, w, v.Min.Y), ink)
		fill(image.Rect(0, v.Max.Y, w, h), ink)
		fill(image.Rect(0, 0, v.Min.X, h), ink)
		fill(image.Rect(v.Max.X, 0, w, h), ink)
	}
	text(image.Rect(17, 10, 144, 46), "T R O G O N", 17, white, ink, true)
	fill(image.Rect(12, 16, 16, 39), orange)
	title := filepath.Base(e.scene.Path)
	if e.scene.Document.Dirty() {
		title = "*  " + title
	}
	if e.ui.on {
		title = filepath.Base(e.ui.ed.Path())
		if e.ui.ed.Dirty() {
			title = "*  " + title
		}
	}
	if e.char.on {
		title = e.char.title()
	}
	if len(e.open) > 1 {
		title += fmt.Sprintf("    %d / %d    Ctrl+Tab", slices.Index(e.open, e.scene)+1, len(e.open))
	}
	text(image.Rect(150, 12, w-428, 44), title, 15, cyan, ink, false)
	if e.play == nil && e.ui.play == nil {
		buttonAt(w-416, 12, 80, "Undo", platform.KeyZ, true, white, field)
		buttonAt(w-330, 12, 80, "Redo", platform.KeyY, true, white, field)
		buttonAt(w-244, 12, 104, "Save   Ctrl+S", platform.KeyS, true, white, field)
		buttonAt(w-128, 12, 110, "Play      F5", keyPlay, false, ink, orange)
	} else {
		text(image.Rect(w-370, 12, w-136, 44), "PLAYING A COPY", 13, cyan, ink, true)
		buttonAt(w-128, 12, 110, "Stop     F5", keyPlay, false, ink, cyan)
	}
	fill(image.Rect(0, 55, w, 57), line)
	if e.ui.on {
		e.paintScreen(painter{fill: fill, text: text, heading: heading, button: buttonAt, image: s.image}, size)
	} else if e.char.on {
		e.paintCharacter(painter{fill: fill, text: text, heading: heading, button: buttonAt}, size)
	} else {
		e.paintScene(painter{fill: fill, text: text, heading: heading, button: buttonAt}, size)
	}
	fill(image.Rect(0, h-56, w, h-55), line)
	text(image.Rect(8, h-52, w-8, h-27), e.status, 13, cyan, ink, false)
	hint := "Drag   Move snapped       Arrows   Move X/Z       PgUp / PgDn   Move Y       Q / E   Orbit       - / +   Zoom       V   2D view       U   Screen       C   Character       Ctrl+Click   Add to selection       Ctrl+Z / Ctrl+Y   Undo / Redo"
	switch {
	case e.ui.on:
		hint = "Drag   Move / resize at the corner       Arrows   Move 4       Tab   Next widget       Del   Delete       F5   Play       U   3D view       Ctrl+Z / Ctrl+Y   Undo / Redo"
	case e.char.on:
		hint = "Tab / Up / Down   Slot       [ / ]   Swap part       Del   None       M   Morph       - / +   Value       L   Line       F5   Audition       Space   Pause       C   3D view       Ctrl+Z / Ctrl+Y   Undo / Redo"
	case e.flat:
		hint = "Drag   Move snapped       Arrows   Move X/Y       - / +   Zoom       F5   Play the route       V   3D view       Ctrl+Z / Ctrl+Y   Undo / Redo"
	}
	text(image.Rect(8, h-27, w-8, h-3), hint, 12, muted, ink, false)
}

// paintScene draws the hierarchy, inspector and graph panel of a scene.
func (e *studio) paintScene(p painter, size image.Point) {
	w, h := size.X, size.Y
	fill, text, heading, buttonAt := p.fill, p.text, p.heading, p.button
	viewport := e.viewRect(size)
	fill(image.Rect(0, 57, 221, h-56), rail)
	if e.flat {
		e.paintFlat(fill, viewport)
	}
	heading(6, 77, fmt.Sprintf("HIERARCHY    /    %d", len(e.nodes)))
	top := h - 136 // above the buttons under the hierarchy
	if e.flat && e.play == nil {
		top = h - 212 // room for the 2D add buttons
	}
	// Plugin commands take their rows from the bottom of the hierarchy.
	var tools []extension.Command
	if e.play == nil && e.commands != nil {
		tools = e.commands.List()
	}
	if len(tools) > 0 {
		top -= 30 + 38*len(tools)
		heading(6, top, "EXTENSIONS")
		for i := range tools {
			buttonAt(13, top+30+38*i, 194, tools[i].Label, 0, false, white, field)
			e.buttons[len(e.buttons)-1].extend = &tools[i]
		}
	}
	nrows := max(1, (top-113)/34)
	start := e.selected / nrows * nrows
	for i := start; i < min(len(e.nodes), start+nrows); i++ {
		y := 112 + 34*(i-start)
		r := image.Rect(10, y, 211, y+32)
		fg, bg := []uint32{white, 0x8fd19e, orange, 0xff6b6b}[e.nodes[i].kind], uint32(rail)
		if e.marked(e.nodes[i].id) {
			bg = 0x14393e
		}
		if i == e.selected {
			fg, bg = cyan, 0x14393e
			fill(image.Rect(7, y, 10, y+32), cyan)
		}
		text(r, e.nodes[i].name, 14, fg, bg, i == e.selected)
		e.buttons = append(e.buttons, button{bounds: r, index: i})
	}
	if len(e.nodes) == 0 {
		heading(6, 117, "No transforms")
	}
	buttonAt(13, h-136, 194, "Next marker       Tab", platform.KeyTab, false, white, field)
	switch {
	case e.play == nil && e.flat:
		buttonAt(13, h-212, 194, "+  Add player    Ctrl+P", platform.KeyP, true, orange, field)
		buttonAt(13, h-174, 194, "+  Add goal       Ctrl+G", platform.KeyG, true, 0x8fd19e, field)
		buttonAt(13, h-98, 194, "+  Add tile        Ctrl+N", platform.KeyN, true, cyan, field)
	case e.play == nil:
		buttonAt(13, h-98, 194, "+  Add marker    Ctrl+N", platform.KeyN, true, cyan, field)
	}
	x := w - 221
	fill(image.Rect(x-12, 57, w, h-56), rail)
	heading(x, 77, "INSPECTOR")
	if len(e.nodes) > 0 {
		n := e.current()
		text(image.Rect(x, 111, w-12, 146), n.name, 16, white, rail, true)
		ident := n.id.String()[:18]
		if n.key != "" {
			ident = n.key + "    " + []string{"", "generated", "hand edit   Del", "orphan   Del"}[n.kind]
		}
		text(image.Rect(x, 147, w-12, 176), ident, 12, muted, rail, false)
	}
	if len(e.nodes) > 0 && e.flat && e.current().key == "" {
		e.paintFields(painter{fill: fill, text: text, heading: heading}, x, 190, h-110)
		buttonAt(x, h-100, 202, "Frame selection     F", platform.KeyF, false, white, field)
	} else if len(e.nodes) > 0 {
		n := e.current()
		heading(x, 200, "LOCAL POSITION    /    m")
		for axis, c := range []uint32{0xff9988, cyan, 0x92baff} {
			y := 240 + 40*axis
			text(image.Rect(x, y, x+113, y+32), fmt.Sprintf("%c    %.2f", "XYZ"[axis], n.local[axis]), 14, c, ink, true)
			buttonAt(x+119, y, 39, " -", directions[axis][0], false, white, field)
			buttonAt(x+163, y, 39, " +", directions[axis][1], false, white, field)
		}
		heading(x, 369, fmt.Sprintf("Step / snap   %.2f m", gridStep))
		buttonAt(x, h-100, 202, "Frame selection     F", platform.KeyF, false, white, field)
	}
	if e.layout != nil {
		e.paintLayout(painter{fill: fill, text: text, heading: heading, button: buttonAt}, size)
	} else if e.graph != nil {
		e.paintGraph(painter{fill: fill, text: text, heading: heading, button: buttonAt}, size)
	}
}
