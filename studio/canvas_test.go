package studio

import (
	"bytes"
	"errors"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/trogonengine/core"
	"github.com/trogonengine/core/contracts/platform"
	store "github.com/trogonengine/core/world"
	"github.com/trogonengine/editor/document"
	"github.com/trogonengine/editor/screens"
	"github.com/trogonengine/gameui"
)

// screenAuthor drives Studio's screen view the way a person does: keys,
// typed text, clicks on the inspector and drags on the canvas.
type screenAuthor struct {
	t    *testing.T
	s    *studio
	size image.Point
}

func (a screenAuthor) key(key platform.Key, ctrl bool, times int) {
	for range times {
		a.s.execute(key, ctrl)
		a.s.paint(a.size)
	}
}

// enter types text into the open entry and presses Enter.
func (a screenAuthor) enter(text string) {
	a.t.Helper()
	if a.s.ui.entry == nil {
		a.t.Fatal("no entry open", a.s.status)
	}
	a.s.execute(platform.KeyBackspace, false) // clear the old value
	for _, r := range text {
		a.s.typeRune(r)
	}
	a.key(platform.KeyEnter, false, 1)
}

// click presses the panel button called field, step -1 or 1 for -/+.
func (a screenAuthor) click(field string, step, times int) {
	a.t.Helper()
	for range times {
		a.s.paint(a.size)
		i := -1
		for j, b := range a.s.buttons {
			if b.field == field && b.step == step {
				i = j
			}
		}
		if i < 0 {
			a.t.Fatal("no button", field, step, a.s.status)
		}
		a.s.hit(a.s.buttons[i].bounds.Min.Add(image.Pt(3, 3)), a.size, false)
		a.s.paint(a.size)
	}
}

// set types a property of the selected widget.
func (a screenAuthor) set(prop, value string) {
	a.t.Helper()
	a.click("screen/"+prop, 0, 1)
	a.enter(value)
	if w, _ := a.s.ui.ed.Doc().Find(a.s.ui.selected); prop != "id" && (w == nil || w.Get(screens.Property(prop)) != value) {
		a.t.Fatal("set", prop, value, a.s.status)
	}
}

func (a screenAuthor) selectWidget(id string) {
	a.t.Helper()
	a.click("widget/"+id, 0, 1)
	if a.s.ui.selected != id {
		a.t.Fatal("select", id, a.s.ui.selected)
	}
}

// item returns a widget's rectangle on the canvas, in overlay pixels.
func (a screenAuthor) item(id string) image.Rectangle {
	a.t.Helper()
	a.s.paint(a.size)
	it, ok := a.s.ui.frame.Lookup(gameui.ID(id))
	if !ok {
		a.t.Fatal("not on the canvas", id)
	}
	return a.s.ui.pixels(it.Bounds)
}

// drag moves the widget id by dx, dy logical units on the canvas, or
// resizes it from its grip.
func (a screenAuthor) drag(id string, dx, dy float64, resize bool) {
	a.t.Helper()
	r := a.item(id)
	from := r.Min.Add(image.Pt(3, 3)) // clear of the children
	if resize {
		a.selectWidget(id)
		from = r.Max.Sub(image.Pt(3, 3))
	}
	a.s.hit(from, a.size, false)
	if a.s.ui.drag == nil || a.s.ui.drag.id != id || a.s.ui.drag.resize != resize {
		a.t.Fatal("no drag of", id, a.s.ui.selected)
	}
	scale := a.s.ui.frame.Viewport().Scale
	to := from.Add(image.Pt(int(math.Round(dx*scale)), int(math.Round(dy*scale))))
	a.s.dragWidget(to.Sub(image.Pt(5, 5)))
	a.s.dragWidget(to)
	a.s.release()
	a.s.paint(a.size)
}

