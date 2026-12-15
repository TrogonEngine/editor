// Command editor opens independent scenes as transform markers.
// Run from the editor repository with go run ./cmd/editor or specify
// -project /path/to/project -scene scenes/a.scene,scenes/b.scene.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"runtime"

	"github.com/trogonengine/editor/studio"
)

func main() {
	runtime.LockOSThread()
	var cfg studio.Config
	flag.StringVar(&cfg.Project, "project", "examples/minimal", "project directory")
	flag.StringVar(&cfg.Scenes, "scene", "scenes/marker.scene", "scenes relative to project, separated by commas")
	flag.StringVar(&cfg.Screen, "screen", "screens/hud.screen", "screen file relative to project, such as ui/settings.screen, created when saved; empty for none")
	flag.StringVar(&cfg.Character, "character", "", "character preset relative to project, such as guide.character; empty for none")
	flag.BoolVar(&cfg.Recover, "recover", false, "reopen the last session and replay unsaved edits from the project journals")
	flag.Parse()
	if err := studio.Run(context.Background(), cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
