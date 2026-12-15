package studio

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/trogonengine/core"
	"github.com/trogonengine/core/contracts/platform"
	"github.com/trogonengine/editor/document"
	"github.com/trogonengine/editor/screens"
	"github.com/trogonengine/editor/uiscreen"
	"github.com/trogonengine/gameui"
	"github.com/trogonengine/gameui/paint"
)

// The screen view (U) edits a Game UI screen (package screens) on a live
// canvas: the screen laid out by gameui and painted by gameui/paint at
// the chosen aspect, locale and text size, with the sample values of its
// fields. Every edit is one undo step in the screen's journal.
const keyCanvas = platform.KeyU

// uiGrid is the snap of a canvas drag and the step of an arrow key or an
// offset's -/+, in logical units.
const uiGrid = 4

type canvas struct {
	ed       *screens.Editor
	on       bool
	selected string // authored widget ID
	aspect   int    // into screens.Aspects
	lang     int    // into locales
	scale    int    // into screens.TextScales
	locales  []screens.Locale
	report   screens.Report
	checked  uint64 // the revision report is for, plus one
	play     *screenPlay
	entry    *entry
	drag     *widgetDrag
	frame    *gameui.Frame   // as last painted, in canvas pixels
	at       image.Rectangle // where the canvas was painted
	problem  string          // why the canvas could not be painted
}

// entry is a text property being typed. The first character replaces
// the old value; Enter applies it as one edit and Esc cancels.
type entry struct {
	label  string
	text   string
	fresh  bool
	commit func(string) error
}

// widgetDrag moves or resizes a widget on the canvas. Until release only
// the canvas shows it; release is one edit.
type widgetDrag struct {
	id     string
	resize bool
	from   image.Point // pointer when picked
	dx, dy float64     // snapped logical delta
	scale  float64     // canvas pixels per logical unit
}

// screenPlay runs a copy of the screen: edits change only the copy and
// Stop discards it. Arrows move focus and Enter activates through a
// gameui.Router, as in a game.
type screenPlay struct {
	doc    *screens.Doc
	router *gameui.Router
	keys   gameui.Keymap
	event  gameui.Event
}

// openScreen opens -screen, in the visual editor unless it is a Game UI
// screen, and the project's catalogues.
func (e *studio) openScreen(a *core.App) error {
	if e.screenPath == "" {
		return nil
	}
	if is, err := uiscreen.Is(e.root, e.screenPath); err != nil {
		return err
	} else if is {
		if err := e.openDesign(a); err != nil {
			return fmt.Errorf("%s: %w", e.screenPath, err)
		}
		return nil
	}
	ed, err := screens.Open(a, e.root, e.screenPath, document.Recovery{Replay: e.recover})
	if err != nil {
		return fmt.Errorf("%s: %w", e.screenPath, err)
	}
	e.ui.ed = ed
	e.ui.selected = ed.Doc().Root.ID
	e.ui.locales, err = screens.Locales(os.DirFS(filepath.Join(e.root, screens.LocaleDir)))
	return err
}

// doc is the screen on the canvas: the Play copy during Play.
func (c *canvas) doc() *screens.Doc {
	if c.play != nil {
		return c.play.doc
	}
	return c.ed.Doc()
}

func (c *canvas) locale() screens.Locale {
	if len(c.locales) == 0 {
		return screens.Locale{Name: "en"}
	}
	return c.locales[c.lang%len(c.locales)]
}

// check recompiles and checks the authored screen after each change.
func (c *canvas) check() screens.Report {
	if rev := c.ed.Revision() + 1; rev != c.checked {
		c.report, c.checked = screens.Check(c.ed.Doc(), c.locales), rev
	}
	return c.report
}

// edit changes the screen as one undo step, or only the Play copy.
func (e *studio) screenEdit(label string, change func(*screens.Doc) error) error {
	if p := e.ui.play; p != nil {
		d := p.doc.Clone()
		if err := change(d); err != nil {
			return err
		}
		p.doc = d
		return p.relayout(e.ui.aspect, e.ui.locale())
	}
	return e.ui.ed.Edit(label, change)
}

func (p *screenPlay) relayout(aspect int, loc screens.Locale) error {
	a := screens.Aspects[aspect]
	f, err := p.doc.Layout(p.doc.Viewport(a.Width, a.Height), loc)
	if err != nil {
		return err
	}
	return p.router.SetFrame("screen", f)
}