func (a screenAuthor) offsets(id string) [4]float64 {
	a.t.Helper()
	w, _ := a.s.ui.ed.Doc().Find(id)
	if w == nil {
		a.t.Fatal("no widget", id)
	}
	return w.Offsets
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(to), 0o755)
	}
	if err == nil {
		err = os.WriteFile(to, data, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// screenStudio opens Studio on a fresh project with the marker scene, the
// example catalogues and the screen at name, copied from src if given.
func screenStudio(t *testing.T, root, name, src string, recover bool) (*studio, error) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, "marker.scene")); err != nil {
		for _, suffix := range []string{"", ".meta"} {
			copyFile(t, "../examples/minimal/scenes/marker.scene"+suffix, filepath.Join(root, "marker.scene"+suffix))
		}
		for _, l := range []string{"en.json", "de.json"} {
			copyFile(t, "../examples/minimal/locale/"+l, filepath.Join(root, "locale", l))
		}
	}
	path := filepath.Join(root, name)
	if src != "" {
		copyFile(t, src, path)
	} else if _, err := os.Stat(path); err != nil {
		// Without a file, Studio starts a screen of package ui/screen.
		data, err := screens.New().Marshal()
		if err == nil {
			err = os.MkdirAll(filepath.Dir(path), 0o755)
		}
		if err == nil {
			err = os.WriteFile(path, data, 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	app := core.NewApp(store.New(), previewTypes{})
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Shutdown() })
	s := &studio{root: root, path: "marker.scene", screenPath: name, recover: recover}
	return s, s.Init(app)
}

