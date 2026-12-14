package screens

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/trogonengine/gameui"
)

// Kind is a widget Studio can add.
type Kind uint8

// Kinds.
const (
	Panel Kind = iota
	Label
	Button
	Meter
	GridKind
)

var kinds = [...]struct {
	name string
	size [2]float64
	w    Widget
}{
	Panel:    {"panel", [2]float64{320, 120}, Widget{Style: "panel"}},
	Label:    {"label", [2]float64{200, 40}, Widget{Text: "Label"}},
	Button:   {"button", [2]float64{200, 48}, Widget{Text: "Button", Action: "ui.button"}},
	Meter:    {"meter", [2]float64{240, 20}, Widget{Style: "meter.fill"}},
	GridKind: {"grid", [2]float64{300, 150}, Widget{Grid: &Grid{Cols: 4, Rows: 2, Gap: 8}}},
}

func (k Kind) String() string { return kinds[k].name }

// Add appends a new widget of kind to parent, at its top left corner, and
// returns its ID: the kind's name and the first free number. A meter
// binds the first field and a grid the first list field, if any.
func (d *Doc) Add(parent string, k Kind) (string, error) {
	p, _ := d.Find(parent)
	if p == nil {
		return "", fmt.Errorf("no widget %q", parent)
	}
	if p.Grid != nil {
		return "", fmt.Errorf("widget %q is a grid: its slots come from %q", parent, p.Grid.Items)
	}
	spec := kinds[k]
	w := spec.w
	if w.Grid != nil {
		g := *w.Grid
		w.Grid = &g
		for _, f := range d.Fields {
			if f.List {
				g.Items = f.Name
				break
			}
		}
	}
	if k == Meter {
		for _, f := range d.Fields {
			if !f.List {
				w.Meter = f.Name
				break
			}
		}
	}
	for i := 1; ; i++ {
		w.ID = fmt.Sprintf("%s%d", spec.name, i)
		if found, _ := d.Find(w.ID); found == nil {
			break
		}
	}
	w.Offsets = [4]float64{16, 16, 16 + spec.size[0], 16 + spec.size[1]}
	p.Children = append(p.Children, &w)
	return w.ID, nil
}

// Delete removes a widget and its children. The root stays.
func (d *Doc) Delete(id string) error {
	w, p := d.Find(id)
	if w == nil || p == nil {
		return fmt.Errorf("cannot delete %q", id)
	}
	p.Children = slices.DeleteFunc(p.Children, func(c *Widget) bool { return c == w })
	return nil
}

// Move shifts a widget by dx, dy logical units, whatever its anchors.
func (d *Doc) Move(id string, dx, dy float64) error {
	w, _ := d.Find(id)
	if w == nil {
		return fmt.Errorf("no widget %q", id)
	}
	w.Offsets[0] += dx
	w.Offsets[2] += dx
	w.Offsets[1] += dy
	w.Offsets[3] += dy
	return nil
}

// Resize moves a widget's right and bottom edges by dw, dh logical units.
// A widget cannot become smaller than one unit.
func (d *Doc) Resize(id string, dw, dh float64) error {
	w, _ := d.Find(id)
	if w == nil {
		return fmt.Errorf("no widget %q", id)
	}
	box := gameui.Box{Anchors: rect(w.Anchors), Offsets: rect(w.Offsets)}
	box.Offsets.Right += dw
	box.Offsets.Bottom += dh
	r := resolve(box, gameui.Rect{Right: 1920, Bottom: 1080})
	if r.Right-r.Left < 1 || r.Bottom-r.Top < 1 {
		return errors.New("a widget must be at least one unit wide and tall")
	}
	w.Offsets[2] += dw
	w.Offsets[3] += dh
	return nil
}

// SetOffset sets one offset of a widget: edge 0 is left, 1 top, 2 right
// and 3 bottom.
func (d *Doc) SetOffset(id string, edge int, v float64) error {
	w, _ := d.Find(id)
	if w == nil || edge < 0 || edge > 3 {
		return fmt.Errorf("no widget %q", id)
	}
	w.Offsets[edge] = v
	return nil
}

