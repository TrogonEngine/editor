package studio

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/gogpu/gg"
	"github.com/gogpu/gpucontext"
	"github.com/gogpu/ui/app"
	"github.com/gogpu/ui/event"
	"github.com/gogpu/ui/geometry"
	"github.com/gogpu/ui/primitives"
	"github.com/gogpu/ui/render"
	"github.com/gogpu/ui/screen"
	"github.com/gogpu/ui/screen/designer"
	"github.com/gogpu/ui/theme/material3"
	"github.com/gogpu/ui/widget"
	"github.com/trogonengine/core"
	"github.com/trogonengine/core/contracts/platform"
	"github.com/trogonengine/editor/document"
	"github.com/trogonengine/editor/screens"
	"github.com/trogonengine/editor/uiscreen"
)

// The screen view (U) of a screen of package ui/screen: the layout of any
// program. Package ui/screen/designer has the whole editor as a widget, and
// this file gives it a place in Studio's window, its input and the project
// journal. F5 shows the screen itself, with working controls.
type design struct {
	s      *uiscreen.Session
	on     bool
	editor *surface
	live   *surface // the running screen, during Play

	button bool // the left button is down
	mods   event.Modifiers
	held   platform.Key // repeats after a while
	repeat time.Time
	edited time.Time // when the last input came, for the journal
}

// surface is a tree of widgets in a part of Studio's window.
type surface struct {
	app   *app.App
	size  image.Point     // what the widgets have for a window
	at    image.Rectangle // where that is in Studio, in its points
	dirty atomic.Bool
}

// Size, ScaleFactor and RequestRedraw make a surface the window of its app.
func (s *surface) Size() (width, height int) { return s.size.X, s.size.Y }

// ScaleFactor is how much of its size a surface has in Studio.
func (s *surface) ScaleFactor() float64 {
	if s.size.X == 0 || s.at.Empty() {
		return 1
	}
	return float64(s.at.Dx()) / float64(s.size.X)
}

// RequestRedraw may come from any goroutine.
func (s *surface) RequestRedraw() { s.dirty.Store(true) }

func newSurface(root widget.Widget, pp gpucontext.PlatformProvider, look *material3.Theme) *surface {
	s := &surface{}
	s.app = app.New(app.WithWindowProvider(s), app.WithPlatformProvider(pp), app.WithTheme(look.AsTheme()))
	s.app.SetRoot(root)
	s.dirty.Store(true)
	return s
}

// draw paints the widgets into Studio's layer.
func (s *surface) draw(layer *image.RGBA) {
	s.dirty.Store(false)
	w := s.app.Window()
	w.Frame()
	dc := gg.NewContext(s.size.X, s.size.Y, gg.WithDeviceScale(s.ScaleFactor()))
	canvas := render.NewCanvas(dc, s.size.X, s.size.Y)
	canvas.Clear(w.ThemeBackground())
	w.DrawTo(canvas)
	_ = dc.FlushGPU() // without a GPU there is nothing to wait for
	draw.Draw(layer, s.at, dc.Image(), image.Point{}, draw.Src)
	_ = dc.Close()
}

// point converts a point of Studio to one of the widgets.
func (s *surface) point(pt image.Point) geometry.Point {
	k := float32(s.ScaleFactor())
	return geometry.Pt(float32(pt.X-s.at.Min.X)/k, float32(pt.Y-s.at.Min.Y)/k)
}

// host gives widgets the clipboard and the cursor of Studio's window.
type host struct {
	gpucontext.NullPlatformProvider
	e *studio
}

func (h host) ClipboardRead() (string, error) {
	if h.e.win == nil {
		return "", nil
	}
	return h.e.win.ClipboardRead()
}

func (h host) ClipboardWrite(text string) error {
	if h.e.win == nil {
		return nil
	}
	return h.e.win.ClipboardWrite(text)
}

func (h host) SetCursor(c gpucontext.CursorShape) {
	if h.e.win == nil {
		return
	}
	if w, ok := h.e.win.Host().(interface{ SetCursor(gpucontext.CursorShape) }); ok {
		w.SetCursor(c)
	}
}

// studioTheme has Studio's colors.
func studioTheme() *material3.Theme {
	t := material3.NewDark(widget.Hex(cyan))
	c := &t.Colors
	c.Primary, c.OnPrimary = widget.Hex(cyan), widget.Hex(ink)
	c.Background, c.Surface, c.SurfaceVariant = widget.Hex(ink), widget.Hex(rail), widget.Hex(field)
	c.SurfaceContainer, c.SurfaceContainerHigh, c.SurfaceContainerHighest = widget.Hex(field), widget.Hex(field), widget.Hex(line)
	c.OnBackground, c.OnSurface, c.OnSurfaceVariant = widget.Hex(white), widget.Hex(white), widget.Hex(muted)
	c.Outline, c.OutlineVariant = widget.Hex(line), widget.Hex(line)
	return t
}