// toggleScreen starts Play on a copy of the screen, or stops it. A screen
// that does not compile does not play.
func (e *studio) toggleScreen() error {
	c := &e.ui
	if c.play != nil {
		c.play = nil
		e.status = "Stopped    /    Play changes discarded"
		return nil
	}
	if r := c.check(); r.Err != nil {
		return fmt.Errorf("fix the screen before Play: %w", r.Err)
	}
	p := &screenPlay{doc: c.ed.Doc().Clone(), router: gameui.NewRouter(gameui.Options{ReducedMotion: true}), keys: gameui.DefaultKeymap()}
	a := screens.Aspects[c.aspect]
	f, err := p.doc.Layout(p.doc.Viewport(a.Width, a.Height), c.locale())
	if err != nil {
		return err
	}
	if err := p.router.Define(gameui.Layer{Name: "screen", Modal: true}, f); err != nil {
		return err
	}
	if err := p.router.Push("screen"); err != nil {
		return err
	}
	c.play, c.drag, c.entry = p, nil, nil
	e.status = "Playing a copy    /    Arrows move focus, Enter activates    /    Changes are temporary"
	return nil
}

// press sends one key to the running screen like a game does.
func (p *screenPlay) press(code string) string {
	control := gameui.Control{Device: gameui.Keyboard, Code: code}
	res := p.router.Handle(p.keys.Input(control, gameui.Press))
	p.router.Handle(p.keys.Input(control, gameui.Release))
	p.router.Advance(16 * time.Millisecond)
	if res.Event.Action != "" {
		p.event = res.Event
		return fmt.Sprintf("Playing a copy    /    %s from %s", res.Event.Action, res.Event.Source)
	}
	return "Playing a copy    /    Focus " + string(p.router.Focused())
}

var playKeys = map[platform.Key]string{platform.KeyUp: "ArrowUp", platform.KeyDown: "ArrowDown",
	platform.KeyLeft: "ArrowLeft", platform.KeyRight: "ArrowRight", platform.KeyEnter: "Enter", platform.KeySpace: "Space"}

var addKeys = map[platform.Key]screens.Kind{platform.KeyN: screens.Panel, platform.KeyL: screens.Label,
	platform.KeyB: screens.Button, platform.KeyM: screens.Meter, platform.KeyG: screens.GridKind}

// screenKey handles a key in the screen view.
func (e *studio) screenKey(key platform.Key, ctrl bool) {
	c := &e.ui
	if c.entry != nil {
		e.entryKey(key)
		return
	}
	if c.drag != nil {
		// Any key ends a drag without an edit.
		c.drag = nil
		e.status = "Move cancelled"
		if key == platform.KeyEscape {
			return
		}
	}
	var err error
	switch {
	case key == keyPlay || key == platform.KeyEscape && c.play != nil:
		err = e.toggleScreen()
	case key == keyCanvas:
		if c.play != nil {
			err = errors.New("stop Play before leaving the screen")
			break
		}
		c.on = false
		e.status = "3D view"
	case ctrl && c.play != nil:
		err = errors.New("stop Play before editing the document")
	case c.play != nil && playKeys[key] != "":
		e.status = c.play.press(playKeys[key])
	case ctrl && key == platform.KeyS:
		e.save()
		if err = c.ed.Save(); err == nil && e.conflict == nil {
			e.status = "Saved    /    " + c.ed.Path()
		}
	case ctrl && (key == platform.KeyZ || key == platform.KeyY):
		e.status = "Undo    /    " + c.ed.Path()
		if key == platform.KeyY {
			err, e.status = c.ed.Redo(), "Redo    /    "+c.ed.Path()
		} else {
			err = c.ed.Undo()
		}
		if w, _ := c.ed.Doc().Find(c.selected); w == nil {
			c.selected = c.ed.Doc().Root.ID
		}
	case ctrl && key == platform.KeyF:
		e.typeInto("New field    /    name=sample, or name[]=a,b,c for a list", "", func(v string) error {
			var name string
			err := e.screenEdit("Set field", func(d *screens.Doc) (err error) { name, err = d.SetField(v); return err })
			e.status = "Field    /    " + name
			return err
		})
	case ctrl && addKeys[key] != 0 || ctrl && key == platform.KeyN:
		err = e.addWidget(addKeys[key])
	case ctrl:
	case key == platform.KeyA:
		c.aspect = (c.aspect + 1) % len(screens.Aspects)
		err = e.relayoutPlay()
	case key == platform.KeyL:
		c.lang = (c.lang + 1) % max(1, len(c.locales))
		err = e.relayoutPlay()
	case key == platform.KeyT:
		c.scale = (c.scale + 1) % len(screens.TextScales)
	case key == platform.KeyTab:
		var ids []string
		c.doc().Walk(func(w *screens.Widget, _ int) { ids = append(ids, w.ID) })
		c.selected = ids[(slices.Index(ids, c.selected)+1)%len(ids)]
	case key == platform.KeyDelete:
		id := c.selected
		_, parent := c.doc().Find(id)
		err = e.screenEdit("Delete "+id, func(d *screens.Doc) error { return d.Delete(id) })
		if err == nil {
			c.selected = parent.ID
			e.status = "Deleted    /    " + id
		}
	default:
		for _, m := range []struct {
			key    platform.Key
			dx, dy float64
		}{{platform.KeyLeft, -uiGrid, 0}, {platform.KeyRight, uiGrid, 0}, {platform.KeyUp, 0, -uiGrid}, {platform.KeyDown, 0, uiGrid}} {
			if key == m.key {
				err = e.moveWidget(c.selected, m.dx, m.dy)
			}
		}
	}
	if err != nil {
		e.status = err.Error()
	}
}

