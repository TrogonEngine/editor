package studio

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trogonengine/core"
	"github.com/trogonengine/core/contracts/platform"
	"github.com/trogonengine/editor/document"
	"github.com/trogonengine/editor/screens"
	"github.com/trogonengine/gameui"
	"github.com/trogonengine/gameui/paint"
	"github.com/trogonengine/ui/style"
	theme "github.com/trogonengine/ui/style/studio"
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

	// In a row, column or grid a move is a new place among the siblings.
	flow     bool
	kind     gameui.Kind
	siblings []image.Rectangle // the others', when picked
	was, to  int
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

// openScreen opens -screen and the project's catalogues.
func (e *studio) openScreen(a *core.App) error {
	if e.screenPath == "" {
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

func (c *canvas) textScale() float64 { return screens.TextScales[c.scale] }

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
		return p.relayout(&e.ui)
	}
	return e.ui.ed.Edit(label, change)
}

func (p *screenPlay) relayout(c *canvas) error {
	a := screens.Aspects[c.aspect]
	f, err := p.doc.Layout(p.doc.Viewport(a.Width, a.Height), c.locale(), c.textScale())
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
	f, err := p.doc.Layout(p.doc.Viewport(a.Width, a.Height), c.locale(), c.textScale())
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
		err = e.relayoutPlay()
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
		e.fail(err)
	}
}

func (e *studio) relayoutPlay() error {
	if p := e.ui.play; p != nil {
		return p.relayout(&e.ui)
	}
	return nil
}

// addWidget adds a widget of kind to the selected widget, or to its
// parent when the selection is a grid or a meter, and selects it.
func (e *studio) addWidget(k screens.Kind) error {
	c := &e.ui
	parent := c.selected
	if w, p := c.doc().Find(parent); w != nil && (w.Grid != nil || w.Meter != "") && p != nil {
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

// place tells where a widget stands among its siblings.
func place(d *screens.Doc, id string) (i, of int) {
	w, p := d.Find(id)
	if p == nil {
		return 0, 1
	}
	return slices.Index(p.Children, w), len(p.Children)
}

func (e *studio) moveWidget(id string, dx, dy float64) error {
	err := e.screenEdit("Move "+id, func(d *screens.Doc) error { return d.Move(id, dx, dy) })
	if d := e.ui.doc(); err == nil && d.Flows(id) {
		i, n := place(d, id)
		e.status = fmt.Sprintf("Moved %s    /    %d of %d", id, i+1, n)
	} else if err == nil {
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
			e.fail(err)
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
	vp.Min.Y += 32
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
			if w, p := c.doc().Find(c.selected); c.doc().Flows(c.selected) {
				c.drag.flow, c.drag.kind = true, p.Layout.Kind
				if p.Layout.Wrap {
					c.drag.kind = gameui.Grid
				}
				c.drag.was = slices.Index(p.Children, w)
				c.drag.to = c.drag.was
				for _, o := range p.Children {
					if it, ok := c.frame.Lookup(gameui.ID(o.ID)); ok && o != w {
						c.drag.siblings = append(c.drag.siblings, c.pixels(it.Bounds))
					}
				}
			}
			e.status = "Selected    /    " + c.selected
			return true
		}
	}
	return false
}

// drop returns the place among the siblings that a drag to pt gives.
func (d *widgetDrag) drop(pt image.Point) int {
	n := 0
	for _, r := range d.siblings {
		mid := r.Min.Add(r.Max).Div(2)
		before := pt.Y > mid.Y
		switch d.kind {
		case gameui.Row:
			before = pt.X > mid.X
		case gameui.Grid:
			before = pt.Y >= r.Max.Y || pt.Y >= r.Min.Y && pt.X > mid.X
		}
		if before {
			n++
		}
	}
	return n
}

func snapUI(v float64) float64 { return math.Round(v/uiGrid) * uiGrid }

// dragWidget previews the drag with the pointer at pt.
func (e *studio) dragWidget(pt image.Point) {
	d := e.ui.drag
	if d.flow && !d.resize {
		if to := d.drop(pt); to != d.to {
			d.to = to
			e.status = fmt.Sprintf("Moving %s    /    %d of %d    /    Esc cancels", d.id, to+1, len(d.siblings)+1)
			e.redraw()
		}
		return
	}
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
	if d.dx == 0 && d.dy == 0 && d.to == d.was {
		e.redraw()
		return
	}
	var err error
	if d.flow && !d.resize {
		err = e.screenEdit("Move "+d.id, func(doc *screens.Doc) error { return doc.MoveTo(d.id, d.to) })
		e.status = fmt.Sprintf("Moved %s    /    %d of %d", d.id, d.to+1, len(d.siblings)+1)
	} else if d.resize {
		err = e.screenEdit("Resize "+d.id, func(doc *screens.Doc) error { return doc.Resize(d.id, d.dx, d.dy) })
		e.status = fmt.Sprintf("Resized %s    /    %+g, %+g", d.id, d.dx, d.dy)
	} else {
		err = e.moveWidget(d.id, d.dx, d.dy)
	}
	if err != nil {
		e.fail(err)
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
	} else if c.drag.flow {
		_ = d.MoveTo(c.drag.id, c.drag.to)
	} else {
		_ = d.Move(c.drag.id, c.drag.dx, c.drag.dy)
	}
	return d
}

// uiRow is one line of the screen inspector: a text property, or a number
// or choice with -/+. A click on the value lets you type it. Each change is
// one undo step.
type uiRow struct {
	section, note string // the group that starts here
	name, value   string
	spec          string // what typing starts from, when not value
	prop          screens.Property
	step          func(d *screens.Doc, dir int) error
	set           func(d *screens.Doc, v string) error
}

// cycle steps through n choices.
func cycle[T ~uint8](v T, dir, n int) T { return T((int(v) + dir + n) % n) }

// numbers reads the lengths in s.
func numbers(s string) ([]float64, error) {
	var out []float64
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' }) {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("%q is not a number", f)
		}
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil, errors.New("type a number")
	}
	return out, nil
}