// openDesign opens -screen in the visual editor.
func (e *studio) openDesign(a *core.App) error {
	options := screen.Options{Files: os.DirFS(filepath.Join(e.root, filepath.Dir(e.screenPath)))}
	locales, err := screens.Locales(os.DirFS(filepath.Join(e.root, screens.LocaleDir)))
	if err != nil {
		return err
	}
	if len(locales) > 0 {
		options.Data.Text = func(key string) (string, bool) { return locales[0].Localize(key), true }
	}
	e.design.s, err = uiscreen.Open(a, e.root, e.screenPath, options, document.Recovery{Replay: e.recover})
	return err
}

// shown is the part of the view that takes input.
func (d *design) shown() *surface {
	if d.live != nil {
		return d.live
	}
	return d.editor
}

// openDesigner enters the view.
func (e *studio) openDesigner() {
	d := &e.design
	d.on, e.drag = true, nil
	if d.editor == nil {
		t := studioTheme()
		w := designer.New(d.s.Editor, designer.Style{Look: screen.MaterialLook(t)}, nil)
		w.Canvas().OnSave = func() { e.saveDesign() }
		w.Watch(500 * time.Millisecond)
		d.editor = newSurface(w, host{e: e}, t)
	}
	e.status = "Screen    /    " + d.s.Path()
}

// playDesign shows the screen with working controls, or stops it.
func (e *studio) playDesign() error {
	d := &e.design
	if d.live != nil {
		d.live.app.Window().Close()
		d.live = nil
		d.editor.RequestRedraw()
		e.status = "Stopped"
		return nil
	}
	o := d.s.Options()
	if err := d.s.Err(); err != nil {
		return fmt.Errorf("fix the screen before Play: %w", err)
	}
	// A view of its own: what happens in it does not change the editor's.
	v, err := screen.Build(d.s.Name(), d.s.File(), o)
	if err != nil {
		return err
	}
	size := d.s.Size()
	d.live = newSurface(primitives.Stack(v.Root).Width(size.Width).Height(size.Height), host{e: e}, material3.NewDark(widget.Hex(0x6750A4)))
	e.status = "Playing the screen    /    Its controls work, without the program behind it"
	return nil
}

// saveDesign writes the file.
func (e *studio) saveDesign() {
	d := &e.design
	e.status = "Saved    /    " + d.s.Path()
	if err := d.s.Save(); err != nil {
		e.status = err.Error()
	}
	e.redraw()
}

// designKey runs Studio's own keys and reports whether key is one.
func (e *studio) designKey(key platform.Key, ctrl bool) bool {
	d := &e.design
	var err error
	switch {
	case key == keyPlay, key == platform.KeyEscape && d.live != nil:
		err = e.playDesign()
	case key == keyCanvas && !ctrl && !d.shown().app.Window().TextInputFocused():
		if d.live != nil {
			err = errors.New("stop Play before leaving the screen")
			break
		}
		err = d.s.Record()
		d.on, d.held = false, 0
		e.status = "3D view"
	case d.live != nil:
		return false
	case ctrl && key == platform.KeyS:
		e.save()
		e.saveDesign()
		return true
	case ctrl && key == platform.KeyZ:
		d.s.Undo()
	case ctrl && key == platform.KeyY:
		d.s.Redo()
	default:
		return false
	}
	if err != nil {
		e.status = err.Error()
	}
	e.redraw()
	return true
}

// designInput gives input to the view. The pointer is at x, y in physical
// pixels.
func (e *studio) designInput(ev core.InputEvent, x, y float32) {
	if pt, _, ok := e.logicalAt(x, y); ok {
		e.designEvent(ev, pt)
	}
}

func (e *studio) designEvent(ev core.InputEvent, pt image.Point) {
	d := &e.design
	s := d.shown()
	d.edited = time.Now()
	p := s.point(pt)
	mouse := func(kind event.MouseEventType, button event.Button, buttons event.ButtonState) {
		s.app.HandleEvent(event.NewMouseEvent(kind, button, buttons, p, p, d.mods))
	}
	switch {
	case ev.Kind == core.InputReset || ev.Kind == core.InputFocus && ev.X == 0:
		d.mods, d.held = 0, 0
		if d.button {
			d.button = false
			mouse(event.MouseRelease, event.ButtonLeft, 0)
		}
	case ev.Kind == core.InputPointer && d.button:
		mouse(event.MouseMove, event.ButtonNone, event.ButtonStateLeft)
	case ev.Kind == core.InputPointer:
		mouse(event.MouseMove, event.ButtonNone, 0)
	case ev.Kind == core.InputScroll && pt.In(s.at):
		s.app.HandleEvent(event.NewWheelEvent(geometry.Pt(ev.X, ev.Y), p, p, d.mods))
	case ev.Kind == core.InputText:
		s.app.HandleEvent(event.NewKeyEvent(event.KeyPress, event.KeyUnknown, rune(ev.X), event.ModNone))
	case ev.Device == core.DeviceMouse && ev.Code == platform.MouseLeft && ev.Kind == core.InputPress:
		if !pt.In(s.at) {
			e.hit(pt, e.layer.Rect.Size(), d.mods.IsCtrl()) // Studio's own buttons
			return
		}
		d.button = true
		mouse(event.MousePress, event.ButtonLeft, event.ButtonStateLeft)
	case ev.Device == core.DeviceMouse && ev.Code == platform.MouseLeft && ev.Kind == core.InputRelease && d.button:
		d.button = false
		mouse(event.MouseRelease, event.ButtonLeft, 0)
	case ev.Device == core.DeviceKeyboard && ev.Kind == core.InputPress:
		if m := modifiers[ev.Code]; m != 0 {
			d.mods |= m
		} else if !e.designKey(ev.Code, d.mods.IsCtrl()) {
			d.held, d.repeat = ev.Code, d.edited.Add(400*time.Millisecond)
			d.press(event.KeyPress, ev.Code)
		}
	case ev.Device == core.DeviceKeyboard && ev.Kind == core.InputRelease:
		d.mods &^= modifiers[ev.Code]
		if ev.Code == d.held {
			d.held = 0
		}
		d.press(event.KeyRelease, ev.Code)
	}
	s.RequestRedraw()
}