// TestAuthorScreen authors a HUD with a health meter and an inventory grid
// in Studio, from an empty screen, without code: fields typed as
// name=sample, widgets added with Ctrl keys, placed by dragging, resizing
// and arrows, anchored with the inspector and bound by name. A text that
// conflicts with a binding fails to compile and Play refuses it until the
// text is cleared. The finished screen passes every check: the safe area
// at 16:9, 21:9 and 4:3, and label fit at 1× and 1.5× in English, the
// pseudo-locale and German. Undo restores a move exactly; Play edits only
// a copy; save and reopen keep the layout digest.
func TestAuthorScreen(t *testing.T) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	s, err := screenStudio(t, root, "screens/hud.screen", "", false)
	must(err)
	a := screenAuthor{t: t, s: s, size: logical(1920, 1200, 1)}
	a.key(keyCanvas, false, 1)
	if !s.ui.on || s.ui.selected != "screen" {
		t.Fatal("screen view", s.status)
	}
	ed := s.ui.ed

	// Fields, typed as name=sample.
	a.key(platform.KeyF, true, 1)
	a.enter("hp=75 / 100")
	a.key(platform.KeyF, true, 1)
	a.enter("inventory.slots[]=Sword,Shield,Potion,,Key")
	if f, ok := ed.Doc().Field("inventory.slots"); !ok || !f.List || len(f.Items) != 5 {
		t.Fatal("fields", ed.Doc().Fields, s.status)
	}

	// The health meter: a panel with a caption, a meter and the value.
	a.key(platform.KeyN, true, 1)
	a.set("id", "health")
	a.drag("health", -16, -16, false)
	a.drag("health", 40, -28, true)
	if o := a.offsets("health"); o != [4]float64{0, 0, 360, 92} {
		t.Fatal("health", o)
	}
	a.key(platform.KeyL, true, 1)
	a.set("id", "health_label")
	a.set("text", "hud.health")
	a.key(platform.KeyUp, false, 3)
	a.selectWidget("health")
	a.key(platform.KeyM, true, 1)
	a.set("id", "health_fill")
	if w, _ := ed.Doc().Find("health_fill"); w.Meter != "hp" || w.Style != "meter.fill" {
		t.Fatal("meter", w)
	}
	a.key(platform.KeyDown, false, 8)
	a.drag("health_fill", 72, 12, true)
	a.selectWidget("health")
	a.key(platform.KeyL, true, 1)
	a.set("id", "health_value")
	a.set("binding", "hp")
	// "Label" and the binding conflict: the panel shows it and Play refuses.
	if r := s.ui.check(); r.Err == nil || !strings.Contains(r.Err.Error(), `"health_value"`) {
		t.Fatal("conflict not reported", r.Err)
	}
	a.key(keyPlay, false, 1)
	if s.ui.play != nil || !strings.Contains(s.status, "fix the screen before Play") || !strings.Contains(s.status, "health_value") {
		t.Fatal("Play", s.status)
	}
	a.set("text", "")
	a.set("style", "value")
	a.key(platform.KeyDown, false, 8)
	if r := s.ui.check(); r.Err != nil {
		t.Fatal(r.Err)
	}

	// The inventory: a panel anchored bottom right, a title, a grid bound
	// to inventory.slots and a button.
	a.selectWidget("screen")
	a.key(platform.KeyN, true, 1)
	a.set("id", "inventory")
	a.drag("inventory", 120, 208, true)
	a.click("screen/anchors", 1, 8)
	if w, _ := ed.Doc().Find("inventory"); w.Anchors != [4]float64{1, 1, 1, 1} || w.Offsets != [4]float64{16 - 1728, 16 - 972, 456 - 1728, 344 - 972} {
		t.Fatal("anchors keep the rectangle", w.Anchors, w.Offsets)
	}
	a.drag("inventory", 1272, 628, false)
	if o := a.offsets("inventory"); o != [4]float64{-440, -328, 0, 0} {
		t.Fatal("inventory", o)
	}
	a.key(platform.KeyL, true, 1)
	a.set("id", "inventory_title")
	a.set("text", "hud.inventory")
	a.set("style", "title")
	a.drag("inventory_title", 200, 8, true)
	a.selectWidget("inventory")
	a.key(platform.KeyG, true, 1)
	a.set("id", "slots")
	if w, _ := ed.Doc().Find("slots"); w.Grid == nil || w.Grid.Items != "inventory.slots" || w.Grid.Cols != 4 || w.Grid.Rows != 2 {
		t.Fatal("grid", w)
	}
	a.key(platform.KeyDown, false, 14)
	a.drag("slots", 92, 44, true)
	a.selectWidget("inventory")
	a.key(platform.KeyB, true, 1)
	a.set("id", "use_item")
	a.set("text", "hud.use_item")
	a.set("action", "inventory.use")
	a.drag("use_item", 192, 0, true)
	a.drag("use_item", 0, 260, false)

	report := s.ui.check()
	if !report.OK() {
		t.Fatal("checks", report.Err, report.Problems)
	}
	if len(s.ui.locales) != 3 {
		t.Fatal("locales", len(s.ui.locales))
	}
	for _, b := range s.buttons {
		if strings.HasPrefix(b.field, "problem/") {
			t.Fatal("problem shown", b.field)
		}
	}
	// The preview paints the meter three quarters full with sample values,
	// and the slots with the list's items.
	for i := range screens.Aspects {
		s.ui.aspect = i
		track := a.item("health_fill")
		c := s.layer.RGBAAt((track.Min.X+track.Max.X)/2, (track.Min.Y+track.Max.Y)/2)
		if c.R < 150 || c.G > 120 {
			t.Fatal("meter not painted", screens.Aspects[i].Name, c)
		}
		if it, _ := s.ui.frame.Lookup("slots/1"); it.Text != "Shield" {
			t.Fatal("slot", it)
		}
	}
	s.ui.aspect = 0
	full := a.offsets("health_fill")
	if full != [4]float64{16, 48, 328, 80} {
		t.Fatal("meter box", full)
	}
	f := s.ui.frame
	fill, _ := f.Lookup("health_fill")
	if got, want := fill.Bounds.Right-fill.Bounds.Left, .75*312*f.Viewport().Scale; math.Abs(got-want) > 1e-9 {
		t.Fatal("meter fraction", got, want)
	}

	// Undo of a move, by key and by drag, restores the screen exactly.
	for _, move := range []func(){
		func() { a.key(platform.KeyRight, false, 1) },
		func() { a.drag("inventory", -40, 12, false) },
	} {
		before, err := ed.Snapshot()
		must(err)
		records := ed.Records()
		move()
		moved, err := ed.Snapshot()
		must(err)
		if bytes.Equal(before, moved) || ed.Records() != records+1 {
			t.Fatal("move is one step", ed.Records()-records)
		}
		a.key(platform.KeyZ, true, 1)
		after, err := ed.Snapshot()
		must(err)
		if !bytes.Equal(before, after) {
			t.Fatalf("undo\n%s\n%s", before, after)
		}
		a.key(platform.KeyY, true, 1)
		redone, err := ed.Snapshot()
		must(err)
		if !bytes.Equal(moved, redone) {
			t.Fatal("redo")
		}
		a.key(platform.KeyZ, true, 1)
	}

	// Play runs a copy: drags and adds change only it, focus and Enter
	// reach the button, document commands are refused, and Stop leaves
	// the authored screen, its journal and the disk as they were.
	authored, err := ed.Snapshot()
	must(err)
	records, revision := ed.Records(), ed.Revision()
	disk, err := os.ReadFile(filepath.Join(root, "screens/hud.screen"))
	must(err)
	a.key(keyPlay, false, 1)
	if s.ui.play == nil {
		t.Fatal("Play", s.status)
	}
	a.drag("health", 80, 40, false)
	if w, _ := s.ui.play.doc.Find("health"); w.Offsets[0] != 80 {
		t.Fatal("copy not moved", w.Offsets)
	}
	a.key(platform.KeyN, true, 1)
	a.key(platform.KeyS, true, 1)
	if !strings.Contains(s.status, "stop Play") {
		t.Fatal("document command during Play", s.status)
	}
	a.key(platform.KeyDown, false, 1)
	a.key(platform.KeyEnter, false, 1)
	if !strings.Contains(s.status, "inventory.use from use_item") {
		t.Fatal("activate", s.status)
	}
	a.key(keyPlay, false, 1)
	after, err := ed.Snapshot()
	must(err)
	now, err := os.ReadFile(filepath.Join(root, "screens/hud.screen"))
	must(err)
	if s.ui.play != nil || !bytes.Equal(authored, after) || ed.Records() != records || ed.Revision() != revision || !bytes.Equal(disk, now) {
		t.Fatal("Play changed the authored screen")
	}
	if o := a.offsets("health"); o != [4]float64{0, 0, 360, 92} {
		t.Fatal("health after Stop", o)
	}

	// A crash keeps the unsaved screen only for -recover.
	loc := s.ui.locales[0]
	digest, err := screens.Digest(ed.Doc(), loc)
	must(err)
	if _, err := screenStudio(t, root, "screens/hud.screen", "", false); !errors.Is(err, document.ErrRecovery) {
		t.Fatal("unsaved journal", err)
	}
	r, err := screenStudio(t, root, "screens/hud.screen", "", true)
	must(err)
	if got, _ := screens.Digest(r.ui.ed.Doc(), loc); got != digest {
		t.Fatal("recovered digest")
	}
	must(r.ui.ed.Close())
	must(r.scene.Document.Close())

	// Save, reopen in a new app: the same layout digest and checks.
	a.key(platform.KeyS, true, 1)
	if ed.Dirty() || !strings.Contains(s.status, "Saved") {
		t.Fatal("save", s.status)
	}
	must(ed.Close())
	must(s.scene.Document.Close())
	r, err = screenStudio(t, root, "screens/hud.screen", "", false)
	must(err)
	if got, _ := screens.Digest(r.ui.ed.Doc(), loc); got != digest || r.ui.ed.Dirty() {
		t.Fatal("reopened digest", got, digest)
	}
	if !screens.Check(r.ui.ed.Doc(), r.ui.locales).OK() {
		t.Fatal("reopened checks")
	}
}