// insets reads padding: one length for all sides, two for the sides and
// the top and bottom, or left, top, right and bottom.
func insets(s string) (gameui.Insets, error) {
	v, err := numbers(s)
	switch {
	case err != nil:
		return gameui.Insets{}, err
	case slices.Min(v) < 0:
		return gameui.Insets{}, errors.New("padding must be zero or more")
	case len(v) == 1:
		return gameui.Insets{Left: v[0], Top: v[0], Right: v[0], Bottom: v[0]}, nil
	case len(v) == 2:
		return gameui.Insets{Left: v[0], Top: v[1], Right: v[0], Bottom: v[1]}, nil
	case len(v) == 4:
		return gameui.Insets{Left: v[0], Top: v[1], Right: v[2], Bottom: v[3]}, nil
	}
	return gameui.Insets{}, errors.New("type one, two or four lengths")
}

func insetsText(p gameui.Insets) string {
	switch {
	case p.Left == p.Right && p.Top == p.Bottom && p.Left == p.Top:
		return fmt.Sprintf("%g", p.Left)
	case p.Left == p.Right && p.Top == p.Bottom:
		return fmt.Sprintf("%g  %g", p.Left, p.Top)
	}
	return fmt.Sprintf("%g  %g  %g  %g", p.Left, p.Top, p.Right, p.Bottom)
}

// sizeText shows a size the way it can be typed, such as "fixed 240".
func sizeText(s gameui.Size) string {
	out := s.Mode.String()
	if s.Value > 0 {
		out += fmt.Sprintf(" %g", s.Value)
	}
	if s.Min > 0 {
		out += fmt.Sprintf(", min %g", s.Min)
	}
	if s.Max > 0 {
		out += fmt.Sprintf(", max %g", s.Max)
	}
	return out
}

