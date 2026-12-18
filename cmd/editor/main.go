// Command editor opens independent scenes as transform markers.
// Run from the editor repository with go run ./cmd/editor or specify
// -project /path/to/project -scene scenes/a.scene,scenes/b.scene.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/trogonengine/editor/internal/atspi"
	"github.com/trogonengine/editor/internal/studioupdate"
	"github.com/trogonengine/editor/studio"
	"golang.org/x/mod/semver"
)

func main() {
	runtime.LockOSThread()
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if errors.Is(err, errOpening) {
			os.Exit(failedToOpen)
		}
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
	path, pathErr := studio.SettingsPath()
	prefs, readErr := studio.ReadSettings(path)
	if err := errors.Join(pathErr, readErr); err != nil {
		fmt.Fprintln(os.Stderr, "Studio settings:", err)
	}
	fallback := len(os.Args) > 1 && os.Args[1] == fallbackArg
	if fallback {
		os.Args[1] = resumeArg
		installed = false
	}
	access := flag.Bool("atspi", false, "publish Studio controls to Linux screen readers over AT-SPI")
	actions := flag.Bool("atspi-actions", false, "allow Linux accessibility bus clients to activate visible Studio controls (enables -atspi)")
	check := flag.Bool("check-update", false, "check for a newer Studio release and exit")
	update := flag.Bool("update", false, "prepare the latest compatible Studio release and exit")
	showVersion := flag.Bool("version", false, "print the Studio version and exit")
	resume, err := readResume()
	if err != nil {
		return err
	}
	cfg := studio.Config{Resume: resume, Settings: &prefs}
	if pathErr == nil {
		cfg.UserSettingsDir = filepath.Dir(path)
	}
	flag.StringVar(&cfg.Project, "project", "examples/minimal", "project directory")
	flag.StringVar(&cfg.Profile, "profile", "", "named project configuration to open and edit")
	flag.StringVar(&cfg.Scenes, "scene", "scenes/marker.scene", "scenes relative to project, separated by commas")
	flag.StringVar(&cfg.Screen, "screen", "screens/hud.screen", "screen file relative to project, such as ui/settings.screen, created when saved; empty for none")
	flag.StringVar(&cfg.Character, "character", "", "character preset relative to project, such as guide.character; empty for none")
	flag.BoolVar(&cfg.Recover, "recover", false, "reopen the last session and replay unsaved edits from the project journals")
	flag.Parse()
	if *check && *update {
		return fmt.Errorf("choose -check-update or -update")
	}
	cache, cacheErr := studioupdate.Cache()
	if installed && prefs.AutoUpdate && cacheErr == nil && resume == nil {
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
		tag, err := prepare(context.Background(), cache, version, *update)
		if err == nil && tag != "" {
			fmt.Printf("Studio %s is ready. Reopen Studio to update.\n", tag)
		}
		return err
	}
	if err := loadProject(&cfg); err != nil {
		return err
	}
	bg := services{path: path, project: cfg.Project, cache: cache, version: version, installed: installed && cacheErr == nil}
	feeds := bg.configure(prefs)
	cfg.UpdateReady, cfg.Live, cfg.ApplySettings = feeds.Ready, feeds.Live, bg.save
	h := handoff{cache: cache, current: version}
	if bg.installed {
		cfg.PrepareRestart = h.prepare
	}
	stopAccess := func() {}
	if *actions {
		cfg.AccessibilityActions = new(studio.AccessibilityActions)
	}
	if *access || *actions {
		stopAccess = atspi.Start(&cfg)
	}
	err = studio.Run(context.Background(), cfg)
	stopAccess()
	bg.stop()
	bg.workers.Wait()
	if err != nil && resume != nil && !resume.Opened {
		err = errors.Join(errOpening, err)
	}
	return h.finish(err)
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
	return tag, nil
}