func (e *studio) relayoutPlay() error {
	if p := e.ui.play; p != nil {
		return p.relayout(e.ui.aspect, e.ui.locale())
	}
	return nil
}

// addWidget adds a widget of kind to the selected widget, or to its
// parent when the selection is a grid, and selects it.
func (e *studio) addWidget(k screens.Kind) error {
	c := &e.ui
	parent := c.selected
	if w, p := c.doc().Find(parent); w != nil && w.Grid != nil && p != nil {
		parent = p.ID
	}
	var id string
	err := e.screenEdit("Add "+k.String(), func(d *screens.Doc) (err error) { id, err = d.Add(parent, k); return err })
	if err == nil {
		c.selected = id
		e.status = "Added " + k.String() + "    /    " + id + " in " + parent
	}
	return err
}

func (e *studio) moveWidget(id string, dx, dy float64) error {
	err := e.screenEdit("Move "+id, func(d *screens.Doc) error { return d.Move(id, dx, dy) })
	if err == nil {
		e.status = fmt.Sprintf("Moved %s    /    %+g, %+g", id, dx, dy)
	}
	return err
}

// typeInto starts a text entry.
func (e *studio) typeInto(label, value string, commit func(string) error) {
	e.ui.entry = &entry{label: label, text: value, fresh: true, commit: commit}
	e.status = label + "    /    Enter applies, Esc cancels"
}

// typeRune adds committed text to the entry.
func (e *studio) typeRune(r rune) {
	en := e.ui.entry
	if en == nil || r < ' ' {
		return
	}
	if en.fresh {
		en.text, en.fresh = "", false
	}
	en.text += string(r)
	e.redraw()
}

func (e *studio) entryKey(key platform.Key) {
	en := e.ui.entry
	switch key {
	case platform.KeyEscape:
		e.ui.entry = nil
		e.status = "Not changed"
	case platform.KeyBackspace:
		if en.fresh {
			en.text, en.fresh = "", false
		} else if en.text != "" {
			_, size := lastRune(en.text)
			en.text = en.text[:len(en.text)-size]
		}
	case platform.KeyEnter:
		e.ui.entry = nil
		if err := en.commit(en.text); err != nil {
			e.status = err.Error()
		}
	}
}

func lastRune(s string) (rune, int) {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i]&0xc0 != 0x80 {
			return []rune(s[i:])[0], len(s) - i
		}
	}
	return 0, 0
}

// canvasRect is where the screen is painted: the largest rectangle of the
// current aspect that fits the viewport, below its caption line.
func (e *studio) canvasRect(size image.Point) image.Rectangle {
	vp := e.viewRect(size).Inset(16)
	vp.Min.Y += 26
	a := screens.Aspects[e.ui.aspect]
	w := vp.Dx()
	h := int(math.Round(float64(w) * a.Height / a.Width))
	if h > vp.Dy() {
		h = vp.Dy()
		w = int(math.Round(float64(h) * a.Width / a.Height))
	}
	x, y := vp.Min.X+(vp.Dx()-w)/2, vp.Min.Y+(vp.Dy()-h)/2
	return image.Rect(x, y, x+w, y+h)
}