// Preset is a named set of anchors.
type Preset struct {
	Name    string
	Anchors [4]float64
}

// Presets are the anchors Studio cycles through.
var Presets = []Preset{
	{"top left", [4]float64{0, 0, 0, 0}}, {"top", [4]float64{.5, 0, .5, 0}}, {"top right", [4]float64{1, 0, 1, 0}},
	{"left", [4]float64{0, .5, 0, .5}}, {"center", [4]float64{.5, .5, .5, .5}}, {"right", [4]float64{1, .5, 1, .5}},
	{"bottom left", [4]float64{0, 1, 0, 1}}, {"bottom", [4]float64{.5, 1, .5, 1}}, {"bottom right", [4]float64{1, 1, 1, 1}},
	{"top wide", [4]float64{0, 0, 1, 0}}, {"bottom wide", [4]float64{0, 1, 1, 1}}, {"fill", [4]float64{0, 0, 1, 1}},
}

// PresetOf returns the index of the preset with anchors a, or -1.
func PresetOf(a [4]float64) int {
	return slices.IndexFunc(Presets, func(p Preset) bool { return p.Anchors == a })
}

func resolve(b gameui.Box, parent gameui.Rect) gameui.Rect {
	x := func(a, o float64) float64 { return (1-a)*parent.Left + a*parent.Right + o }
	y := func(a, o float64) float64 { return (1-a)*parent.Top + a*parent.Bottom + o }
	return gameui.Rect{Left: x(b.Anchors.Left, b.Offsets.Left), Top: y(b.Anchors.Top, b.Offsets.Top),
		Right: x(b.Anchors.Right, b.Offsets.Right), Bottom: y(b.Anchors.Bottom, b.Offsets.Bottom)}
}

// Bounds returns an authored widget's rectangle and its parent's in
// logical units at 16:9, inside the safe area, ignoring meters.
func (d *Doc) Bounds(id string) (r, parent gameui.Rect, ok bool) {
	v := d.Viewport(1920, 1080)
	parent = gameui.Rect{Left: v.Safe.Left, Top: v.Safe.Top, Right: 1920 - v.Safe.Right, Bottom: 1080 - v.Safe.Bottom}
	var walk func(w *Widget, p gameui.Rect) bool
	walk = func(w *Widget, p gameui.Rect) bool {
		if w == nil {
			return false
		}
		self := resolve(gameui.Box{Anchors: rect(w.Anchors), Offsets: rect(w.Offsets)}, p)
		if w.ID == id {
			r, parent, ok = self, p, true
			return true
		}
		for _, c := range w.Children {
			if walk(c, self) {
				return true
			}
		}
		return false
	}
	walk(d.Root, parent)
	return r, parent, ok
}

// SetAnchors changes a widget's anchors and recomputes its offsets so that
// it keeps its rectangle at 16:9.
func (d *Doc) SetAnchors(id string, a [4]float64) error {
	w, _ := d.Find(id)
	r, p, ok := d.Bounds(id)
	if w == nil || !ok {
		return fmt.Errorf("no widget %q", id)
	}
	if !(0 <= a[0] && a[0] <= a[2] && a[2] <= 1 && 0 <= a[1] && a[1] <= a[3] && a[3] <= 1) {
		return errors.New("anchors must be fractions with left ≤ right and top ≤ bottom")
	}
	zero := resolve(gameui.Box{Anchors: rect(a)}, p)
	w.Anchors = a
	w.Offsets = [4]float64{r.Left - zero.Left, r.Top - zero.Top, r.Right - zero.Right, r.Bottom - zero.Bottom}
	return nil
}

// Property is a text property of a widget.
type Property string

