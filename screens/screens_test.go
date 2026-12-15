package screens

import (
	"bytes"
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/trogonengine/core"
	store "github.com/trogonengine/core/world"
	"github.com/trogonengine/editor/document"
	"github.com/trogonengine/gameui"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func load(t *testing.T, path string) *Doc {
	t.Helper()
	data, err := os.ReadFile(path)
	must(t, err)
	d, err := Parse(data)
	must(t, err)
	return d
}

func locales(t *testing.T, dir string) []Locale {
	t.Helper()
	l, err := Locales(os.DirFS(dir))
	must(t, err)
	return l
}

// The example HUD keeps every widget in the safe area at 16:9, 21:9 and
// 4:3 and fits every label at 1× and 1.5× in English, the pseudo-locale
// and German.
func TestExampleHUDPasses(t *testing.T) {
	d := load(t, "../examples/minimal/screens/hud.screen")
	locs := locales(t, "../examples/minimal/locale")
	if names := []string{locs[0].Name, locs[1].Name, locs[2].Name}; !slices.Equal(names, []string{"en", "pseudo", "de"}) {
		t.Fatal(names)
	}
	// The pseudo-locale expands each string by about 40%, German the
	// whole set by more.
	var en, de int
	for _, key := range []string{"hud.health", "hud.inventory", "hud.use_item"} {
		n, pseudo := len([]rune(locs[0].Localize(key))), len([]rune(locs[1].Localize(key)))
		if float64(pseudo) < 1.4*float64(n) {
			t.Fatal(key, n, pseudo)
		}
		en, de = en+n, de+len([]rune(locs[2].Localize(key)))
	}
	if float64(de) < 1.4*float64(en) {
		t.Fatal("German", de, en)
	}
	if r := Check(d, locs); !r.OK() {
		t.Fatal(r.Err, r.Problems)
	}
}

// A deliberately bad screen reports each offending widget by ID: a banner
// that fits 16:9 and 21:9 but not 4:3, a corner panel outside at every
// aspect, a label too narrow for its translation or larger text, and a
// value cut by its parent.
func TestBadFixtureReportsWidgets(t *testing.T) {
	d := load(t, "testdata/bad.screen")
	r := Check(d, locales(t, "testdata"))
	must(t, r.Err)
	got := map[string]Problem{}
	for _, p := range r.Problems {
		got[string(p.Widget)+" "+p.Kind] = p
	}
	for key, want := range map[string]string{
		"banner outside safe area":      "4:3",
		"corner outside safe area":      "16:9",
		"badge_value outside safe area": "16:9",
		"badge_value text clipped":      "16:9",
		"tag text overflow":             "16:9",
	} {
		p, ok := got[key]
		if !ok || p.Aspect != want {
			t.Errorf("%s: got %+v, want aspect %s", key, p, want)
		}
		if !strings.HasPrefix(p.String(), strings.Fields(key)[0]+": ") {
			t.Error(p.String())
		}
	}
	if len(r.Problems) != 5 {
		t.Fatal(r.Problems)
	}
	// "Health" fits the tag in English at 1× but not at 1.5×, and the
	// pseudo-locale and German overflow it at 1×.
	if p := got["tag text overflow"]; p.Locale != "en" || p.Scale != 1.5 {
		t.Fatal(p)
	}
	for _, c := range []struct {
		loc   int
		scale float64
	}{{1, 1}, {2, 1}} {
		l := locales(t, "testdata")
		f, err := d.Layout(d.Viewport(1920, 1080), l[c.loc], c.scale)
		must(t, err)
		ps := textProblems(f, c.scale)
		if !slices.ContainsFunc(ps, func(p Problem) bool { return p.Widget == "tag" && p.Kind == "text overflow" }) {
			t.Fatal(l[c.loc].Name, c.scale, ps)
		}
	}
	f, err := d.Layout(d.Viewport(1920, 1080), locales(t, "testdata")[0], 1)
	must(t, err)
	if slices.ContainsFunc(textProblems(f, 1), func(p Problem) bool { return p.Widget == "tag" }) {
		t.Fatal("English at 1× fits")
	}
}

// An unknown binding and a component cycle fail to compile, naming the
// widget or the cycle.
func TestCompileErrors(t *testing.T) {
	d := load(t, "../examples/minimal/screens/hud.screen")
	w, _ := d.Find("health_meter")
	w.Binding = "hpp"
	if r := Check(d, nil); r.Err == nil || !strings.Contains(r.Err.Error(), `"health_meter/value"`) || !strings.Contains(r.Err.Error(), "hpp") {
		t.Fatal(r.Err)
	}
	w.Binding = "hp"
	w, _ = d.Find("slots")
	w.Grid.Items = "inventory.slot"
	if r := Check(d, nil); r.Err == nil || !strings.Contains(r.Err.Error(), `"slots": unknown list binding`) {
		t.Fatal(r.Err)
	}
	if r := Check(load(t, "testdata/cycle.screen"), nil); r.Err == nil || !strings.Contains(r.Err.Error(), "cyclic component reference") {
		t.Fatal(r.Err)
	}
}

func width(i gameui.Item) float64  { return i.Bounds.Right - i.Bounds.Left }
func height(i gameui.Item) float64 { return i.Bounds.Bottom - i.Bounds.Top }

// The meter's filled width follows its field, and the preview paints it.
func TestMeterAndRender(t *testing.T) {
	d := load(t, "../examples/minimal/screens/hud.screen")
	loc := locales(t, "../examples/minimal/locale")[0]
	f, err := d.Layout(d.Viewport(1920, 1080), loc, 1)
	must(t, err)
	track, _ := f.Lookup("health_meter")
	fill, _ := f.Lookup("health_meter/fill")
	value, _ := f.Lookup("health_meter/value")
	if width(fill) != .75*width(track) || value.Text != "75 / 100" || value.Bounds != track.Bounds {
		t.Fatal(track, fill, value)
	}
	for _, id := range []gameui.ID{"slots/0", "slots/7"} {
		if item, ok := f.Lookup(id); !ok || (id == "slots/0") != (item.Text == "Sword") {
			t.Fatal(id, item)
		}
	}
	d.Fields[0].Sample = "0 / 100"
	f, err = d.Layout(d.Viewport(1920, 1080), loc, 1)
	must(t, err)
	if _, ok := f.Lookup("health_meter/fill"); ok {
		t.Fatal("an empty meter has a fill")
	}
	d.Fields[0].Sample = "75 / 100"
	img, _, err := Render(d, Preview{Width: 1920, Height: 1080, Locale: loc})
	must(t, err)
	// The fill is red three quarters of the way along the track, and dark
	// past it.
	b := track.Bounds
	at := func(x float64) [4]uint8 {
		c := img.RGBAAt(int(b.Left+x*width(track)), int(b.Bottom)-6)
		return [4]uint8{c.R, c.G, c.B, c.A}
	}
	if c := at(.5); c[0] < 150 || c[1] > 120 {
		t.Fatal("fill", c)
	}
	if c := at(.9); c[0] > 40 {
		t.Fatal("track", c)
	}
	// Labels have ink.
	label, _ := f.Lookup("health_label")
	lit := 0
	for y := int(label.Bounds.Top); y < int(label.Bounds.Bottom); y++ {
		for x := int(label.Bounds.Left); x < int(label.Bounds.Right); x++ {
			if img.RGBAAt(x, y).G > 150 {
				lit++
			}
		}
	}
	if lit < 20 {
		t.Fatal("no label ink", lit)
	}
}

// Longer words and larger text make a hugging panel grow from its anchor
// instead of overflowing it.
func TestPanelsGrowWithText(t *testing.T) {
	d := load(t, "../examples/minimal/screens/hud.screen")
	locs := locales(t, "../examples/minimal/locale")
	title, _ := d.Find("inventory_title")
	title.Text = "A title that is much longer than the grid of slots below it"
	var last gameui.Item
	for i, scale := range []float64{1, 1.5} {
		f, err := d.Layout(d.Viewport(1920, 1080), locs[0], scale)
		must(t, err)
		panel, _ := f.Lookup("inventory")
		if panel.Bounds.Right != 1824 || panel.Bounds.Bottom != 1026 {
			t.Fatal("left its corner", panel.Bounds)
		}
		if i > 0 && (width(panel) <= width(last) || height(panel) <= height(last)) {
			t.Fatal("did not grow", last.Bounds, panel.Bounds)
		}
		last = panel
	}
	if r := Check(d, locs); !r.OK() {
		t.Fatal(r.Err, r.Problems)
	}
}

func bounds(t *testing.T, d *Doc, id string) [4]float64 {
	t.Helper()
	r, _, err := d.Bounds(id)
	must(t, err)
	return [4]float64{math.Round(r.Left), math.Round(r.Top), math.Round(r.Right), math.Round(r.Bottom)}
}

// New widgets line up in a new panel, which grows with them.
func TestAddedWidgetsFlow(t *testing.T) {
	d := New()
	panel, err := d.Add("screen", Panel)
	must(t, err)
	before := bounds(t, d, panel)
	if before != [4]float64{112, 70, 352, 134} {
		t.Fatal("empty panel", before)
	}
	var ids []string
	for _, k := range []Kind{Label, Button, Label} {
		id, err := d.Add(panel, k)
		must(t, err)
		ids = append(ids, id)
	}
	if after := bounds(t, d, panel); after[3] < before[3]+40 || after[2] != before[2] {
		t.Fatal("panel", before, after)
	}
	for i, id := range ids[1:] {
		if a, b := bounds(t, d, ids[i]), bounds(t, d, id); b[1] < a[3]+9 || b[0] != a[0] || b[2] != a[2] {
			t.Fatal("not in a column", a, b)
		}
	}
	if r := Check(d, nil); !r.OK() {
		t.Fatal(r.Err, r.Problems)
	}
	// Arrows and drops reorder, and a place past the end is the end.
	must(t, d.Move(ids[0], 0, 4))
	must(t, d.MoveTo(ids[1], 99))
	p, _ := d.Find(panel)
	if got := []string{p.Children[0].ID, p.Children[1].ID, p.Children[2].ID}; !slices.Equal(got, []string{ids[0], ids[2], ids[1]}) {
		t.Fatal(got)
	}
	// Resizing fixes the size that changed and leaves the other alone.
	was := bounds(t, d, ids[1])
	must(t, d.Resize(ids[1], 0, 20))
	w, _ := d.Find(ids[1])
	if now := bounds(t, d, ids[1]); now[3]-now[1] != was[3]-was[1]+20 || w.Height.Mode != gameui.SizeFixed || w.Width.Mode != gameui.SizeAuto {
		t.Fatal(was, now, w.Width, w.Height)
	}
	if err := d.SetAnchors(ids[1], [4]float64{}); err == nil {
		t.Fatal("anchored a widget its panel places")
	}
}

// Changing how a panel arranges its children keeps their order, and going
// back to a stack keeps every one where it is.
func TestSetLayoutKeepsThePicture(t *testing.T) {
	d := load(t, "../examples/minimal/screens/hud.screen")
	ids := []string{"inventory_title", "slots", "use_item"}
	before := map[string][4]float64{}
	for _, id := range append(ids, "inventory") {
		before[id] = bounds(t, d, id)
	}
	w, _ := d.Find("inventory")
	l := w.Layout
	l.Kind = gameui.Stack
	must(t, d.SetLayout("inventory", l))
	for id, want := range before {
		if got := bounds(t, d, id); got != want {
			t.Errorf("%s moved from %v to %v", id, want, got)
		}
	}
	must(t, d.Move("use_item", 0, -400)) // now above the others
	l.Kind = gameui.Column
	must(t, d.SetLayout("inventory", l))
	if w.Children[0].ID != "use_item" || w.Children[1].ID != "inventory_title" {
		t.Error("the column does not follow the placement", w.Children[0].ID)
	}
	l.Kind = gameui.Grid
	must(t, d.SetLayout("inventory", l))
	l.Kind, l.Columns = gameui.Row, w.Layout.Columns
	must(t, d.SetLayout("inventory", l))
	if w.Layout.Columns != 0 || Check(d, nil).Err != nil {
		t.Error("row", w.Layout, Check(d, nil).Err)
	}
	if d.SetLayout("slots", l) == nil || d.SetLayout("health_meter", l) == nil {
		t.Error("a grid or meter lost its parts")
	}
}

// Switching an anchored widget between its box and a size of its own does
// not move it.
func TestSetSizeKeepsPlace(t *testing.T) {
	for _, p := range Presets[:9] {
		d := New()
		id, err := d.Add("screen", Button)
		must(t, err)
		must(t, d.Move(id, 300, 200))
		must(t, d.SetAnchors(id, p.Anchors))
		was := bounds(t, d, id)
		for _, m := range []gameui.Mode{gameui.SizeFixed, gameui.SizeAuto, gameui.SizeHug} {
			must(t, d.SetSize(id, false, gameui.Size{Mode: m}))
			must(t, d.SetSize(id, true, gameui.Size{Mode: m}))
			now := bounds(t, d, id)
			for i := range now {
				if math.Abs(now[i]-was[i]) > 1 {
					t.Fatalf("%s, %v: %v became %v", p.Name, m, was, now)
				}
			}
		}
	}
}

func app(t *testing.T) *core.App {
	a := core.NewApp(store.New())
	must(t, a.Start())
	t.Cleanup(func() { _ = a.Shutdown() })
	return a
}

// Edits are undo steps in the journal. Undo of a move restores the exact
// screen; a save and a reopen give the same layout digest; unsaved edits
// survive a crash only with recovery.
func TestEditorJournal(t *testing.T) {
	root := t.TempDir()
	e, err := Open(app(t), root, "ui/new.screen", document.Recovery{})
	must(t, err)
	if _, err := os.Stat(filepath.Join(root, "ui/new.screen")); err != nil {
		t.Fatal("not created", err)
	}
	var id string
	must(t, e.Edit("Add field", func(d *Doc) error { _, err := d.SetField("hp=40/100"); return err }))
	must(t, e.Edit("Add meter", func(d *Doc) (err error) { id, err = d.Add("screen", Meter); return err }))
	if w, _ := e.Doc().Find(id); w == nil || w.Meter != "hp" {
		t.Fatal(id)
	}
	before, err := e.Snapshot()
	must(t, err)
	records := e.Records()
	must(t, e.Edit("Move", func(d *Doc) error { return d.Move(id, 13, -2) }))
	must(t, e.Edit("Nothing", func(d *Doc) error { return nil }))
	if e.Records() != records+1 {
		t.Fatal("one record per change", e.Records(), records)
	}
	must(t, e.Undo())
	after, err := e.Snapshot()
	must(t, err)
	if !bytes.Equal(before, after) {
		t.Fatalf("undo\n%s\n%s", before, after)
	}
	must(t, e.Redo())
	if w, _ := e.Doc().Find(id); w.Offsets != [4]float64{29, 14, 29, 14} {
		t.Fatal(w.Offsets)
	}
	// A crash leaves the journal; only recovery replays it.
	must(t, e.Close())
	if _, err := Open(app(t), root, "ui/new.screen", document.Recovery{}); !errors.Is(err, document.ErrRecovery) {
		t.Fatal(err)
	}
	e, err = Open(app(t), root, "ui/new.screen", document.Recovery{Replay: true})
	must(t, err)
	if w, _ := e.Doc().Find(id); w == nil || w.Offsets != [4]float64{29, 14, 29, 14} {
		t.Fatal("recovered", w)
	}
	loc := Locale{Name: "en"}
	want, err := Digest(e.Doc(), loc)
	must(t, err)
	must(t, e.Save())
	if e.Dirty() {
		t.Fatal("dirty after save")
	}
	must(t, e.Close())
	e, err = Open(app(t), root, "ui/new.screen", document.Recovery{})
	must(t, err)
	got, err := Digest(e.Doc(), loc)
	must(t, err)
	if got != want {
		t.Fatal("digest", got, want)
	}
	must(t, e.Close())
}

// Changing anchors keeps the rectangle at 16:9.
func TestSetAnchorsKeepsRect(t *testing.T) {
	d := load(t, "../examples/minimal/screens/hud.screen")
	r := bounds(t, d, "inventory")
	for _, p := range Presets {
		must(t, d.SetAnchors("inventory", p.Anchors))
		if got := bounds(t, d, "inventory"); got != r {
			t.Fatal(p.Name, got, r)
		}
	}
	if w, _ := d.Find("inventory"); PresetOf(w.Anchors) != len(Presets)-1 || w.Width.Mode != gameui.SizeAuto {
		t.Fatal(w.Anchors, w.Width)
	}
}
