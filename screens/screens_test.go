package screens

import (
	"bytes"
	"errors"
	"image"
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
		f, err := d.Layout(d.Viewport(1920, 1080), l[c.loc])
		must(t, err)
		ps := textProblems(f, c.scale)
		if !slices.ContainsFunc(ps, func(p Problem) bool { return p.Widget == "tag" && p.Kind == "text overflow" }) {
			t.Fatal(l[c.loc].Name, c.scale, ps)
		}
	}
	f, err := d.Layout(d.Viewport(1920, 1080), locales(t, "testdata")[0])
	must(t, err)
	if slices.ContainsFunc(textProblems(f, 1), func(p Problem) bool { return p.Widget == "tag" }) {
		t.Fatal("English at 1× fits")
	}
}

// An unknown binding and a component cycle fail to compile, naming the
// widget or the cycle.
func TestCompileErrors(t *testing.T) {
	d := load(t, "../examples/minimal/screens/hud.screen")
	w, _ := d.Find("health_value")
	w.Binding = "hpp"
	if r := Check(d, nil); r.Err == nil || !strings.Contains(r.Err.Error(), `"health_value"`) || !strings.Contains(r.Err.Error(), "hpp") {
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

// The meter's filled width follows its field, and the preview paints it.
func TestMeterAndRender(t *testing.T) {
	d := load(t, "../examples/minimal/screens/hud.screen")
	loc := locales(t, "../examples/minimal/locale")[0]
	f, err := d.Layout(d.Viewport(1920, 1080), loc)
	must(t, err)
	track, _ := f.Lookup("health_track")
	fill, _ := f.Lookup("health_fill")
	if w := fill.Bounds.Right - fill.Bounds.Left; w != .75*(track.Bounds.Right-track.Bounds.Left) {
		t.Fatal(w)
	}
	for _, id := range []gameui.ID{"slots/0", "slots/7"} {
		if item, ok := f.Lookup(id); !ok || (id == "slots/0") != (item.Text == "Sword") {
			t.Fatal(id, item)
		}
	}
	d.Fields[0].Sample = "0 / 100"
	f, err = d.Layout(d.Viewport(1920, 1080), loc)
	must(t, err)
	if _, ok := f.Lookup("health_fill"); ok {
		t.Fatal("an empty meter is left out")
	}
	d.Fields[0].Sample = "75 / 100"
	img, _, err := Render(d, Preview{Width: 1920, Height: 1080, Locale: loc})
	must(t, err)
	// The fill is red three quarters of the way along the track, and dark
	// past it.
	at := func(x, y float64) [4]uint8 {
		c := img.RGBAAt(int(x), int(y))
		return [4]uint8{c.R, c.G, c.B, c.A}
	}
	scale := 1.0
	x0, y := (96+12)*scale, (54+44)*scale
	if c := at(x0+.5*336*scale, y); c[0] < 150 || c[1] > 120 {
		t.Fatal("fill", c)
	}
	if c := at(x0+.9*336*scale, y); c[0] > 40 {
		t.Fatal("track", c)
	}
	// Labels have ink.
	lit := 0
	label := image.Rect(int((96+12)*scale), int((54+4)*scale), int((96+100)*scale), int((54+38)*scale))
	for py := label.Min.Y; py < label.Max.Y; py++ {
		for px := label.Min.X; px < label.Max.X; px++ {
			if img.RGBAAt(px, py).G > 150 {
				lit++
			}
		}
	}
	if lit < 20 {
		t.Fatal("no label ink", lit)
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
	if w, _ := e.Doc().Find(id); w.Offsets != [4]float64{29, 14, 269, 34} {
		t.Fatal(w.Offsets)
	}
	// A crash leaves the journal; only recovery replays it.
	must(t, e.Close())
	if _, err := Open(app(t), root, "ui/new.screen", document.Recovery{}); !errors.Is(err, document.ErrRecovery) {
		t.Fatal(err)
	}
	e, err = Open(app(t), root, "ui/new.screen", document.Recovery{Replay: true})
	must(t, err)
	if w, _ := e.Doc().Find(id); w == nil || w.Offsets != [4]float64{29, 14, 269, 34} {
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
	r, _, _ := d.Bounds("inventory")
	for _, p := range Presets {
		must(t, d.SetAnchors("inventory", p.Anchors))
		if got, _, _ := d.Bounds("inventory"); got != r {
			t.Fatal(p.Name, got, r)
		}
	}
	if w, _ := d.Find("inventory"); PresetOf(w.Anchors) != len(Presets)-1 {
		t.Fatal(w.Anchors)
	}
}