// pixels converts canvas coordinates to overlay pixels.
func (c *canvas) pixels(r gameui.Rect) image.Rectangle {
	return image.Rect(int(math.Round(r.Left)), int(math.Round(r.Top)), int(math.Round(r.Right)), int(math.Round(r.Bottom))).Add(c.at.Min)
}

// handle is the resize grip of a widget: its bottom right corner.
func handle(r image.Rectangle) image.Rectangle {
	return image.Rect(r.Max.X-8, r.Max.Y-8, r.Max.X+2, r.Max.Y+2)
}

// pickWidget selects the topmost widget under pt and starts a drag; on
// the selected widget's grip it starts a resize.
func (e *studio) pickWidget(pt image.Point) bool {
	c := &e.ui
	if c.frame == nil || !pt.In(c.at.Inset(-4)) {
		return false
	}
	scale := c.frame.Viewport().Scale
	if item, ok := c.frame.Lookup(gameui.ID(c.selected)); ok && pt.In(handle(c.pixels(item.Bounds))) {
		c.drag = &widgetDrag{id: c.selected, resize: true, from: pt, scale: scale}
		return true
	}
	var items []gameui.Item
	for item := range c.frame.Items() {
		items = append(items, item)
	}
	for _, item := range slices.Backward(items) {
		if pt.In(c.pixels(item.Clip)) {
			c.selected = screens.Owner(item.ID)
			c.drag = &widgetDrag{id: c.selected, from: pt, scale: scale}
			e.status = "Selected    /    " + c.selected
			return true
		}
	}
	return false
}

func snapUI(v float64) float64 { return math.Round(v/uiGrid) * uiGrid }

// dragWidget previews the drag with the pointer at pt.
func (e *studio) dragWidget(pt image.Point) {
	d := e.ui.drag
	dx, dy := snapUI(float64(pt.X-d.from.X)/d.scale), snapUI(float64(pt.Y-d.from.Y)/d.scale)
	if dx == d.dx && dy == d.dy {
		return
	}
	d.dx, d.dy = dx, dy
	what := "Moving"
	if d.resize {
		what = "Resizing"
	}
	e.status = fmt.Sprintf("%s %s    /    %+g, %+g    /    Snap %d    /    Esc cancels", what, d.id, dx, dy, uiGrid)
	e.redraw()
}

// releaseWidget ends the drag with one edit, or none if nothing moved.
func (e *studio) releaseWidget() {
	d := e.ui.drag
	e.ui.drag = nil
	if d.dx == 0 && d.dy == 0 {
		e.redraw()
		return
	}
	var err error
	if d.resize {
		err = e.screenEdit("Resize "+d.id, func(doc *screens.Doc) error { return doc.Resize(d.id, d.dx, d.dy) })
		e.status = fmt.Sprintf("Resized %s    /    %+g, %+g", d.id, d.dx, d.dy)
	} else {
		err = e.moveWidget(d.id, d.dx, d.dy)
	}
	if err != nil {
		e.status = err.Error()
	}
	e.redraw()
}

// shown is the screen as the canvas draws it, with a drag applied.
func (c *canvas) shown() *screens.Doc {
	d := c.doc()
	if c.drag == nil {
		return d
	}
	d = d.Clone()
	if c.drag.resize {
		_ = d.Resize(c.drag.id, c.drag.dx, c.drag.dy)
	} else {
		_ = d.Move(c.drag.id, c.drag.dx, c.drag.dy)
	}
	return d
}

// uiRow is one line of the screen inspector: a text property that a click
// lets you type, or a number with -/+ (each one undo step).
type uiRow struct {
	name, value string
	prop        screens.Property
	step        func(d *screens.Doc, dir int) error
}