// parseSize reads "240", "hug", "fill 2" or "hug, min 120, max 300".
func parseSize(text string) (gameui.Size, error) {
	var s gameui.Size
	words := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return r == ' ' || r == ',' })
	to, seen := &s.Value, map[string]bool{}
	for _, w := range words {
		if v, err := strconv.ParseFloat(w, 64); err == nil {
			if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
				return s, errors.New("a size must be zero or more")
			}
			if *to = v; to == &s.Value && !seen["mode"] {
				s.Mode = gameui.SizeFixed
			}
			to = &s.Value
			continue
		}
		switch w {
		case "min":
			to = &s.Min
		case "max":
			to = &s.Max
		default:
			if err := s.Mode.UnmarshalText([]byte(w)); err != nil {
				return s, errors.New("type a number, auto, hug or fill, then min and max if needed")
			}
			seen["mode"] = true
		}
	}
	if len(words) == 0 || s.Max > 0 && s.Max < s.Min {
		return s, errors.New("type a size such as 240, hug or fill, with min below max")
	}
	return s, nil
}

func (c *canvas) rows(d *screens.Doc, w *screens.Widget) []uiRow {
	id := w.ID
	var rows []uiRow
	group := func(title, note string, add ...uiRow) {
		if len(add) > 0 {
			add[0].section, add[0].note = title, note
		}
		rows = append(rows, add...)
	}

	if w.Grid == nil && w.Meter == "" && (w.Action == "" || len(w.Children) > 0) && (w.Text+w.Binding == "" || len(w.Children) > 0) {
		group("Auto layout", "", layoutRows(id, w.Layout)...)
	}
	size := func(name string, tall bool, s gameui.Size) uiRow {
		return uiRow{name: name, value: humanize(sizeText(s)), spec: sizeText(s),
			step: func(d *screens.Doc, dir int) error {
				s := s
				s.Mode, s.Value = cycle(s.Mode, dir, int(gameui.SizeFill)+1), 0
				return d.SetSize(id, tall, s)
			},
			set: func(d *screens.Doc, v string) error {
				s, err := parseSize(v)
				if err != nil {
					return err
				}
				return d.SetSize(id, tall, s)
			}}
	}
	group("Size", "logical pixels", size("width", false, w.Width), size("height", true, w.Height))

	if d.Flows(id) {
		i, n := place(d, id)
		_, p := d.Find(id)
		group("Placement", p.Layout.Kind.String()+" "+p.ID, uiRow{name: "order", value: fmt.Sprintf("%d of %d", i+1, n),
			step: func(d *screens.Doc, dir int) error { i, _ := place(d, id); return d.MoveTo(id, max(0, i+dir)) }})
	} else {
		anchors := "custom"
		if i := screens.PresetOf(w.Anchors); i >= 0 {
			anchors = screens.Presets[i].Name
		}
		place := []uiRow{{name: "anchors", value: humanize(anchors), step: func(d *screens.Doc, dir int) error {
			x, _ := d.Find(id)
			i := screens.PresetOf(x.Anchors)
			if i < 0 && dir < 0 {
				i = 0
			}
			i = (i + dir + len(screens.Presets)) % len(screens.Presets)
			return d.SetAnchors(id, screens.Presets[i].Anchors)
		}}}
		for edge, name := range []string{"left", "top", "right", "bottom"} {
			place = append(place, uiRow{name: name, value: fmt.Sprintf("%g", math.Round(w.Offsets[edge]*100)/100),
				step: func(d *screens.Doc, dir int) error {
					x, _ := d.Find(id)
					return d.SetOffset(id, edge, x.Offsets[edge]+float64(dir*uiGrid*2))
				},
				set: func(d *screens.Doc, v string) error {
					n, err := numbers(v)
					if err != nil {
						return err
					}
					return d.SetOffset(id, edge, n[0])
				}})
		}
		group("Placement", "from the anchors", place...)
	}

	props := []screens.Property{screens.PropID, screens.PropText, screens.PropBinding, screens.PropStyle, screens.PropAction, screens.PropMeter}
	if w.Grid != nil {
		props = []screens.Property{screens.PropID, screens.PropStyle, screens.PropItems}
	} else if len(w.Children) > 0 && w.Text+w.Binding+w.Action == "" {
		props = []screens.Property{screens.PropID, screens.PropStyle} // a container
	}
	var content []uiRow
	for _, p := range props {
		content = append(content, uiRow{name: string(p), value: w.Get(p), prop: p})
	}
	group("Content", "", content...)
	if g := w.Grid; g != nil {
		var grid []uiRow
		for i, name := range []string{"cols", "rows", "gap"} {
			value := []float64{float64(g.Cols), float64(g.Rows), g.Gap}[i]
			set := func(d *screens.Doc, v float64) error {
				x, _ := d.Find(id)
				cols, rows, gap := x.Grid.Cols, x.Grid.Rows, x.Grid.Gap
				switch i {
				case 0:
					cols = int(v)
				case 1:
					rows = int(v)
				default:
					gap = v
				}
				return d.SetGrid(id, cols, rows, gap)
			}
			grid = append(grid, uiRow{name: name, value: fmt.Sprintf("%g", value),
				step: func(d *screens.Doc, dir int) error {
					if i == 2 {
						dir *= uiGrid
					}
					return set(d, value+float64(dir))
				},
				set: func(d *screens.Doc, v string) error {
					n, err := numbers(v)
					if err != nil {
						return err
					}
					return set(d, n[0])
				}})
		}
		group("Grid", "", grid...)
	}
	return rows
}