// Properties Studio edits as text.
const (
	PropID      Property = "id"
	PropText    Property = "text"
	PropBinding Property = "binding"
	PropStyle   Property = "style"
	PropAction  Property = "action"
	PropMeter   Property = "meter"
	PropItems   Property = "grid.items"
	PropUse     Property = "use"
)

// Get returns a text property.
func (w *Widget) Get(p Property) string {
	switch p {
	case PropID:
		return w.ID
	case PropText:
		return w.Text
	case PropBinding:
		return w.Binding
	case PropStyle:
		return w.Style
	case PropAction:
		return w.Action
	case PropMeter:
		return w.Meter
	case PropUse:
		return w.Use
	case PropItems:
		if w.Grid != nil {
			return w.Grid.Items
		}
	}
	return ""
}

// Set changes a text property. A new ID must be unique and without a
// slash. Bindings are not checked here: an unknown one is a compile
// error, shown before Play.
func (d *Doc) Set(id string, p Property, v string) error {
	w, _ := d.Find(id)
	if w == nil {
		return fmt.Errorf("no widget %q", id)
	}
	v = strings.TrimSpace(v)
	switch p {
	case PropID:
		if v == "" || strings.ContainsAny(v, "/ ") {
			return errors.New("an ID must be non-empty, without spaces or slashes")
		}
		if other, _ := d.Find(v); other != nil && other != w {
			return fmt.Errorf("ID %q is taken", v)
		}
		w.ID = v
	case PropText:
		w.Text = v
	case PropBinding:
		w.Binding = v
	case PropStyle:
		w.Style = v
	case PropAction:
		w.Action = v
	case PropMeter:
		w.Meter = v
	case PropUse:
		w.Use = v
	case PropItems:
		if w.Grid == nil {
			return fmt.Errorf("widget %q is not a grid", id)
		}
		w.Grid.Items = v
	default:
		return fmt.Errorf("unknown property %q", p)
	}
	return nil
}

// SetGrid changes a grid's columns, rows or gap.
func (d *Doc) SetGrid(id string, cols, rows int, gap float64) error {
	w, _ := d.Find(id)
	if w == nil || w.Grid == nil {
		return fmt.Errorf("widget %q is not a grid", id)
	}
	if cols < 1 || rows < 1 || cols*rows > 256 || gap < 0 {
		return errors.New("a grid has 1 to 256 cells and a gap of zero or more")
	}
	w.Grid.Cols, w.Grid.Rows, w.Grid.Gap = cols, rows, gap
	return nil
}

// SetField adds or replaces a field from a spec: "hp=75 / 100" for a
// value, or "inventory.slots[]=Sword,Shield,,Potion" for a list.
func (d *Doc) SetField(spec string) (string, error) {
	name, value, ok := strings.Cut(spec, "=")
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return "", errors.New(`type a field as name=sample or name[]=a,b,c`)
	}
	f := Field{Name: name, Sample: strings.TrimSpace(value)}
	if n, list := strings.CutSuffix(name, "[]"); list {
		f = Field{Name: n, List: true, Items: []string{}}
		for item := range strings.SplitSeq(value, ",") {
			f.Items = append(f.Items, strings.TrimSpace(item))
		}
	}
	if f.Name == "" || strings.ContainsAny(f.Name, " \t/[]") {
		return "", fmt.Errorf("field %q: a name has no spaces, slashes or brackets", f.Name)
	}
	if i := slices.IndexFunc(d.Fields, func(x Field) bool { return x.Name == f.Name }); i >= 0 {
		d.Fields[i] = f
	} else {
		d.Fields = append(d.Fields, f)
	}
	return f.Name, nil
}

// RemoveField deletes a field. Widgets that bind it fail to compile.
func (d *Doc) RemoveField(name string) error {
	n := len(d.Fields)
	d.Fields = slices.DeleteFunc(d.Fields, func(f Field) bool { return f.Name == name })
	if len(d.Fields) == n {
		return fmt.Errorf("no field %q", name)
	}
	return nil
}
