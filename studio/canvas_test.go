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
	if src != "" {
		copyFile(t, src, filepath.Join(root, name))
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
// name=sample, widgets added with Ctrl keys into panels that line them up
// and grow with them, sizes and padding typed or stepped in the inspector,
// order changed by dragging and arrows, and text bound by name. A text that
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

	widget := func(id string) *screens.Widget {
		t.Helper()
		w, _ := ed.Doc().Find(id)
		if w == nil {
			t.Fatal("no widget", id)
		}
		return w
	}
	order := func(id string) (out string) {
		for _, c := range widget(id).Children {
			out += c.ID + " "
		}
		return strings.TrimSpace(out)
	}

	// The health panel: a caption over a meter with its value.
	a.key(platform.KeyN, true, 1)
	a.set("id", "health")
	a.drag("health", -16, -16, false)
	if o := a.offsets("health"); o != [4]float64{} {
		t.Fatal("health", o)
	}
	a.click("screen/width", 0, 1)
	a.enter("hug, min 340")
	a.click("screen/padding", 0, 1)
	a.enter("16 12")
	if w := widget("health"); w.Width != (gameui.Size{Mode: gameui.SizeHug, Min: 340}) || w.Layout.Padding != (gameui.Insets{Left: 16, Top: 12, Right: 16, Bottom: 12}) {
		t.Fatal("typed size", w.Width, w.Layout)
	}
	a.key(platform.KeyM, true, 1)
	a.set("id", "health_meter")
	if w := widget("health_meter"); w.Meter != "hp" || w.Height != (gameui.Size{Min: 24}) {
		t.Fatal("meter", w)
	}
	a.set("binding", "hp")
	a.selectWidget("health")
	a.key(platform.KeyL, true, 1)
	a.set("id", "health_label")
	a.set("text", "hud.health")
	a.key(platform.KeyUp, false, 1)
	if got := order("health"); got != "health_label health_meter" {
		t.Fatal("order", got)
	}
	// A text and a binding conflict: the panel shows it and Play refuses.
	a.selectWidget("health_meter")
	a.set("text", "hud.health")
	a.set("meter", "hp")
	a.selectWidget("health_label")
	a.set("binding", "hp")
	if r := s.ui.check(); r.Err == nil || !strings.Contains(r.Err.Error(), `"health_label"`) {
		t.Fatal("conflict not reported", r.Err)
	}
	a.key(keyPlay, false, 1)
	if s.ui.play != nil || !strings.Contains(s.status, "fix the screen before Play") || !strings.Contains(s.status, "health_label") {
		t.Fatal("Play", s.status)
	}
	a.set("binding", "")
	a.selectWidget("health_meter")
	a.set("text", "")
	if r := s.ui.check(); r.Err != nil {
		t.Fatal(r.Err)
	}

	// The inventory: a panel anchored bottom right with a title, a grid
	// bound to inventory.slots and a button.
	a.selectWidget("screen")
	a.key(platform.KeyN, true, 1)
	a.set("id", "inventory")
	a.click("screen/anchors", 1, 8)
	a.click("screen/right", 0, 1)
	a.enter("0")
	a.click("screen/bottom", 0, 1)
	a.enter("0")
	if w := widget("inventory"); w.Anchors != [4]float64{1, 1, 1, 1} || w.Offsets[2] != 0 || w.Offsets[3] != 0 {
		t.Fatal("anchors", w.Anchors, w.Offsets)
	}
	a.key(platform.KeyB, true, 1)
	a.set("id", "use_item")
	a.set("text", "hud.use_item")
	a.set("action", "inventory.use")
	a.selectWidget("inventory")
	a.key(platform.KeyG, true, 1)
	a.set("id", "slots")
	if w := widget("slots"); w.Grid == nil || w.Grid.Items != "inventory.slots" || w.Grid.Cols != 4 || w.Grid.Rows != 2 {
		t.Fatal("grid", w)
	}
	a.selectWidget("inventory")
	a.key(platform.KeyL, true, 1)
	a.set("id", "inventory_title")
	a.set("text", "hud.inventory")
	a.set("style", "title")
	a.key(platform.KeyUp, false, 2)
	if got := order("inventory"); got != "inventory_title use_item slots" {
		t.Fatal("order", got)
	}
	// Dropping the button below the grid swaps the two, as one undo step.
	was := ed.Records()
	a.drag("use_item", 0, 240, false)
	if got := order("inventory"); got != "inventory_title slots use_item" || ed.Records() != was+1 {
		t.Fatal("drop", got, ed.Records()-was, s.status)
	}
	// The panel hugs all of it and keeps its corner.
	in, full := a.item("inventory"), a.item("screen")
	if in.Max != full.Max || !a.item("slots").In(in) || !a.item("use_item").In(in) {
		t.Fatal("inventory", in, full)
	}
	a.selectWidget("inventory")
	for _, step := range []string{"row", "grid", "column"} {
		for widget("inventory").Layout.Kind.String() != step {
			a.click("screen/direction", 1, 1)
		}
	}
	// A grid that was a row and a stack on the way still grows with its items.
	if w := widget("slots"); w.Width.Mode != gameui.SizeAuto || w.Height.Mode != gameui.SizeAuto {
		t.Fatal("grid frozen", w.Width, w.Height)
	}
	a.drag("use_item", 0, 20, true)
	if h := widget("use_item").Height; h.Mode != gameui.SizeFixed || h.Value < 40 {
		t.Fatal("resize", h)
	}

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
		track := a.item("health_meter/fill")
		c := s.layer.RGBAAt((track.Min.X+track.Max.X)/2, track.Max.Y-3)
		if c.R < 150 || c.G > 120 {
			t.Fatal("meter not painted", screens.Aspects[i].Name, c)
		}
		if it, _ := s.ui.frame.Lookup("slots/1"); it.Text != "Shield" {
			t.Fatal("slot", it)
		}
	}
	s.ui.aspect = 0
	f := s.ui.frame
	track, _ := f.Lookup("health_meter")
	fill, _ := f.Lookup("health_meter/fill")
	if got, want := fill.Bounds.Right-fill.Bounds.Left, .75*(track.Bounds.Right-track.Bounds.Left); math.Abs(got-want) > 1e-9 {
		t.Fatal("meter fraction", got, want)
	}

	// Undo of a move, by key and by drag, restores the screen exactly.
	for _, move := range []func(){
		func() { a.key(platform.KeyUp, false, 1) },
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
	if o := a.offsets("health"); o != [4]float64{} {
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

func TestParseSize(t *testing.T) {
	for text, want := range map[string]gameui.Size{
		"240": gameui.Fixed(240), "hug": gameui.Hug(), "Fill 2": gameui.Grow(2), "auto, min 40": {Min: 40},
		"hug, min 120, max 300": {Mode: gameui.SizeHug, Min: 120, Max: 300}, "fill min 10 max 20": {Mode: gameui.SizeFill, Min: 10, Max: 20},
	} {
		got, err := parseSize(text)
		if err != nil || got != want {
			t.Errorf("%q: %+v, %v", text, got, err)
		}
		if again, err := parseSize(sizeText(got)); err != nil || again != got {
			t.Errorf("%q shows as %q, which reads as %+v", text, sizeText(got), again)
		}
	}
	for _, text := range []string{"", "wide", "-4", "hug min 9 max 3", "NaN"} {
		if s, err := parseSize(text); err == nil {
			t.Errorf("%q accepted as %+v", text, s)
		}
	}
	for text, want := range map[string]gameui.Insets{"8": {Left: 8, Top: 8, Right: 8, Bottom: 8}, "16, 12": {Left: 16, Top: 12, Right: 16, Bottom: 12}, "1 2 3 4": {Left: 1, Top: 2, Right: 3, Bottom: 4}} {
		if got, err := insets(text); err != nil || got != want {
			t.Error(text, got, err)
		}
	}
	for _, text := range []string{"", "1 2 3", "-1", "x"} {
		if _, err := insets(text); err == nil {
			t.Errorf("%q accepted", text)
		}
	}
}
