package studio

import (
	"image"
	"image/color"
	"image/draw"
	"slices"

	"github.com/trogonengine/ui/event"
	"github.com/trogonengine/ui/geometry"
	"github.com/trogonengine/ui/offscreen"
	"github.com/trogonengine/ui/primitives"
	"github.com/trogonengine/ui/widget"
)

// surface is what paint draws on, in logical points: the CPU layer
// (raster), or the operations that the window's canvas replays (recorder).
type surface interface {
	fill(r image.Rectangle, c uint32)
	// text draws one line over a background that fills r, clipped to r.
	text(r image.Rectangle, str string, size int, fg, bg uint32, bold bool)
	// image blends img, which has r's size, over what r holds.
	image(r image.Rectangle, img *image.RGBA)
}

// label is the widget that both surfaces draw a text with, in a box of
// height h: the measuring, the padding and the line breaking are shared.
func label(str string, size int, fg uint32, bold bool, h int) widget.Widget {
	t := primitives.Text(str).FontSize(float32(size)).Color(widget.Hex(fg))
	if bold {
		t.Bold()
	}
	return primitives.HBox(t).PaddingXY(9, float32(h-size-4)/2)
}

// raster paints the layer that window.Plugin.DrawOverlay uploads, with the
// CPU.
type raster struct{ layer *image.RGBA }

func (s raster) fill(r image.Rectangle, c uint32) {
	bg := color.RGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 255}
	draw.Draw(s.layer, r, image.NewUniform(bg), image.Point{}, draw.Src)
}

func (s raster) text(r image.Rectangle, str string, size int, fg, bg uint32, bold bool) {
	out := offscreen.NewRenderer(r.Dx(), r.Dy(), offscreen.WithBackground(widget.Hex(bg)))
	out.Render(label(str, size, fg, bold, r.Dy()))
	draw.Draw(s.layer, r, out.Image(), image.Point{}, draw.Src)
}

func (s raster) image(r image.Rectangle, img *image.RGBA) {
	draw.Draw(s.layer, r, img, img.Rect.Min, draw.Over)
}

// op is one recorded drawing operation: an image if img is set, a text if
// size is, or else a fill with bg.
type op struct {
	r      image.Rectangle
	str    string
	size   int
	fg, bg uint32
	bold   bool
	img    *image.RGBA
}

// recorder keeps the operations of a paint for a canvas to replay.
type recorder struct{ ops []op }

func (s *recorder) fill(r image.Rectangle, c uint32) { s.ops = append(s.ops, op{r: r, bg: c}) }

func (s *recorder) text(r image.Rectangle, str string, size int, fg, bg uint32, bold bool) {
	s.ops = append(s.ops, op{r: r, str: str, size: size, fg: fg, bg: bg, bold: bold})
}

func (s *recorder) image(r image.Rectangle, img *image.RGBA) {
	s.ops = append(s.ops, op{r: r, img: img})
}

// replay draws the fills and texts of ops on a canvas. Like draw.Draw, it
// ignores empty rectangles.
func replay(canvas widget.Canvas, ops []op) {
	ctx := widget.NewContext() // the fonts of raster's labels, not the App theme's
	for _, o := range ops {
		if o.r.Empty() {
			continue
		}
		r := rect(o.r)
		canvas.DrawRect(r, widget.Hex(o.bg))
		if o.str == "" {
			continue
		}
		w := label(o.str, o.size, o.fg, o.bold, o.r.Dy())
		w.Layout(ctx, geometry.Loose(r.Size()))
		canvas.PushClip(r)
		canvas.PushTransform(r.Min)
		widget.DrawTree(w, ctx, canvas)
		canvas.PopTransform()
		canvas.PopClip()
	}
}

func rect(r image.Rectangle) geometry.Rect {
	return geometry.NewRect(float32(r.Min.X), float32(r.Min.Y), float32(r.Dx()), float32(r.Dy()))
}

// chrome is the root widget of the window's ui App: Studio's whole UI,
// transparent where paint drew nothing. Its own scene has what was painted
// before the screen preview, its children are the preview and what was
// painted over it, such as the selection's outline. Each is retained on the
// GPU and repainted only when it changes.
type chrome struct {
	layer
	shot preview
	over layer
}

// layer is a retained list of operations that covers the window.
type layer struct {
	widget.WidgetBase
	ops []op
}

func (l *layer) Layout(_ widget.Context, c geometry.Constraints) geometry.Size {
	size := c.Biggest()
	l.SetBounds(geometry.FromPointSize(geometry.Point{}, size))
	return size
}

// Event ignores events: Studio hit tests its own buttons.
func (*layer) Event(widget.Context, event.Event) bool { return false }

func (l *layer) Draw(_ widget.Context, canvas widget.Canvas) { replay(canvas, l.ops) }

// set replaces the operations and reports whether they differ.
func (l *layer) set(ops []op) bool {
	if slices.Equal(l.ops, ops) {
		return false
	}
	l.ops = append(l.ops[:0], ops...)
	return true
}

func newChrome() *chrome {
	c := &chrome{}
	for _, w := range []interface {
		SetVisible(bool)
		SetEnabled(bool)
		SetRepaintBoundary(bool)
	}{&c.layer, &c.shot, &c.over} {
		w.SetVisible(true)
		w.SetEnabled(true)
		w.SetRepaintBoundary(true)
	}
	return c
}

func (c *chrome) Children() []widget.Widget { return []widget.Widget{&c.shot, &c.over} }

func (c *chrome) Layout(ctx widget.Context, cs geometry.Constraints) geometry.Size {
	c.over.Layout(ctx, cs)
	return c.layer.Layout(ctx, cs)
}

func (c *chrome) Draw(ctx widget.Context, canvas widget.Canvas) {
	c.layer.Draw(ctx, canvas)
	for _, w := range c.Children() {
		widget.DrawChild(w, ctx, canvas)
	}
}

// split returns the operations before the screen preview, the preview and
// the ones after it. A paint draws at most one image.
func split(ops []op) (under []op, shot op, over []op) {
	i := slices.IndexFunc(ops, func(o op) bool { return o.img != nil })
	if i < 0 {
		return ops, op{}, nil
	}
	return ops[:i], ops[i], ops[i+1:]
}
