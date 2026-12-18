package studio

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"
	"path/filepath"

	"github.com/gogpu/ui/offscreen"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/widget"
	"github.com/trogonengine/core/contracts/platform"
	"github.com/trogonengine/editor/extension"
)

const keyPlay = platform.KeyF1 + 4

type button struct {
	bounds image.Rectangle
	key    platform.Key
	ctrl   bool
	index  int
	extend *extension.Command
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
	physical := func(p image.Point) image.Point { return image.Pt((p.X*w+size.X/2)/size.X, (p.Y*h+size.Y/2)/size.Y) }
	r := viewportRect(size)
	return image.Rectangle{Min: physical(r.Min), Max: physical(r.Max)}
}

func (e *studio) click(x, y float32, ctrl bool) {
	w, h := e.win.FramebufferSize()
	if w < 1 || h < 1 || e.layer == nil {
		return
	}
	size := e.layer.Rect.Size()
	e.hit(image.Pt(int(x*float32(size.X)/float32(w)), int(y*float32(size.Y)/float32(h))), size, ctrl)
}

// hit acts on a click. With ctrl, a row or a marker joins or leaves the
// selection instead of replacing it.
func (e *studio) hit(pt, size image.Point, ctrl bool) {
	for _, b := range e.buttons {
		if !pt.In(b.bounds) {
			continue
		}
		switch {
		case b.extend != nil:
			e.extend(*b.extend)
		case b.key != 0:
			e.execute(b.key, b.ctrl)
		default:
			e.pick(b.index, ctrl)
			e.redraw()
		}
		return
	}
	if i := e.view.pick(e.nodes, viewportRect(size), pt); i >= 0 {
		e.pick(i, ctrl)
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

func (e *studio) paint(size image.Point) {
	w, h := size.X, size.Y
	e.layer = image.NewRGBA(image.Rectangle{Max: size})
	e.buttons = e.buttons[:0]
	fill := func(r image.Rectangle, c uint32) {
		bg := color.RGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 255}
		draw.Draw(e.layer, r, image.NewUniform(bg), image.Point{}, draw.Src)
	}
	text := func(r image.Rectangle, str string, sz int, fg, bg uint32, bold bool) {
		label := primitives.Text(str).FontSize(float32(sz)).Color(widget.Hex(fg))
		if bold {
			label.Bold()
		}
		out := offscreen.NewRenderer(r.Dx(), r.Dy(), offscreen.WithBackground(widget.Hex(bg)))
		out.Render(primitives.HBox(label).PaddingXY(9, float32(r.Dy()-sz-4)/2))
		draw.Draw(e.layer, r, out.Image(), image.Point{}, draw.Src)
	}
	buttonAt := func(x, y, width int, label string, key platform.Key, ctrl bool, fg, bg uint32) {
		r := image.Rect(x, y, x+width, y+32)
		e.buttons = append(e.buttons, button{bounds: r, key: key, ctrl: ctrl})
		fill(r, line)
		text(r.Inset(1), label, 13, fg, bg, true)
	}
	heading := func(x, y int, name string) {
		text(image.Rect(x, y, x+200, y+26), name, 12, muted, rail, true)
	}

	fill(e.layer.Rect, ink)
	viewport := viewportRect(size)
	draw.Draw(e.layer, viewport, image.Transparent, image.Point{}, draw.Src)
	text(image.Rect(17, 10, 144, 46), "T R O G O N", 17, white, ink, true)
	fill(image.Rect(12, 16, 16, 39), orange)
	title := filepath.Base(e.path)
	if e.scene.Document.Dirty() {
		title = "*  " + title
	}
	text(image.Rect(150, 12, w-428, 44), title, 15, cyan, ink, false)
	if e.play == nil {
		buttonAt(w-416, 12, 80, "Undo", platform.KeyZ, true, white, field)
		buttonAt(w-330, 12, 80, "Redo", platform.KeyY, true, white, field)
		buttonAt(w-244, 12, 104, "Save   Ctrl+S", platform.KeyS, true, white, field)
		buttonAt(w-128, 12, 110, "Play      F5", keyPlay, false, ink, orange)
	} else {
		text(image.Rect(w-370, 12, w-136, 44), "PLAYING A COPY", 13, cyan, ink, true)
		buttonAt(w-128, 12, 110, "Stop     F5", keyPlay, false, ink, cyan)
	}
	fill(image.Rect(0, 55, w, 57), line)
	fill(image.Rect(0, 57, 221, h-56), rail)
	heading(6, 77, fmt.Sprintf("HIERARCHY    /    %d", len(e.nodes)))
	// Extension commands take their rows from the bottom of the hierarchy.
	var tools []extension.Command
	if e.play == nil {
		tools = e.commands.List()
	}
	top := h - 136
	if len(tools) > 0 {
		top -= 30 + 38*len(tools)
		heading(6, top, "EXTENSIONS")
		for i := range tools {
			y := top + 30 + 38*i
			buttonAt(13, y, 194, tools[i].Label, 0, false, white, field)
			e.buttons[len(e.buttons)-1].extend = &tools[i]
		}
	}
	nrows := max(1, (top-113)/34)
	start := e.selected / nrows * nrows
	for i := start; i < min(len(e.nodes), start+nrows); i++ {
		y := 112 + 34*(i-start)
		r := image.Rect(10, y, 211, y+32)
		fg, bg := uint32(white), uint32(rail)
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
	if e.play == nil {
		buttonAt(13, h-98, 194, "+  Add marker    Ctrl+N", platform.KeyN, true, cyan, field)
	}
	x := w - 221
	fill(image.Rect(x-12, 57, w, h-56), rail)
	heading(x, 77, "INSPECTOR")
	if len(e.nodes) > 0 {
		n := e.current()
		text(image.Rect(x, 111, w-12, 146), n.name, 16, white, rail, true)
		text(image.Rect(x, 147, w-12, 176), n.id.String()[:18], 12, muted, rail, false)
		heading(x, 200, "LOCAL POSITION    /    m")
		for axis, c := range []uint32{0xff9988, cyan, 0x92baff} {
			y := 240 + 40*axis
			text(image.Rect(x, y, x+113, y+32), fmt.Sprintf("%c    %.2f", "XYZ"[axis], n.local[axis]), 14, c, ink, true)
			buttonAt(x+119, y, 39, " -", directions[axis][0], false, white, field)
			buttonAt(x+163, y, 39, " +", directions[axis][1], false, white, field)
		}
		heading(x, 369, "Step   0.25 m")
		buttonAt(x, h-100, 202, "Frame selection     F", platform.KeyF, false, white, field)
	}
	fill(image.Rect(0, h-56, w, h-55), line)
	text(image.Rect(8, h-52, w-8, h-27), e.status, 13, cyan, ink, false)
	text(image.Rect(8, h-27, w-8, h-3), "Arrows   Move X/Z       PgUp / PgDn   Move Y       Q / E   Orbit       - / +   Zoom       Ctrl+Z / Ctrl+Y   Undo / Redo       Ctrl+Click   Add to selection", 12, muted, ink, false)
}