// layoutRows edits how a widget arranges its children.
func layoutRows(id string, l gameui.Layout) []uiRow {
	// row changes a copy of the layout by a step, or by typed text.
	row := func(name, value string, step func(l *gameui.Layout, dir int), set func(l *gameui.Layout, v string) error) uiRow {
		r := uiRow{name: name, value: value, step: func(d *screens.Doc, dir int) error { l := l; step(&l, dir); return d.SetLayout(id, l) }}
		if set != nil {
			r.set = func(d *screens.Doc, v string) error {
				l := l
				if err := set(&l, v); err != nil {
					return err
				}
				return d.SetLayout(id, l)
			}
		}
		return r
	}
	rows := []uiRow{
		row("direction", humanize(l.Kind.String()), func(l *gameui.Layout, dir int) { l.Kind = cycle(l.Kind, dir, int(gameui.Grid)+1) }, nil),
		row("padding", insetsText(l.Padding), func(l *gameui.Layout, dir int) {
			for _, v := range []*float64{&l.Padding.Left, &l.Padding.Top, &l.Padding.Right, &l.Padding.Bottom} {
				*v = max(0, *v+float64(dir*uiGrid))
			}
		}, func(l *gameui.Layout, v string) (err error) { l.Padding, err = insets(v); return err }),
	}
	if l.Kind == gameui.Stack {
		return rows
	}
	gap := row("gap", fmt.Sprintf("%g", l.Gap), func(l *gameui.Layout, dir int) { l.Gap = max(0, l.Gap+float64(dir*uiGrid)) },
		func(l *gameui.Layout, v string) error {
			n, err := numbers(v)
			if err == nil {
				l.Gap = max(0, n[0])
			}
			return err
		})
	align := row("align", humanize(l.Align.String()), func(l *gameui.Layout, dir int) { l.Align = cycle(l.Align, dir, int(gameui.AlignEnd)+1) }, nil)
	rows = append(rows, gap, align)
	if l.Kind == gameui.Grid {
		return append(rows, row("columns", fmt.Sprint(l.Columns), func(l *gameui.Layout, dir int) { l.Columns = max(1, l.Columns+dir) }, nil))
	}
	rows = append(rows, row("justify", humanize(l.Justify.String()), func(l *gameui.Layout, dir int) { l.Justify = cycle(l.Justify, dir, int(gameui.JustifyEvenly)+1) }, nil))
	if l.Kind == gameui.Row {
		wrap := "Off"
		if l.Wrap {
			wrap = "On"
		}
		rows = append(rows, row("wrap", wrap, func(l *gameui.Layout, _ int) { l.Wrap = !l.Wrap }, nil))
	}
	return rows
}

