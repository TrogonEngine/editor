// Package screens authors Game UI screens: a gameui widget tree saved in
// the project as a .screen file, with the binding fields and sample values
// the preview uses. It builds the tree for gameui, checks it against safe
// areas, text scales and translations, and journals edits like scenes.
// It has no window or Studio dependency.
package screens

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/trogonengine/gameui"
	"github.com/trogonengine/ui/style/game"
)

// Doc is the saved form of a screen. Lengths are in logical units, one
// pixel of a 1080-line viewport ([ReferenceHeight]).
type Doc struct {
	SchemaVersion int `json:"schema_version"`
	// Safe is the configured safe area: the margin of each viewport edge
	// as a fraction of the viewport's width or height.
	Safe       Insets               `json:"safe_area"`
	Fields     []Field              `json:"fields,omitempty"`
	Components map[string]Component `json:"components,omitempty"`
	Root       *Widget              `json:"root"`
}

// Insets are fractions of the viewport.
type Insets struct {
	Left   float64 `json:"left"`
	Top    float64 `json:"top"`
	Right  float64 `json:"right"`
	Bottom float64 `json:"bottom"`
}

// Field is a value the game binds by name, with the sample Studio shows.
// A list field, such as inventory.slots, has Items instead: a grid binds
// it, and each slot binds one item.
type Field struct {
	Name   string   `json:"name"`
	Sample string   `json:"sample,omitempty"`
	Items  []string `json:"items,omitempty"`
	List   bool     `json:"list,omitempty"`
}

// Component is a reusable subtree, as in [gameui.Component].
type Component struct {
	Params []string `json:"params,omitempty"`
	Root   *Widget  `json:"root"`
}

// Widget is an authored gameui widget. Text is a message key of the
// project's locale catalogue, or literal text without one.
//
// Layout arranges the children. In a stack, the default, each child is
// placed by its Anchors and Offsets: left, top, right and bottom, as in
// [gameui.Box]. The children of a row, column or grid need neither. Width,
// Height and Aspect size the widget as in [gameui.Widget].
//
// Meter makes the widget a meter: a track filled as far as the value of the
// named field, such as "75 / 100", "0.75" or "75%", says. Style is then the
// fill's, and the widget's text is written over it. The parts are called
// "<meter>/fill" and "<meter>/value".
type Widget struct {
	ID       string            `json:"id"`
	Anchors  [4]float64        `json:"anchors,omitzero"`
	Offsets  [4]float64        `json:"offsets,omitzero"`
	Layout   gameui.Layout     `json:"layout,omitzero"`
	Width    gameui.Size       `json:"width,omitzero"`
	Height   gameui.Size       `json:"height,omitzero"`
	Aspect   float64           `json:"aspect,omitzero"`
	Text     string            `json:"text,omitempty"`
	Binding  string            `json:"binding,omitempty"`
	Style    string            `json:"style,omitempty"`
	Action   string            `json:"action,omitempty"`
	Disabled bool              `json:"disabled,omitempty"`
	Meter    string            `json:"meter,omitempty"`
	Grid     *Grid             `json:"grid,omitempty"`
	Use      string            `json:"use,omitempty"`
	Bind     map[string]string `json:"bind,omitempty"`
	Children []*Widget         `json:"children,omitempty"`
}

// Grid fills its widget with Cols × Rows slots, Gap logical units apart and
// at least Cell wide and tall (0 is [DefaultCell]).
// Slot i is called "<grid>/<i>" and binds item i of the list field Items.
type Grid struct {
	Cols  int     `json:"cols"`
	Rows  int     `json:"rows"`
	Gap   float64 `json:"gap"`
	Cell  float64 `json:"cell,omitzero"`
	Items string  `json:"items"`
	Style string  `json:"style,omitempty"`
}

// DefaultCell is the smallest slot of a grid that sets none: a comfortable
// touch target.
const DefaultCell = 48

// ReferenceHeight is the viewport height, in pixels, at which one logical
// unit is one pixel.
const ReferenceHeight = 1080

// New returns an empty screen: a root that fills the safe area, which is
// 5% of each edge.
func New() *Doc {
	return &Doc{SchemaVersion: 1, Safe: Insets{.05, .05, .05, .05},
		Root: &Widget{ID: "screen", Anchors: [4]float64{0, 0, 1, 1}}}
}