func (c *canvas) rows(w *screens.Widget) []uiRow {
	id := w.ID
	anchors := "custom"
	if i := screens.PresetOf(w.Anchors); i >= 0 {
		anchors = screens.Presets[i].Name
	}
	rows := []uiRow{{name: "anchors", value: anchors, step: func(d *screens.Doc, dir int) error {
		x, _ := d.Find(id)
		i := screens.PresetOf(x.Anchors)
		if i < 0 && dir < 0 {
			i = 0
		}
		i = (i + dir + len(screens.Presets)) % len(screens.Presets)
		return d.SetAnchors(id, screens.Presets[i].Anchors)
	}}}
	for edge, name := range []string{"left", "top", "right", "bottom"} {
		rows = append(rows, uiRow{name: name, value: fmt.Sprintf("%g", w.Offsets[edge]), step: func(d *screens.Doc, dir int) error {
			x, _ := d.Find(id)
			return d.SetOffset(id, edge, x.Offsets[edge]+float64(dir*uiGrid*2))
		}})
	}
	props := []screens.Property{screens.PropID, screens.PropText, screens.PropBinding, screens.PropStyle, screens.PropAction, screens.PropMeter}
	if w.Grid != nil {
		props = append(props, screens.PropItems)
	}
	for _, p := range props {
		rows = append(rows, uiRow{name: string(p), value: w.Get(p), prop: p})
	}
	if g := w.Grid; g != nil {
		for i, name := range []string{"cols", "rows", "gap"} {
			value := []float64{float64(g.Cols), float64(g.Rows), g.Gap}[i]
			rows = append(rows, uiRow{name: name, value: fmt.Sprintf("%g", value), step: func(d *screens.Doc, dir int) error {
				x, _ := d.Find(id)
				cols, rows, gap := x.Grid.Cols, x.Grid.Rows, x.Grid.Gap
				switch i {
				case 0:
					cols += dir
				case 1:
					rows += dir
				default:
					gap += float64(dir * uiGrid)
				}
				return d.SetGrid(id, cols, rows, gap)
			}})
		}
	}
	return rows
}