// widgetIcon tells a widget's kind in the tree.
func widgetIcon(w *screens.Widget, root bool) string {
	switch {
	case root:
		return "screen"
	case w.Grid != nil:
		return "grid"
	case w.Get(screens.PropAction) != "":
		return "button"
	case w.Get(screens.PropMeter) != "" || strings.HasPrefix(w.Get(screens.PropStyle), "meter"):
		return "meter"
	case w.Get(screens.PropText) != "" || w.Get(screens.PropBinding) != "":
		return "text"
	}
	return "panel"
}

// paintScreen draws the screen view: widgets on the left, the canvas,
// the screen panel (fields and checks) and the widget inspector.
func (e *studio) paintScreen(p painter) {
	c := &e.ui
	dock, mid, side := e.docks(p.size)
	report := c.check()
	doc := c.doc()
	if found, _ := doc.Find(c.selected); found == nil {
		c.selected = doc.Root.ID
	}
	bad := map[string]bool{}
	for _, pr := range report.Problems {
		bad[screens.Owner(pr.Widget)] = true
	}
	e.paintWidgets(p, dock, doc, bad)
	e.paintCanvas(p, doc, bad)
	e.paintChecks(p, mid, doc, report)
	e.paintWidget(p, side, doc)
}

// paintWidgets draws the widget tree and the commands that add to it.
func (e *studio) paintWidgets(p painter, dock image.Rectangle, doc *screens.Doc, bad map[string]bool) {
	c := &e.ui
	var ids []string
	var depths []int
	var icons []string
	doc.Walk(func(x *screens.Widget, depth int) {
		ids, depths, icons = append(ids, x.ID), append(depths, depth), append(icons, widgetIcon(x, depth == 0))
	})
	top := p.panel(dock, "Widgets", fmt.Sprint(len(ids))) + 6
	bottom := dock.Max.Y
	if c.play == nil {
		adds := []struct {
			icon, label, key string
			press            platform.Key
		}{{"panel", "Panel", "Ctrl+N", platform.KeyN}, {"text", "Label", "Ctrl+L", platform.KeyL}, {"button", "Button", "Ctrl+B", platform.KeyB},
			{"meter", "Meter", "Ctrl+M", platform.KeyM}, {"grid", "Grid", "Ctrl+G", platform.KeyG}}
		bottom -= 36 + rowH*len(adds) + 8
		y := p.section(dock, bottom, "Add", "")
		for _, a := range adds {
			p.item(image.Rect(6, y, dock.Max.X-6, y+rowH), action{icon: a.icon, label: a.label, key: a.key}, press(a.press, true))
			y += rowH
		}
	}
	nrows := max(1, (bottom-top-4)/rowH)
	start := max(0, slices.Index(ids, c.selected)) / nrows * nrows
	for i := start; i < min(len(ids), start+nrows); i++ {
		id, y := ids[i], top+rowH*(i-start)
		it := entryRow{icon: icons[i], label: id, indent: depths[i], selected: id == c.selected}
		if bad[id] {
			it.icon, it.tint = "warning", theme.Danger
		}
		p.row(image.Rect(6, y, dock.Max.X-8, y+rowH-2), it, button{field: "widget/" + id, do: func() {
			c.selected = id
			e.status = "Selected    /    " + id
		}})
	}
	p.scroll(dock.Max.X, top, bottom-4, start, nrows, len(ids))
}