func (d *design) press(kind event.KeyEventType, key platform.Key) {
	if k := designKeys[key]; k != event.KeyUnknown {
		d.shown().app.HandleEvent(event.NewKeyEvent(kind, k, 0, d.mods))
	}
}

// journalAfter is how long the input has to rest before its changes are one
// record in the journal.
const journalAfter = 300 * time.Millisecond

// stepDesign runs between frames: it repeats a held key, journals changes
// and draws what has changed.
func (e *studio) stepDesign(now time.Time) {
	d := &e.design
	if !d.on {
		return
	}
	if d.held != 0 && now.After(d.repeat) {
		d.repeat, d.edited = now.Add(35*time.Millisecond), now
		d.press(event.KeyRepeat, d.held)
	}
	if !d.button && now.Sub(d.edited) > journalAfter {
		if err := d.s.Record(); err != nil {
			e.status = err.Error()
			e.redraw()
		}
	}
	if title := e.designTitle(); e.layer != nil && title != e.titled {
		e.layer = nil // a change that is not saved has a star
	}
	if s := d.shown(); e.layer != nil && s.dirty.Load() {
		s.draw(e.layer)
		e.changed, e.upload = e.changed.Union(s.at), true
	}
}

func (e *studio) designTitle() string {
	title := filepath.Base(e.design.s.Path())
	if e.design.s.Dirty() {
		title = "*  " + title
	}
	return title
}

// paintDesign draws the view between Studio's bars.
func (e *studio) paintDesign(p painter, size image.Point) {
	d := &e.design
	area := image.Rect(0, 57, size.X, size.Y-56)
	p.fill(area, 0x05080c)
	s := d.shown()
	s.size, s.at = area.Size(), area
	if d.live != nil {
		want := d.s.Size()
		k := min(1, float32(area.Dx())/want.Width, float32(area.Dy())/want.Height)
		s.size = image.Pt(int(want.Width), int(want.Height))
		fit := image.Pt(int(want.Width*k), int(want.Height*k))
		s.at = image.Rectangle{Max: fit}.Add(area.Min).Add(area.Size().Sub(fit).Div(2))
	}
	s.draw(e.layer)
}

var modifiers = map[platform.Key]event.Modifiers{
	platform.KeyLeftControl: event.ModCtrl, platform.KeyRightControl: event.ModCtrl, platform.KeyLeftShift: event.ModShift, platform.KeyRightShift: event.ModShift,
	platform.KeyLeftAlt: event.ModAlt, platform.KeyRightAlt: event.ModAlt, platform.KeyLeftSuper: event.ModSuper, platform.KeyRightSuper: event.ModSuper,
}

// designKeys are the keys that mean something to widgets. Characters come as
// text.
var designKeys = func() map[platform.Key]event.Key {
	m := map[platform.Key]event.Key{
		platform.KeyEnter: event.KeyEnter, platform.KeyNumpadEnter: event.KeyNumpadEnter, platform.KeyEscape: event.KeyEscape,
		platform.KeyBackspace: event.KeyBackspace, platform.KeyDelete: event.KeyDelete, platform.KeyTab: event.KeyTab, platform.KeySpace: event.KeySpace,
		platform.KeyLeft: event.KeyLeft, platform.KeyRight: event.KeyRight, platform.KeyUp: event.KeyUp, platform.KeyDown: event.KeyDown,
		platform.KeyHome: event.KeyHome, platform.KeyEnd: event.KeyEnd, platform.KeyPageUp: event.KeyPageUp, platform.KeyPageDown: event.KeyPageDown,
	}
	for i := range platform.KeyZ - platform.KeyA + 1 {
		m[platform.KeyA+i] = event.KeyA + event.Key(i)
	}
	return m
}()