// Parse reads a .screen file.
func Parse(data []byte) (*Doc, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	d := &Doc{}
	if err := dec.Decode(d); err != nil {
		return nil, fmt.Errorf("screen: %w", err)
	}
	if d.SchemaVersion != 1 {
		return nil, fmt.Errorf("screen: schema_version %d, want 1", d.SchemaVersion)
	}
	if d.Root == nil {
		return nil, errors.New("screen: missing root")
	}
	return d, nil
}

// Marshal writes the file form, indented, with a final newline.
func (d *Doc) Marshal() ([]byte, error) {
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// Clone returns a deep copy.
func (d *Doc) Clone() *Doc {
	data, err := json.Marshal(d)
	if err != nil {
		panic(err) // a Doc holds only plain data
	}
	c := &Doc{}
	if err := json.Unmarshal(data, c); err != nil {
		panic(err)
	}
	return c
}

// Find returns the authored widget id and its parent, or nil.
func (d *Doc) Find(id string) (w, parent *Widget) {
	var walk func(n, p *Widget) bool
	walk = func(n, p *Widget) bool {
		if n == nil {
			return false
		}
		if n.ID == id {
			w, parent = n, p
			return true
		}
		for _, c := range n.Children {
			if walk(c, n) {
				return true
			}
		}
		return false
	}
	walk(d.Root, nil)
	return w, parent
}

// Walk visits the authored widgets in document order with their depth.
func (d *Doc) Walk(visit func(w *Widget, depth int)) {
	var walk func(*Widget, int)
	walk = func(w *Widget, depth int) {
		if w == nil {
			return
		}
		visit(w, depth)
		for _, c := range w.Children {
			walk(c, depth+1)
		}
	}
	walk(d.Root, 0)
}

// Field returns the field called name.
func (d *Doc) Field(name string) (Field, bool) {
	i := slices.IndexFunc(d.Fields, func(f Field) bool { return f.Name == name })
	if i < 0 {
		return Field{}, false
	}
	return d.Fields[i], true
}

// Owner returns the authored widget a laid-out item comes from: grid
// slots and component parts belong to the widget before the first slash.
func Owner(id gameui.ID) string {
	owner, _, _ := strings.Cut(string(id), "/")
	return owner
}

// Built is a screen ready for gameui: the tree, the components and every
// field with its value.
type Built struct {
	Root    *gameui.Widget
	Library gameui.Library
	Fields  []string
	Values  map[string]string
}

// Compile builds and compiles the screen with the given localizer. An
// unknown binding, an unknown component or a cycle is an error.
func (b *Built) Compile() (*gameui.Screen, error) {
	return b.Library.Compile(b.Root, b.Fields...)
}

// Build converts the screen for gameui with its sample values, translating
// each text with localize (nil keeps it). A meter's fraction comes from its
// field; at zero its fill is left out.
func (d *Doc) Build(localize func(string) string) (*Built, error) {
	if localize == nil {
		localize = func(s string) string { return s }
	}
	b := &Built{Values: map[string]string{}, Library: gameui.Library{}}
	lists := map[string][]string{}
	for _, f := range d.Fields {
		if f.Name == "" || strings.ContainsAny(f.Name, " \t") {
			return nil, fmt.Errorf("field %q: name must be non-empty without spaces", f.Name)
		}
		if _, dup := b.Values[f.Name]; dup || lists[f.Name] != nil {
			return nil, fmt.Errorf("duplicate field %q", f.Name)
		}
		if f.List {
			lists[f.Name] = append([]string{}, f.Items...)
			continue
		}
		b.Fields = append(b.Fields, f.Name)
		b.Values[f.Name] = f.Sample
	}
	c := converter{values: b.Values, lists: lists, built: b, localize: localize}
	for _, name := range slices.Sorted(maps.Keys(d.Components)) {
		comp := d.Components[name]
		c.component = name
		root, err := c.widget(comp.Root)
		if err != nil {
			return nil, err
		}
		b.Library[name] = gameui.Component{Params: comp.Params, Root: root}
	}
	c.component = ""
	root, err := c.widget(d.Root)
	if err != nil {
		return nil, err
	}
	b.Root = root
	return b, nil
}

type converter struct {
	values    map[string]string
	lists     map[string][]string
	built     *Built
	localize  func(string) string
	component string
}

func rect(v [4]float64) gameui.Rect {
	return gameui.Rect{Left: v[0], Top: v[1], Right: v[2], Bottom: v[3]}
}

func (c *converter) widget(w *Widget) (*gameui.Widget, error) {
	if w == nil {
		return nil, errors.New("missing widget")
	}
	if strings.Contains(w.ID, "/") {
		return nil, fmt.Errorf("widget %q: an ID cannot contain a slash", w.ID)
	}
	g := &gameui.Widget{ID: gameui.ID(w.ID), Box: gameui.Box{Anchors: rect(w.Anchors), Offsets: rect(w.Offsets)},
		Layout: w.Layout, Width: w.Width, Height: w.Height, Aspect: w.Aspect,
		Binding: w.Binding, Style: w.Style, Action: gameui.Action(w.Action), Disabled: w.Disabled,
		Use: w.Use, Bind: w.Bind}
	if w.Text != "" {
		g.Text = c.localize(w.Text)
	}
	if c.component != "" && (w.Meter != "" || w.Grid != nil) {
		return nil, fmt.Errorf("widget %q in component %q: meters and grids work only outside components", w.ID, c.component)
	}
	if w.Meter != "" {
		v, ok := c.values[w.Meter]
		if !ok {
			return nil, fmt.Errorf("widget %q: unknown meter binding %q", w.ID, w.Meter)
		}
		f, err := Fraction(v)
		if err != nil {
			return nil, fmt.Errorf("widget %q: meter %q: %w", w.ID, w.Meter, err)
		}
		part := func(name string, right float64) *gameui.Widget {
			p := &gameui.Widget{ID: gameui.ID(w.ID + "/" + name), Box: gameui.Fill(0)}
			p.Box.Anchors.Right = right
			return p
		}
		if f > 0 {
			fill := part("fill", f)
			fill.Style = cmp.Or(w.Style, game.MeterFill)
			g.Children = append(g.Children, fill)
		}
		if w.Text != "" || w.Binding != "" {
			value := part("value", 1)
			value.Text, value.Binding, value.Style = g.Text, g.Binding, game.Value
			g.Children = append(g.Children, value)
		}
		g.Text, g.Binding, g.Style = "", "", game.Meter
	}
	if gr := w.Grid; gr != nil {
		items, ok := c.lists[gr.Items]
		if !ok {
			return nil, fmt.Errorf("widget %q: unknown list binding %q", w.ID, gr.Items)
		}
		if gr.Cols < 1 || gr.Rows < 1 || gr.Cols*gr.Rows > 256 || !(gr.Gap >= 0) || !(gr.Cell >= 0) {
			return nil, fmt.Errorf("widget %q: grid needs 1 to 256 cells, and a gap and cell of zero or more", w.ID)
		}
		g.Layout.Kind, g.Layout.Columns, g.Layout.Gap = gameui.Grid, gr.Cols, gr.Gap
		cell := cmp.Or(gr.Cell, DefaultCell)
		for i := range gr.Cols * gr.Rows {
			field := fmt.Sprintf("%s.%d", gr.Items, i)
			if _, dup := c.values[field]; !dup {
				c.built.Fields = append(c.built.Fields, field)
				c.values[field] = ""
				if i < len(items) {
					c.values[field] = items[i]
				}
			}
			g.Children = append(g.Children, &gameui.Widget{
				ID:      gameui.ID(fmt.Sprintf("%s/%d", w.ID, i)),
				Binding: field, Style: cmp.Or(gr.Style, game.Slot),
				Width: gameui.Size{Min: cell}, Height: gameui.Size{Mode: gameui.SizeFill, Min: cell},
			})
		}
	}
	for _, child := range w.Children {
		cg, err := c.widget(child)
		if err != nil {
			return nil, err
		}
		g.Children = append(g.Children, cg)
	}
	return g, nil
}

// Fraction reads a meter value: "a / b", "a/b", "75%" or "0.75", clamped
// to 0..1.
func Fraction(v string) (float64, error) {
	v = strings.TrimSpace(v)
	var f float64
	var err error
	if num, den, ok := strings.Cut(v, "/"); ok {
		var a, b float64
		a, err = strconv.ParseFloat(strings.TrimSpace(num), 64)
		if err == nil {
			b, err = strconv.ParseFloat(strings.TrimSpace(den), 64)
		}
		if err == nil && b <= 0 {
			err = errors.New("zero or negative maximum")
		}
		f = a / b
	} else if p, ok := strings.CutSuffix(v, "%"); ok {
		f, err = strconv.ParseFloat(strings.TrimSpace(p), 64)
		f /= 100
	} else {
		f, err = strconv.ParseFloat(v, 64)
	}
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, fmt.Errorf("value %q is not a fraction, percentage or a / b", v)
	}
	return min(1, max(0, f)), nil
}