// paintCanvas draws the screen at the preview's aspect, locale and text
// size, with the switches for them above it.
func (e *studio) paintCanvas(p painter, doc *screens.Doc, bad map[string]bool) {
	c := &e.ui
	vp := e.viewRect(p.size)
	p.fill(vp, theme.Coal)
	x := vp.Min.X + 16
	for _, o := range []struct {
		label, key string
		press      platform.Key
	}{{screens.Aspects[c.aspect].Name, "A", platform.KeyA}, {c.locale().Name, "L", platform.KeyL}, {fmt.Sprintf("Text %g×", screens.TextScales[c.scale]), "T", platform.KeyT}} {
		w := p.width(o.label, theme.Small, false) + 46
		r := image.Rect(x, vp.Min.Y+10, x+w, vp.Min.Y+36)
		bg := uint32(theme.Rail)
		if p.over(r) {
			bg = theme.Raised
		}
		p.box(r, 5, bg, theme.Bevel)
		p.text(image.Rect(r.Min.X+10, r.Min.Y, r.Max.X-26, r.Max.Y), o.label, theme.Small, theme.Soft, false)
		p.keycap(r.Max.X-5, (r.Min.Y+r.Max.Y)/2, o.key, theme.Quiet, theme.Bevel)
		p.register(r, press(o.press, false))
		x += w + 6
	}

	c.at = e.canvasRect(p.size)
	in := paint.Input{}
	if c.play != nil {
		in.Focused = c.play.router.Focused()
	}
	// Pixels come from a render at the overlay's own resolution, the frame
	// for hit tests from a layout in logical points.
	at := p.px(c.at)
	img, frame, err := screens.Render(c.shown(), screens.Preview{Width: at.Dx(), Height: at.Dy(), Locale: c.locale(), TextScale: c.textScale(), Input: in})
	if err == nil && at.Size() != c.at.Size() {
		frame, err = c.shown().Layout(doc.Viewport(float64(c.at.Dx()), float64(c.at.Dy())), c.locale(), c.textScale())
	}
	c.frame, c.problem = frame, ""
	// A mid-tone stands in for the game, so translucent panels read as such.
	p.styled(c.at, style.Style{Fill: style.Brush{Top: style.RGB(0x3c4449), Bottom: style.RGB(0x2b3033)}})
	if err != nil {
		c.problem = err.Error()
		y := p.verdict(c.at.Min.X+16, c.at.Max.X-16, c.at.Min.Y+14, "warning", "Not laid out", theme.Danger)
		p.paragraph(c.at.Min.X+38, c.at.Max.X-16, y, err.Error(), theme.Bright, 4)
		return
	}
	draw.Draw(e.layer, at, img, image.Point{}, draw.Over)
	clipped := func(r image.Rectangle, col uint32) { p.fill(r.Intersect(vp), col) }
	if c.play == nil {
		outline(clipped, c.pixels(frame.ParentClip(gameui.ID(doc.Root.ID))), 0x5d6a70, 1)
	}
	for item := range frame.Items() {
		if bad[screens.Owner(item.ID)] && screens.Owner(item.ID) == string(item.ID) {
			outline(clipped, c.pixels(item.Bounds), theme.Danger, 1)
		}
	}
	if item, ok := frame.Lookup(gameui.ID(c.selected)); ok && c.play == nil {
		r := c.pixels(item.Bounds)
		if _, parent := doc.Find(c.selected); doc.Flows(c.selected) {
			in, _ := frame.Lookup(gameui.ID(parent.ID))
			outline(clipped, c.pixels(in.Bounds), 0x2f7f6f, 1) // what arranges it
		}
		outline(clipped, r, theme.Jade, 1)
		grip := handle(r)
		clipped(grip, theme.Jade)
		clipped(grip.Inset(2), theme.Coal)
	}
}

