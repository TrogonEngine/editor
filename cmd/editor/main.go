// Command editor opens independent scenes as transform markers.
// Run from the editor repository with go run ./cmd/editor or specify
// -project /path/to/project -scene scenes/a.scene,scenes/b.scene.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/trogonengine/editor/internal/studioupdate"
	"github.com/trogonengine/editor/studio"
	"golang.org/x/mod/semver"
)

func main() {
	runtime.LockOSThread()
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	info, _ := debug.ReadBuildInfo()
	version, installed := "(devel)", false
	if info != nil && semver.IsValid(info.Main.Version) {
		version = info.Main.Version
		installed = info.Main.Sum != ""
	}
	auto := flag.Bool("auto-update", installed, "prepare Studio releases in the background and use them on next launch")
	check := flag.Bool("check-update", false, "check for a newer Studio release and exit")
	update := flag.Bool("update", false, "prepare the latest compatible Studio release and exit")
	showVersion := flag.Bool("version", false, "print the Studio version and exit")
	var cfg studio.Config
	flag.StringVar(&cfg.Project, "project", "examples/minimal", "project directory")
	flag.StringVar(&cfg.Scenes, "scene", "scenes/marker.scene", "scenes relative to project, separated by commas")
	flag.StringVar(&cfg.Screen, "screen", "screens/hud.screen", "screen file relative to project, such as ui/settings.screen, created when saved; empty for none")
	flag.StringVar(&cfg.Character, "character", "", "character preset relative to project, such as guide.character; empty for none")
	flag.BoolVar(&cfg.Recover, "recover", false, "reopen the last session and replay unsaved edits from the project journals")
	flag.Parse()
	if *check && *update {
		return fmt.Errorf("choose -check-update or -update")
	}
	cache, cacheErr := studioupdate.Cache()
	if *auto && cacheErr == nil {
		// Forward every argument, including the project and recovery flags.
		// Only a failure to start is safe to retry in the original editor.
		path, err := studioupdate.Ready(cache, version)
		if path != "" {
			cmd := exec.Command(path, os.Args[1:]...)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
			if err = cmd.Start(); err == nil {
				return cmd.Wait()
			}
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "Using original Studio build:", err)
		}
	}
	if *showVersion {
		fmt.Println("Trogon Studio", version)
		return nil
	}
	if *check || *update {
		if *update && cacheErr != nil {
			return cacheErr
		}
		_, err := prepare(context.Background(), cache, version, *update)
		return err
	}
	if *auto && cacheErr == nil && semver.IsValid(version) {
		ctx, cancel := context.WithCancel(context.Background())
		ready := make(chan string, 1)
		done := make(chan struct{})
		go func() {
			defer close(done)
			tag, err := prepare(ctx, cache, version, true)
			if err != nil && ctx.Err() == nil {
				fmt.Fprintln(os.Stderr, "Studio update deferred:", err)
			} else if tag != "" {
				ready <- tag
			}
		}()
		cfg.UpdateReady = ready
		defer func() {
			cancel()
			<-done
		}()
	}
	return studio.Run(context.Background(), cfg)
}

func prepare(ctx context.Context, cache, version string, install bool) (string, error) {
	if !semver.IsValid(version) {
		return "", fmt.Errorf("this development build has no version to compare. Use the installed editor")
	}
	tag, err := studioupdate.Latest(ctx, version)
	if err != nil {
		return "", err
	}
	if tag == version {
		fmt.Println("Studio is up to date at", version)
		return "", nil
	}
	if !install {
		fmt.Printf("Studio %s is available (running %s)\n", tag, version)
		return "", nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	if err := studioupdate.Stage(ctx, cache, version, tag); err != nil {
		return "", err
	}
	fmt.Printf("Studio %s is ready. Reopen Studio to update.\n", tag)
	return tag, nil
}