// paintScreen draws the screen view: widgets on the left, the canvas,
// the screen panel (fields and checks) and the widget inspector.
func (e *studio) paintScreen(p painter, size image.Point) {
	c := &e.ui
	w, h := size.X, size.Y
	report := c.check()
	doc := c.doc()

	// Widgets.
	var ids []string
	var depths []int
	doc.Walk(func(x *screens.Widget, depth int) { ids, depths = append(ids, x.ID), append(depths, depth) })
	if found, _ := doc.Find(c.selected); found == nil {
		c.selected = doc.Root.ID
	}
	p.fill(image.Rect(0, 57, 221, h-56), rail)
	p.heading(6, 77, fmt.Sprintf("WIDGETS    /    %d", len(ids)))
	nrows := max(1, (h-56-112-212)/30)
	sel := max(0, slices.Index(ids, c.selected))
	start := sel / nrows * nrows
	bad := map[string]bool{}
	for _, pr := range report.Problems {
		bad[screens.Owner(pr.Widget)] = true
	}
	for i := start; i < min(len(ids), start+nrows); i++ {
		y := 112 + 30*(i-start)
		r := image.Rect(10, y, 211, y+28)
		fg, bg := uint32(white), uint32(rail)
		if bad[ids[i]] {
			fg = 0xff6b6b
		}
		if ids[i] == c.selected {
			fg, bg = cyan, 0x14393e
			p.fill(image.Rect(7, y, 10, y+28), cyan)
		}
		p.text(r, strings.Repeat("   ", depths[i])+ids[i], 13, fg, bg, ids[i] == c.selected)
		id := ids[i]
		e.buttons = append(e.buttons, button{bounds: r, field: "widget/" + id, do: func() {
			c.selected = id
			e.status = "Selected    /    " + id
		}})
	}
	if c.play == nil {
		for i, b := range []struct {
			label string
			key   platform.Key
		}{{"+  Panel       Ctrl+N", platform.KeyN}, {"+  Label        Ctrl+L", platform.KeyL}, {"+  Button     Ctrl+B", platform.KeyB},
			{"+  Meter       Ctrl+M", platform.KeyM}, {"+  Grid          Ctrl+G", platform.KeyG}} {
			p.button(13, h-98-38*(4-i), 194, b.label, b.key, true, cyan, field)
		}
	}

	// Canvas.
	vp := e.viewRect(size)
	p.fill(vp, 0x0e151d)
	c.at = e.canvasRect(size)
	a := screens.Aspects[c.aspect]
	caption := fmt.Sprintf("%s    %s    Text %g×    /    A aspect   L locale   T text size", a.Name, c.locale().Name, screens.TextScales[c.scale])
	p.text(image.Rect(vp.Min.X+16, vp.Min.Y+8, vp.Max.X-16, vp.Min.Y+34), caption, 12, muted, 0x0e151d, false)
	in := paint.Input{}
	if c.play != nil {
		in.Focused = c.play.router.Focused()
	}
	img, frame, err := screens.Render(c.shown(), screens.Preview{Width: c.at.Dx(), Height: c.at.Dy(), Locale: c.locale(), TextScale: screens.TextScales[c.scale], Input: in})
	c.frame, c.problem = frame, ""
	p.fill(c.at, 0x05080c)
	if err != nil {
		c.problem = err.Error()
		p.text(image.Rect(c.at.Min.X+12, c.at.Min.Y+12, c.at.Max.X-12, c.at.Min.Y+40), "Not laid out    /    "+err.Error(), 12, orange, 0x05080c, true)
	} else {
		draw.Draw(e.layer, c.at, img, image.Point{}, draw.Over)
		clipped := func(r image.Rectangle, col uint32) { p.fill(r.Intersect(vp), col) }
		safe := frame.ParentClip(gameui.ID(doc.Root.ID))
		outline(clipped, c.pixels(safe), 0x14757f, 1)
		for item := range frame.Items() {
			if bad[screens.Owner(item.ID)] && screens.Owner(item.ID) == string(item.ID) {
				outline(clipped, c.pixels(item.Bounds), 0xff6b6b, 1)
			}
		}
		if item, ok := frame.Lookup(gameui.ID(c.selected)); ok {
			r := c.pixels(item.Bounds)
			outline(clipped, r, cyan, 2)
			if c.play == nil {
				clipped(handle(r), cyan)
			}
		}
	}

	// Screen panel: fields and checks.
	x0 := vp.Max.X
	p.fill(image.Rect(x0, 57, w-233, h-56), rail)
	p.fill(image.Rect(x0, 57, x0+1, h-56), line)
	x, x1 := x0+12, w-245
	p.heading(x, 77, "SCREEN    /    "+filepath.Base(c.ed.Path()))
	p.heading(x, 104, "FIELDS    /    sample values")
	y := 132
	for _, f := range doc.Fields {
		label, spec := f.Name+"  =  "+f.Sample, f.Name+"="+f.Sample
		if f.List {
			label, spec = f.Name+"[]  =  "+strings.Join(f.Items, ", "), f.Name+"[]="+strings.Join(f.Items, ",")
		}
		r := image.Rect(x, y, x1, y+26)
		p.text(r, label, 12, white, field, false)
		e.buttons = append(e.buttons, button{bounds: r, field: "field/" + f.Name, do: func() {
			e.typeInto("Field "+f.Name, spec, func(v string) error {
				return e.screenEdit("Set field", func(d *screens.Doc) error { _, err := d.SetField(v); return err })
			})
		}})
		y += 30
	}
	if c.entry != nil && strings.HasPrefix(c.entry.label, "New field") {
		p.text(image.Rect(x, y, x1, y+26), c.entry.text+"|", 12, cyan, 0x14393e, true)
		y += 30
	}
	if c.play == nil {
		p.button(x, y, x1-x, "+  Field          Ctrl+F", platform.KeyF, true, cyan, field)
	}
	y += 52
	switch {
	case report.Err != nil:
		p.text(image.Rect(x, y, x1, y+24), "DOES NOT COMPILE    /    Play refused", 12, orange, rail, true)
		for i, l := range wrap(report.Err.Error(), 34) {
			p.text(image.Rect(x, y+26+20*i, x1, y+46+20*i), l, 11, white, rail, false)
		}
	case len(report.Problems) > 0:
		p.text(image.Rect(x, y, x1, y+24), fmt.Sprintf("CHECKS    /    %d problems", len(report.Problems)), 12, orange, rail, true)
		y += 28
		for _, pr := range report.Problems {
			if y > h-120 {
				break
			}
			r := image.Rect(x, y, x1, y+40)
			where := pr.Aspect
			if pr.Locale != "" {
				where += fmt.Sprintf("  %s  %g×", pr.Locale, pr.Scale)
			}
			p.fill(r, field)
			p.text(image.Rect(x, y, x1, y+20).Inset(1), string(pr.Widget)+"    "+pr.Kind, 12, white, field, true)
			p.text(image.Rect(x, y+20, x1, y+40).Inset(1), where, 11, muted, field, false)
			id := screens.Owner(pr.Widget)
			e.buttons = append(e.buttons, button{bounds: r, field: "problem/" + string(pr.Widget) + "/" + pr.Kind, do: func() {
				c.selected = id
				e.status = pr.String()
			}})
			y += 44
		}
	default:
		p.text(image.Rect(x, y, x1, y+24), "CHECKS PASS", 12, cyan, rail, true)
		p.text(image.Rect(x, y+26, x1, y+46), fmt.Sprintf("%d aspects × %d text sizes × %d locales", len(screens.Aspects), len(screens.TextScales), len(c.locales)), 11, muted, rail, false)
		p.text(image.Rect(x, y+46, x1, y+66), "Safe area, overflow and clipping", 11, muted, rail, false)
	}
	if c.play != nil && c.play.event.Action != "" {
		p.text(image.Rect(x, h-100, x1, h-76), fmt.Sprintf("Last event    %s    %s", c.play.event.Action, c.play.event.Source), 11, cyan, rail, false)
	}

	// Inspector.
	ix := w - 221
	p.fill(image.Rect(ix-12, 57, w, h-56), rail)
	p.heading(ix, 77, "INSPECTOR")
	sw, _ := doc.Find(c.selected)
	if sw == nil {
		return
	}
	p.text(image.Rect(ix, 104, w-12, 136), sw.ID, 16, white, rail, true)
	y = 146
	for _, r := range c.rows(sw) {
		p.text(image.Rect(ix, y, ix+66, y+26), r.name, 12, muted, rail, false)
		if r.step != nil {
			p.text(image.Rect(ix+62, y, ix+148, y+26), r.value, 12, white, rail, true)
			for i, dir := range []int{-1, 1} {
				b := image.Rect(ix+150+28*i, y, ix+176+28*i, y+26)
				p.fill(b, line)
				p.text(b.Inset(1), []string{"-", "+"}[i], 13, white, field, true)
				e.buttons = append(e.buttons, button{bounds: b, field: "screen/" + r.name, step: dir, do: func() {
					id := c.selected
					err := e.screenEdit("Set "+r.name, func(d *screens.Doc) error { return r.step(d, dir) })
					e.status = fmt.Sprintf("Set %s    /    %s", r.name, id)
					if err != nil {
						e.status = err.Error()
					}
				}})
			}
		} else {
			b := image.Rect(ix+62, y, w-12, y+26)
			value, fg, bg := r.value, uint32(white), uint32(field)
			if c.entry != nil && c.entry.label == "Set "+r.name {
				value, fg, bg = c.entry.text+"|", cyan, 0x14393e
			}
			p.fill(b, line)
			p.text(b.Inset(1), value, 12, fg, bg, false)
			e.buttons = append(e.buttons, button{bounds: b, field: "screen/" + r.name, do: func() {
				id, prop := c.selected, r.prop
				e.typeInto("Set "+r.name, r.value, func(v string) error {
					if prop == screens.PropID && v == id {
						return nil
					}
					err := e.screenEdit("Set "+string(prop), func(d *screens.Doc) error { return d.Set(id, prop, v) })
					if err == nil && prop == screens.PropID {
						c.selected = strings.TrimSpace(v)
					}
					e.status = fmt.Sprintf("Set %s    /    %s", prop, c.selected)
					return err
				})
			}})
		}
		y += 30
	}
}

// outline strokes r's edges inside it.
func outline(fill func(image.Rectangle, uint32), r image.Rectangle, c uint32, width int) {
	for _, edge := range []image.Rectangle{
		{Min: r.Min, Max: image.Pt(r.Max.X, r.Min.Y+width)}, {Min: image.Pt(r.Min.X, r.Max.Y-width), Max: r.Max},
		{Min: r.Min, Max: image.Pt(r.Min.X+width, r.Max.Y)}, {Min: image.Pt(r.Max.X-width, r.Min.Y), Max: r.Max},
	} {
		fill(edge, c)
	}
}

// wrap breaks s into lines of at most n characters at spaces.
func wrap(s string, n int) []string {
	var lines []string
	line := ""
	for word := range strings.FieldsSeq(s) {
		if line != "" && len(line)+1+len(word) > n {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	return append(lines, line)
}