// paintChecks draws the screen's fields and the result of its checks.
func (e *studio) paintChecks(p painter, dock image.Rectangle, doc *screens.Doc, report screens.Report) {
	c := &e.ui
	x0, x1 := dock.Min.X+pad, dock.Max.X-pad
	y := p.panel(dock, "Screen", filepath.Base(c.ed.Path()))
	y = p.heading(dock, y+6, "Fields", "sample values")
	for _, f := range doc.Fields {
		name, value, spec := f.Name, f.Sample, f.Name+"="+f.Sample
		if f.List {
			name, value, spec = f.Name+"[]", strings.Join(slices.DeleteFunc(slices.Clone(f.Items), func(s string) bool { return s == "" }), ", "), f.Name+"[]="+strings.Join(f.Items, ",")
		}
		r := image.Rect(dock.Min.X+6, y, dock.Max.X-6, y+rowH-2)
		if c.entry != nil && c.entry.label == "Field "+f.Name {
			p.input(r, "", c.entry)
		} else {
			p.row(r, entryRow{label: name, note: value}, button{field: "field/" + f.Name, do: func() {
				e.typeInto("Field "+f.Name, spec, func(v string) error {
					return e.screenEdit("Set field", func(d *screens.Doc) error { _, err := d.SetField(v); return err })
				})
			}})
		}
		y += rowH
	}
	if c.entry != nil && strings.HasPrefix(c.entry.label, "New field") {
		p.input(image.Rect(dock.Min.X+6, y, dock.Max.X-6, y+rowH-2), "", c.entry)
		y += rowH
	}
	if c.play == nil {
		p.item(image.Rect(dock.Min.X+6, y, dock.Max.X-6, y+rowH), action{icon: "add", label: "Field", key: "Ctrl+F"}, press(platform.KeyF, true))
		y += rowH
	}
	y = p.section(dock, y+8, "Checks", "")
	bottom := dock.Max.Y - pad
	if c.play != nil && c.play.event.Action != "" {
		bottom -= 56
		ey := p.section(dock, bottom, "Last event", "")
		p.pair(x0, x1, ey, string(c.play.event.Source), string(c.play.event.Action), theme.Bright)
	}
	switch {
	case report.Err != nil:
		y = p.verdict(x0, x1, y, "warning", "Does not compile", theme.Danger)
		p.paragraph(x0+22, x1, y, report.Err.Error()+". Play stays off until this is fixed.", theme.Soft, 8)
	case len(report.Problems) > 0:
		what := "1 problem"
		if n := len(report.Problems); n > 1 {
			what = fmt.Sprintf("%d problems", n)
		}
		y = p.verdict(x0, x1, y, "warning", what, theme.Danger) + 2
		for _, pr := range report.Problems {
			if y+44 > bottom {
				break
			}
			where := pr.Aspect
			if pr.Locale != "" {
				where += fmt.Sprintf(", %s, text %g×", pr.Locale, pr.Scale)
			}
			r := image.Rect(dock.Min.X+6, y, dock.Max.X-6, y+42)
			if p.over(r) {
				p.box(r, 4, theme.Steel, theme.Steel)
			}
			id := screens.Owner(pr.Widget)
			p.text(image.Rect(x0, y+3, x1, y+22), string(pr.Widget), theme.Body, theme.Bright, false)
			p.text(image.Rect(x0, y+20, x1, y+39), pr.Kind+" at "+where, theme.Small, theme.Quiet, false)
			p.register(r, button{field: "problem/" + string(pr.Widget) + "/" + pr.Kind, do: func() {
				c.selected = id
				e.status = pr.String()
			}})
			y += 44
		}
	default:
		y = p.verdict(x0, x1, y, "check", "All pass", theme.Jade)
		p.paragraph(x0+22, x1, y, fmt.Sprintf("Safe area, overflow and clipping in %d aspects, %d text sizes and %d locales.", len(screens.Aspects), len(screens.TextScales), max(1, len(c.locales))), theme.Quiet, 4)
	}
}

