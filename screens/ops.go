package screens

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/trogonengine/gameui"
	"github.com/trogonengine/ui/style/game"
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

// kinds are the widgets as Studio adds them. size is that of a widget
// placed in a stack, where 0 hugs the content; row, column and grid parents
// size their children.
var kinds = [...]struct {
	name string
	size [2]float64
	w    Widget
}{
	Panel: {"panel", [2]float64{}, Widget{Style: game.Panel,
		Layout: gameui.Layout{Kind: gameui.Column, Gap: 10, Padding: gameui.Insets{Left: 16, Top: 14, Right: 16, Bottom: 16}},
		Width:  gameui.Size{Min: 240}, Height: gameui.Size{Min: 64}}},
	Label:    {"label", [2]float64{}, Widget{Text: "Label"}},
	Button:   {"button", [2]float64{}, Widget{Text: "Button", Action: "ui.button"}},
	Meter:    {"meter", [2]float64{240, 0}, Widget{Height: gameui.Size{Min: 24}}},
	GridKind: {"grid", [2]float64{}, Widget{Grid: &Grid{Cols: 4, Rows: 2, Gap: 8}}},
}

func (k Kind) String() string { return kinds[k].name }

// Add appends a new widget of kind to parent, at the end of a row, column
// or grid and at the top left corner of a stack, and returns its ID: the kind's name and the first free number. A meter
// binds the first field and a grid the first list field, if any.
func (d *Doc) Add(parent string, k Kind) (string, error) {
	p, _ := d.Find(parent)
	if p == nil {
		return "", fmt.Errorf("no widget %q", parent)
	}
	if p.Grid != nil {
		return "", fmt.Errorf("widget %q is a grid: its slots come from %q", parent, p.Grid.Items)
	}
	if p.Meter != "" {
		return "", fmt.Errorf("widget %q is a meter and holds no other widgets", parent)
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
	if p.Layout.Kind == gameui.Stack {
		w.Offsets = [4]float64{16, 16, 16, 16}
		for i, s := range []*gameui.Size{&w.Width, &w.Height} {
			switch {
			case s.Mode != gameui.SizeAuto:
			case spec.size[i] > 0:
				s.Mode, s.Value = gameui.SizeFixed, spec.size[i]
			default:
				s.Mode = gameui.SizeHug
			}
		}
	}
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

// Flows reports whether a widget's place comes from its parent's row,
// column or grid, and not from its own anchors.
func (d *Doc) Flows(id string) bool {
	_, p := d.Find(id)
	return p != nil && p.Layout.Kind != gameui.Stack
}

// Move shifts a widget by dx, dy logical units, whatever its anchors. In a
// row, column or grid it goes one place forward or back instead: right and
// down are forward, and up and down cross a row of a grid.
func (d *Doc) Move(id string, dx, dy float64) error {
	w, p := d.Find(id)
	if w == nil {
		return fmt.Errorf("no widget %q", id)
	}
	if d.Flows(id) {
		by := 1
		if dy != 0 && p.Layout.Kind == gameui.Grid {
			by = max(1, p.Layout.Columns)
		}
		if dx < 0 || dy < 0 {
			by = -by
		}
		return d.MoveTo(id, slices.Index(p.Children, w)+by)
	}
	w.Offsets[0] += dx
	w.Offsets[2] += dx
	w.Offsets[1] += dy
	w.Offsets[3] += dy
	return nil
}

// MoveTo gives a widget place i among its siblings, counting from 0. A
// place past either end is the end.
func (d *Doc) MoveTo(id string, i int) error {
	w, p := d.Find(id)
	if w == nil || p == nil {
		return fmt.Errorf("cannot move %q", id)
	}
	rest := slices.DeleteFunc(slices.Clone(p.Children), func(c *Widget) bool { return c == w })
	p.Children = slices.Insert(rest, max(0, min(i, len(rest))), w)
	return nil
}

// Resize moves a widget's right and bottom edges by dw, dh logical units. A
// size that came from the content or the parent becomes fixed. A widget
// cannot become smaller than one unit.
func (d *Doc) Resize(id string, dw, dh float64) error {
	w, _ := d.Find(id)
	r, _, err := d.Bounds(id)
	if err != nil {
		return err
	}
	width, height := r.Right-r.Left+dw, r.Bottom-r.Top+dh
	if width < 1 || height < 1 {
		return errors.New("a widget must be at least one unit wide and tall")
	}
	flows := d.Flows(id)
	boxed := func(s gameui.Size) bool { return !flows && (s.Mode == gameui.SizeAuto || s.Mode == gameui.SizeFill) }
	if boxed(w.Width) {
		w.Offsets[2] += dw
	} else if dw != 0 {
		w.Width = gameui.Fixed(width)
		w.Offsets[0] += dw * w.Anchors[0] // the left edge stays
		w.Offsets[2] += dw * w.Anchors[0]
	}
	if w.Aspect > 0 {
		return nil
	}
	if boxed(w.Height) {
		w.Offsets[3] += dh
	} else if dh != 0 {
		w.Height = gameui.Fixed(height)
		w.Offsets[1] += dh * w.Anchors[1]
		w.Offsets[3] += dh * w.Anchors[1]
	}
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

// SetLayout changes how a widget arranges its children. Children keep their
// look: going from a stack to a row, column or grid they line up in the
// order they were placed, and back they stay where they were.
func (d *Doc) SetLayout(id string, l gameui.Layout) error {
	w, _ := d.Find(id)
	switch {
	case w == nil:
		return fmt.Errorf("no widget %q", id)
	case w.Grid != nil || w.Meter != "":
		return fmt.Errorf("widget %q arranges its own parts", id)
	}
	if l.Kind == gameui.Grid {
		l.Columns = max(1, l.Columns)
	} else {
		l.Columns = 0
	}
	l.Wrap = l.Wrap && l.Kind == gameui.Row
	was := w.Layout.Kind
	if was != l.Kind && (was == gameui.Stack || l.Kind == gameui.Stack) && len(w.Children) > 0 {
		f, err := d.reference()
		if err != nil {
			return fmt.Errorf("fix the screen before changing its layout: %w", err)
		}
		at := func(c *Widget) gameui.Rect { item, _ := f.Lookup(gameui.ID(c.ID)); return item.Bounds }
		p := at(w)
		if l.Kind == gameui.Stack {
			for _, c := range w.Children {
				r := at(c)
				x, y := p.Left+l.Padding.Left, p.Top+l.Padding.Top
				c.Anchors, c.Offsets = [4]float64{}, [4]float64{r.Left - x, r.Top - y, r.Right - x, r.Bottom - y}
				for _, s := range []*gameui.Size{&c.Width, &c.Height} {
					if s.Mode == gameui.SizeFill {
						*s = gameui.Size{}
					}
				}
			}
		} else {
			slices.SortStableFunc(w.Children, func(a, b *Widget) int {
				ra, rb := at(a), at(b)
				x, y := cmp.Compare(ra.Left, rb.Left), cmp.Compare(ra.Top, rb.Top)
				if l.Kind == gameui.Row {
					return cmp.Or(x, y)
				}
				return cmp.Or(y, x)
			})
			for _, c := range w.Children {
				r := at(c)
				c.Anchors, c.Offsets = [4]float64{}, [4]float64{}
				text := c.Text != "" || c.Binding != ""
				// Text sizes itself, and a row sizes heights as a column does
				// widths. Other boxes keep the size they were drawn at, and
				// those with content of their own still grow with it.
				keep := func(s *gameui.Size, size float64) {
					switch {
					case s.Mode != gameui.SizeAuto || text:
					case c.Grid != nil || c.Meter != "" || c.Layout.Kind != gameui.Stack:
						s.Min = max(s.Min, size)
					default:
						*s = gameui.Fixed(size)
					}
				}
				if l.Kind == gameui.Row {
					keep(&c.Width, r.Right-r.Left)
				} else if c.Aspect == 0 {
					keep(&c.Height, r.Bottom-r.Top)
				}
			}
		}
	}
	w.Layout = l
	return nil
}

// SetSize changes how a widget gets its width, or its height with tall. A
// fixed size without a value starts at the size it has.
func (d *Doc) SetSize(id string, tall bool, s gameui.Size) error {
	w, _ := d.Find(id)
	if w == nil {
		return fmt.Errorf("no widget %q", id)
	}
	lo, hi := 0, 2
	to := &w.Width
	if tall {
		lo, hi, to = 1, 3, &w.Height
	}
	own := func(s gameui.Size) bool { return s.Mode == gameui.SizeHug || s.Mode == gameui.SizeFixed }
	if s.Mode == gameui.SizeFixed && s.Value <= 0 || own(*to) != own(s) && !d.Flows(id) {
		r, _, err := d.Bounds(id)
		if err != nil {
			return err
		}
		size := r.Right - r.Left
		if tall {
			size = r.Bottom - r.Top
		}
		if s.Mode == gameui.SizeFixed && s.Value <= 0 {
			s.Value = max(1, math.Round(size))
		}
		// The box takes over from the widget's own size, or gives it up.
		if a := w.Anchors[lo]; !own(s) && a == w.Anchors[hi] {
			at := (1-a)*w.Offsets[lo] + a*w.Offsets[hi]
			w.Offsets[lo], w.Offsets[hi] = at-a*size, at+(1-a)*size
		} else if own(s) {
			w.Anchors[hi] = w.Anchors[lo]
		}
	}
	if tall && s.Mode != gameui.SizeAuto {
		w.Aspect = 0
	}
	*to = s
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

// reference lays the screen out at 16:9, where one logical unit is a pixel.
func (d *Doc) reference() (*gameui.Frame, error) {
	return d.Layout(d.Viewport(1920, 1080), Locale{}, 1)
}

// Bounds returns an authored widget's rectangle and the one its anchors
// refer to, in logical units at 16:9.
func (d *Doc) Bounds(id string) (r, parent gameui.Rect, err error) {
	w, p := d.Find(id)
	if w == nil {
		return r, parent, fmt.Errorf("no widget %q", id)
	}
	f, err := d.reference()
	if err != nil {
		return r, parent, err
	}
	item, _ := f.Lookup(gameui.ID(id))
	v := f.Viewport()
	parent = gameui.Rect{Left: v.Safe.Left, Top: v.Safe.Top, Right: v.Width - v.Safe.Right, Bottom: v.Height - v.Safe.Bottom}
	if p != nil {
		in, _ := f.Lookup(gameui.ID(p.ID))
		pad := p.Layout.Padding
		parent = gameui.Rect{Left: in.Bounds.Left + pad.Left, Top: in.Bounds.Top + pad.Top, Right: in.Bounds.Right - pad.Right, Bottom: in.Bounds.Bottom - pad.Bottom}
	}
	return item.Bounds, parent, nil
}

// SetAnchors changes a widget's anchors and recomputes its offsets so that
// it keeps its rectangle at 16:9. An axis stretched between two anchors
// gives up a size of its own.
func (d *Doc) SetAnchors(id string, a [4]float64) error {
	w, _ := d.Find(id)
	if !(0 <= a[0] && a[0] <= a[2] && a[2] <= 1 && 0 <= a[1] && a[1] <= a[3] && a[3] <= 1) {
		return errors.New("anchors must be fractions with left ≤ right and top ≤ bottom")
	}
	r, p, err := d.Bounds(id)
	if err != nil {
		return err
	}
	if d.Flows(id) {
		return fmt.Errorf("the parent of %q arranges it: it has no anchors", id)
	}
	if a[0] != a[2] {
		w.Width.Mode, w.Width.Value = gameui.SizeAuto, 0
	}
	if a[1] != a[3] {
		w.Height.Mode, w.Height.Value, w.Aspect = gameui.SizeAuto, 0, 0
	}
	x := func(a float64) float64 { return (1-a)*p.Left + a*p.Right }
	y := func(a float64) float64 { return (1-a)*p.Top + a*p.Bottom }
	w.Anchors = a
	w.Offsets = [4]float64{r.Left - x(a[0]), r.Top - y(a[1]), r.Right - x(a[2]), r.Bottom - y(a[3])}
	// A widget with a size of its own has one offset an axis: that of the
	// point it is anchored by.
	for i, own := range [2]bool{w.Width.Mode != gameui.SizeAuto && w.Width.Mode != gameui.SizeFill,
		w.Height.Mode != gameui.SizeAuto && w.Height.Mode != gameui.SizeFill || w.Aspect > 0} {
		if own {
			at := (1-a[i])*w.Offsets[i] + a[i]*w.Offsets[i+2]
			w.Offsets[i], w.Offsets[i+2] = at, at
		}
	}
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
