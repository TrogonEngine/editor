// Command editor opens an independent scene as transform markers.
// Run from the editor repository with go run ./cmd/editor or specify
// -project /path/to/project -scene scenes/example.scene.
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
	flag.StringVar(&cfg.Scene, "scene", "scenes/marker.scene", "scene relative to project")
	flag.BoolVar(&cfg.Recover, "recover", false, "replay unsaved edits from the project journal")
	flag.Parse()
	if err := studio.Run(context.Background(), cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