// TestScreenProblems shows the checks of a bad screen in the panel by
// widget ID, selects the widget when its problem is clicked, and refuses
// Play for a component cycle.
func TestScreenProblems(t *testing.T) {
	root := t.TempDir()
	s, err := screenStudio(t, root, "screens/bad.screen", "../screens/testdata/bad.screen", false)
	if err != nil {
		t.Fatal(err)
	}
	a := screenAuthor{t: t, s: s, size: logical(1920, 1200, 1)}
	a.key(keyCanvas, false, 1)
	for _, field := range []string{"problem/banner/outside safe area", "problem/tag/text overflow", "problem/badge_value/text clipped", "problem/corner/outside safe area"} {
		a.click(field, 0, 1)
		if want := strings.Split(field, "/")[1]; s.ui.selected != want || !strings.HasPrefix(s.status, want+": ") {
			t.Fatal(field, s.ui.selected, s.status)
		}
	}
	// Layout problems do not block Play; compile errors do.
	a.key(keyPlay, false, 1)
	if s.ui.play == nil {
		t.Fatal("Play", s.status)
	}
	a.key(keyPlay, false, 1)

	c, err := screenStudio(t, root, "screens/cycle.screen", "../screens/testdata/cycle.screen", false)
	if err != nil {
		t.Fatal(err)
	}
	a = screenAuthor{t: t, s: c, size: a.size}
	a.key(keyCanvas, false, 1)
	a.key(keyPlay, false, 1)
	if c.ui.play != nil || !strings.Contains(c.status, "cyclic component reference") {
		t.Fatal("cycle", c.status)
	}
	if c.ui.problem == "" {
		t.Fatal("canvas laid out a cycle")
	}
}
