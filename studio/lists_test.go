package studio

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/trogonengine/core/contracts/platform"
	"github.com/trogonengine/ui/core/gridview"
	"github.com/trogonengine/ui/core/listview"
)

func TestDesignGameLists(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "ui", "settings.screen")
	copyFile(t, "../examples/minimal/screens/lists.screen", path)
	a, _, err := designStudio(t, root, false)
	if err != nil {
		t.Fatal(err)
	}
	a.s.paint(a.size)
	a.key(keyCanvas)
	d := &a.s.design
	if !d.on || d.s.Err() != nil {
		t.Fatal(a.s.status)
	}
	before := d.s.Text()
	a.key(keyPlay)
	if d.live == nil {
		t.Fatal(a.s.status)
	}
	a.step(0)
	lists, grids := find[*listview.Widget](a), find[*gridview.Widget](a)
	if len(lists) != 1 || len(grids) != 1 {
		t.Fatalf("found %d lists and %d grids", len(lists), len(grids))
	}
	list, grid := lists[0], grids[0]
	click := func(x, y float32) {
		k := d.live.ScaleFactor()
		a.click(d.live.at.Min.Add(image.Pt(int(float64(x)*k), int(float64(y)*k))))
	}
	l, g := list.ScreenBounds().Min, grid.ScreenBounds().Min
	click(l.X+40, l.Y+140)
	click(g.X+150, g.Y+87)
	if list.AccessibilityValue() != "Item 4 of 8 selected" || grid.AccessibilityValue() != "Item 5 of 15 selected" {
		t.Fatal(list.AccessibilityValue(), grid.AccessibilityValue())
	}
	a.key(platform.KeyEnd)
	if grid.AccessibilityValue() != "Item 15 of 15 selected" {
		t.Fatal(grid.AccessibilityValue())
	}
	// The last row is now flush with the bottom edge. Clicking its first
	// tile should select Blanket, the thirteenth item in the example.
	click(g.X+48, grid.ScreenBounds().Max.Y-27)
	if grid.AccessibilityValue() != "Item 13 of 15 selected" {
		t.Fatal(grid.AccessibilityValue())
	}
	a.key(platform.KeyEscape)
	data, err := os.ReadFile(path)
	if err != nil || d.live != nil || d.s.Dirty() || d.s.Text() != before || string(data) != before {
		t.Fatalf("playing the lists changed the screen: %v", err)
	}
}
