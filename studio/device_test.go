package studio

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/trogonengine/core/contracts/platform"
	"github.com/trogonengine/ui/core/gridview"
	"github.com/trogonengine/ui/geometry"
	"github.com/trogonengine/ui/screen/designer"
)

func demoDesigner(t *testing.T) layoutAuthor {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(filepath.Join(root, "ui"), os.DirFS("../examples/minimal/screens")); err != nil {
		t.Fatal(err)
	}
	copyFile(t, "../examples/minimal/screens/lists.screen", filepath.Join(root, "ui", "settings.screen"))
	a, _, err := designStudio(t, root, false)
	if err != nil {
		t.Fatal(err)
	}
	a.s.paint(a.size)
	a.key(keyCanvas)
	if !a.s.design.on || a.s.design.s == nil {
		t.Fatal(a.s.status)
	}
	return a
}

func TestDesignDevices(t *testing.T) {
	a := demoDesigner(t)
	d := &a.s.design
	for _, name := range []string{"ui/lists.screen", "ui/trail.screen"} {
		a.clickScreenTab(name)
		for _, tc := range []struct{ w, h, scale float32 }{
			{1280, 720, 1}, {1280, 720, 1.25}, {1280, 720, 1.5}, {1280, 720, 1.75}, {1280, 720, 2}, {1280, 720, 2.5}, {1280, 720, 3},
			{3840, 2160, 2}, {1080, 2340, 3}, {844, 390, 1}, {390, 844, 1}, {800, 600, 2}, {800, 600, 3}, {1024, 768, 1.25}, {960, 600, 1},
		} {
			d.s.SetDevice(designer.Device{Pixels: geometry.Sz(tc.w, tc.h), Scale: tc.scale})
			if err := d.s.Err(); err != nil {
				t.Fatal(name, tc, err)
			}
			for _, p := range d.s.Problems() {
				t.Errorf("%s %v: %s %s", name, tc, p.Node.Type, p.Text)
			}
			if d.s.Edited() {
				t.Fatal("preview edited file")
			}
			if name == "ui/trail.screen" && tc.w == 1280 {
				want := map[float32]int{1: 5, 1.5: 3, 2: 2, 3: 1}[tc.scale]
				if want == 0 {
					continue
				}
				cards := d.s.File().Root.Kids()[1].Kids()[0].Kids()
				y := d.s.Rect(cards[0]).Min.Y
				for i, card := range cards {
					if (d.s.Rect(card).Min.Y == y) != (i < want) {
						t.Fatalf("expected %d cards on the first row at %v", want, tc)
					}
				}
			}
		}
	}
}

func TestDesignDisplayChange(t *testing.T) {
	a := demoDesigner(t)
	d := &a.s.design
	initial := d.s.Text()
	a.s.displayScale = 2
	a.s.paintAt(a.size, a.size.Mul(2))
	if d.s.Size() != geometry.Sz(640, 360) || d.editor.ScaleFactor() != 2 {
		t.Fatal(d.s.Size(), d.editor.ScaleFactor())
	}
	a.key(keyPlay)
	if d.live == nil {
		t.Fatal(a.s.status)
	}
	a.s.paint(a.size)
	tile := func() *gridview.Widget {
		g := find[*gridview.Widget](a)
		if len(g) != 1 {
			t.Fatal(len(g))
		}
		return g[0]
	}
	if d.live.ScaleFactor() != 2 || tile().ScreenBounds().Width() != 276 {
		t.Fatal(d.live.ScaleFactor(), tile().ScreenBounds())
	}
	b := tile().ScreenBounds()
	a.click(d.live.at.Min.Add(image.Pt(int((b.Min.X+30)*2), int((b.Min.Y+20)*2))))
	if tile().AccessibilityValue() != "Item 1 of 15 selected" {
		t.Fatal("2x pointer missed", tile().AccessibilityValue())
	}
	a.s.displayScale = 1
	a.s.paint(a.size)
	if d.live.ScaleFactor() != 1 || tile().ScreenBounds().Width() != 536 {
		t.Fatal(d.live.ScaleFactor(), tile().ScreenBounds())
	}
	a.key(platform.KeyEscape)
	d.s.SetDevice(designer.Device{Pixels: geometry.Sz(1920, 1080), Scale: 1.5})
	a.clickScreenTab("ui/trail.screen")
	if d.s.PixelRatio() != 1.5 || d.s.Size() != geometry.Sz(1280, 720) {
		t.Fatal("lost preview device", d.s.Device())
	}
	a.clickScreenTab("ui/settings.screen")
	if d.s.Text() != initial || d.s.Edited() {
		t.Fatal("preview changed the screen")
	}
}