// paintWidget draws the inspector of the selected widget.
func (e *studio) paintWidget(p painter, dock image.Rectangle, doc *screens.Doc) {
	c := &e.ui
	y := p.panel(dock, "Inspector", "")
	w, parent := doc.Find(c.selected)
	if w == nil {
		return
	}
	x0, x1 := dock.Min.X+pad, dock.Max.X-pad
	p.text(image.Rect(x0, y+10, x1, y+34), w.ID, theme.Title, theme.Bright, true)
	in := "The whole screen"
	if parent != nil {
		in = "Inside " + parent.ID
	}
	p.text(image.Rect(x0, y+33, x1, y+51), in, theme.Caption, theme.Quiet, false)
	rows := c.rows(doc, w)
	y += 60
	// Offsets go two to a line. Lines move closer in a short window.
	step, lines, groups := 30, 0, 0
	for _, r := range rows {
		if r.name != "top" && r.name != "bottom" {
			lines++
		}
		if r.section != "" {
			groups++
		}
	}
	if y+lines*step+groups*40 > dock.Max.Y {
		step = 26
	}
	split := x0 + (x1-x0)*30/100
	for i, r := range rows {
		if r.section != "" {
			if i > 0 {
				y += 4
			}
			y = p.section(dock, y, r.section, r.note)
		}
		axis, box := "", image.Rect(split, y, x1, y+step-4)
		switch half := (x0 + x1) / 2; r.name {
		case "left", "right":
			axis, box = strings.ToUpper(r.name[:1]), image.Rect(x0, y, half-3, y+step-4)
		case "top", "bottom":
			axis, box = strings.ToUpper(r.name[:1]), image.Rect(half+3, y, x1, y+step-4)
		}
		if r.name != "left" && r.name != "right" {
			y += step
		}
		if axis == "" {
			name := map[string]string{"id": "ID", "cols": "Columns"}[r.name]
			if name == "" {
				name = humanize(r.name)
			}
			p.text(image.Rect(x0, box.Min.Y, split-4, box.Max.Y), name, theme.Small, theme.Quiet, false)
		}
		var en *entry
		if c.entry != nil && c.entry.label == "Set "+r.name {
			en = c.entry
		}
		change := func(d *screens.Doc, v string) error { return r.set(d, v) }
		if r.step == nil {
			change = func(d *screens.Doc, v string) error { return d.Set(w.ID, r.prop, v) }
		}
		typed := button{field: "screen/" + r.name, do: func() {
			id, prop := c.selected, r.prop
			e.typeInto("Set "+r.name, cmp.Or(r.spec, r.value), func(v string) error {
				if prop == screens.PropID && v == id {
					return nil
				}
				err := e.screenEdit("Set "+r.name, func(d *screens.Doc) error { return change(d, v) })
				if err == nil && prop == screens.PropID {
					c.selected = strings.TrimSpace(v)
				}
				e.status = fmt.Sprintf("Set %s    /    %s", r.name, c.selected)
				return err
			})
		}}
		if r.step == nil || en != nil {
			p.input(box, r.value, en)
			p.register(box, typed)
			continue
		}
		var pair [2]button
		for i, dir := range []int{-1, 1} {
			pair[i] = button{field: "screen/" + r.name, step: dir, do: func() {
				id := c.selected
				err := e.screenEdit("Set "+r.name, func(d *screens.Doc) error { return r.step(d, dir) })
				e.status = fmt.Sprintf("Set %s    /    %s", r.name, id)
				if err != nil {
					e.fail(err)
				}
			}}
		}
		p.stepper(box, axis, r.value, theme.Quiet, &pair)
		if r.set != nil {
			p.register(image.Rect(box.Min.X, box.Min.Y, box.Max.X-2*stepW, box.Max.Y), typed)
		}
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
