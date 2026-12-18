package studio

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/trogonengine/core"
	store "github.com/trogonengine/core/world"
)

func TestAssetPanel(t *testing.T) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a := core.NewApp(store.New(), previewTypes{})
	must(a.Start())
	defer func() { must(a.Shutdown()) }()
	s := &studio{root: t.TempDir(), path: "level.scene"}
	must(os.CopyFS(s.root, os.DirFS("../character/testdata")))
	read := func(name string) []byte {
		t.Helper()
		v, err := os.ReadFile(filepath.Join(s.root, name))
		must(err)
		return v
	}
	old := read("guide.character")
	must(os.WriteFile(filepath.Join(s.root, "friend.character"), old, 0600))
	must(s.Init(a))
	group := core.NewTaskGroup(t.Context(), "studio.library", nil)
	defer func() { must(group.Shutdown(5 * time.Second)) }()
	s.library = &library{group: group}
	size := image.Pt(960, 600)
	click := func(label string) {
		t.Helper()
		s.paint(size)
		for _, b := range s.buttons {
			if b.field == "assets/"+label {
				if b.disabled || !b.bounds.In(image.Rectangle{Max: size}) {
					t.Fatal(label, b.bounds)
				}
				s.hit(center(b.bounds), size, false)
				return
			}
		}
		t.Fatal("missing", label, s.status)
	}
	wait := func() {
		t.Helper()
		limit := time.Now().Add(6 * time.Second)
		for s.assetPanel.done != nil && time.Now().Before(limit) {
			s.pollAssetPanel()
			time.Sleep(time.Millisecond)
		}
		if s.assetPanel.done != nil || s.assetPanel.problem {
			t.Fatal(s.assetPanel.note)
		}
	}
	capture := func(name string) {
		s.paint(size)
		if out := os.Getenv("TROGON_LINKS_OUT"); out != "" {
			f, err := os.Create(filepath.Join(out, name+".png"))
			must(err)
			must(png.Encode(f, s.layer))
			must(f.Close())
		}
	}
	click("open")
	wait()
	ui := s.assetPanel
	before := s.current().id
	s.execute(keyPlay, false)
	if s.play != nil || s.current().id != before {
		t.Fatal("scene shortcut leaked")
	}
	click("filter-1")
	capture("orphans")
	click("filter-0")
	s.paint(size)
	for _, b := range s.buttons {
		if b.name == "parts/hair_a.gltf" {
			s.hit(center(b.bounds), size, false)
			break
		}
	}
	if ui.file != "parts/hair_a.gltf" || len(ui.rows()) != 2 {
		t.Fatal(ui.file, ui.rows())
	}
	capture("links")
	click("path")
	const target = "parts/wavy.gltf"
	for _, r := range target {
		s.assetText(r)
	}
	click("review")
	wait()
	if ui.plan == nil || len(ui.plan.Rewrites) != 2 {
		t.Fatal(ui.note)
	}
	capture("review")
	click("cancel")
	if !bytes.Equal(old, read("guide.character")) || ui.plan != nil {
		t.Fatal("cancel changed project")
	}
	size = image.Pt(1280, 800)
	click("review")
	wait()
	click("confirm")
	wait()
	if ui.file != target || len(ui.index.Consumers[target]) != 2 || !bytes.Contains(read("guide.character"), []byte(target+"#HairA")) {
		t.Fatal(ui.note, ui.file)
	}
	capture("moved")
	click("close")
	if s.assetPanel != nil || s.scene.Document.Dirty() {
		t.Fatal("asset panel did not close cleanly")
	}
}
