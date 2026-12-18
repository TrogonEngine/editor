// Command module-settings runs a repeatable texture workload without a GPU,
// window, editor or scene. The renderer makes real mip-selection decisions
// against the null device's allocation counters.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"runtime"

	"github.com/trogonengine/core/contracts/gfx"
	"github.com/trogonengine/editor/project"
	"github.com/trogonengine/editor/project/launch"
	"github.com/trogonengine/render"
	"github.com/trogonengine/render/null"
)

type report struct {
	source           string
	budget, resident uint64
	dropped          int
}

func measure(root, profile, target string) (result report, err error) {
	f, err := project.ReadProfile(root, profile)
	if err != nil {
		return result, err
	}
	_, cfg, err := launch.ConfigFor(f.Values, target, nil)
	if err != nil {
		return result, err
	}
	for _, page := range launch.RendererPages() {
		if page.ID != "render.memory" {
			continue
		}
		fields, err := page.Resolve(f.Values.ModuleLayers(target, nil)...)
		if err != nil {
			return result, err
		}
		result.source = fields["ceiling_mib"].Source
	}
	cfg.Logger = slog.New(slog.DiscardHandler)
	dev := null.New(null.Config{})
	defer func() { err = errors.Join(err, dev.Close()) }()
	r, err := render.New(dev, cfg)
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, r.Close()) }()
	tex := gfx.TextureData{Label: "checker", Width: 1024, Height: 1024, Format: gfx.FormatRGBA8Unorm}
	for level := range gfx.MipCount(tex.Width, tex.Height) {
		w, h := gfx.MipSize(tex.Width, tex.Height, level)
		tex.Mips = append(tex.Mips, make([]byte, w*h*4))
	}
	start := r.Stats().Memory.Live[gfx.MemTexture]
	for range 8 {
		if _, err := r.UploadTexture(&tex); err != nil {
			return result, err
		}
	}
	stats := r.Stats().Memory
	result.budget = stats.Budget
	result.resident = stats.Live[gfx.MemTexture] - start
	result.dropped = int(stats.DroppedMips)
	return result, nil
}

func main() {
	root := flag.String("project", "examples/module-settings", "project directory")
	profile := flag.String("profile", "", "named setup")
	target := flag.String("target", runtime.GOOS, "target OS")
	flag.Parse()
	r, err := measure(*root, *profile, *target)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("ceiling source=%q budget_bytes=%d texture_bytes=%d dropped_mips=%d\n", r.source, r.budget, r.resident, r.dropped)
}
