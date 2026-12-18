// Package studio is the Studio window: it opens one scene as transform
// markers. A program composes its own plugins into it through Config.
package studio

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"os"
	"runtime"
	"time"

	"github.com/trogonengine/assets"
	"github.com/trogonengine/core"
	"github.com/trogonengine/core/contracts/gfx"
	"github.com/trogonengine/core/contracts/platform"
	"github.com/trogonengine/core/contracts/world"
	store "github.com/trogonengine/core/world"
	"github.com/trogonengine/editor/document"
	"github.com/trogonengine/editor/extension"
	"github.com/trogonengine/editor/project"
	"github.com/trogonengine/render"
	"github.com/trogonengine/render/scenerender"
	"github.com/trogonengine/render/testscene"
	"github.com/trogonengine/render/wgpu"
	"github.com/trogonengine/render/window"
)

// Config names the scene to open and the plugins to add to Studio's own.
type Config struct {
	Project string // project directory
	Scene   string // scene path relative to Project
	Recover bool   // replay unsaved edits from the project journal
	// Plugins are composed into the app after Studio's. One that registers
	// an extension.Command in Build gets a button under EXTENSIONS.
	Plugins []core.Plugin
}

// Run opens the window and returns when it closes. Call it from the main
// goroutine after runtime.LockOSThread.
func Run(ctx context.Context, cfg Config) error {
	e := &studio{root: cfg.Project, path: cfg.Scene, recover: cfg.Recover, plugins: cfg.Plugins}
	return e.run(ctx)
}

type studio struct {
	core.BasePlugin
	session
	view                  viewport
	win                   *window.Plugin
	root, path            string
	recover, upload, ctrl bool
	status                string
	events                []core.InputEvent
	pointerX, pointerY    float32
	layer                 *image.RGBA
	buttons               []button
	commands              *extension.Registry
	plugins               []core.Plugin
	err                   error
}

func (e *studio) run(ctx context.Context) error {
	// Keep swapchain VSync, but avoid gating redraws on a Wayland frame
	// callback that can remain pending with NVIDIA and virtual KWin.
	if runtime.GOOS == "linux" && os.Getenv("WAYLAND_DISPLAY") != "" {
		if _, set := os.LookupEnv("GOGPU_WAYLAND_FRAME_CALLBACK"); !set {
			if err := os.Setenv("GOGPU_WAYLAND_FRAME_CALLBACK", "0"); err != nil {
				return err
			}
		}
	}
	log := slog.New(core.NewRedactHandler(slog.NewTextHandler(os.Stderr, nil)))
	e.win = window.New(window.Config{Title: "Trogon Studio   /   " + e.path, Width: 1280, Height: 800, Logger: log, NeedsDraw: func() bool { return e.layer == nil || e.upload }})
	src := assets.NewMemSource()
	for _, b := range testscene.Assets() {
		if err := src.Put(b); err != nil {
			return err
		}
	}
	renderer := scenerender.New(scenerender.Config{World: "viewport", Surface: true, Panel: e.panel, Log: log, OnPendingChanged: func() { e.upload = true }})
	app := core.NewApp(append([]core.Plugin{e.win, wgpu.NewPlugin(wgpu.Config{}), render.NewPlugin(render.Config{Logger: log}), store.New(), assets.NewPlugin(assets.Config{Source: src, Log: log}), renderer, e}, e.plugins...)...)
	// A frame may advance several ticks. Copy the events at each tick
	// boundary so that a slow frame cannot swallow a click. All editor
	// work stays outside the simulation, in Update and the next safe point.
	if err := app.SetTickObserver(func(time.Duration) {
		e.events = append(e.events, app.Input().Snapshot().Events()...)
	}); err != nil {
		return err
	}
	return errors.Join(e.win.Drive(ctx, app), e.err)
}

func (*studio) ID() string { return "editor" }
func (*studio) Requires() []core.Capability {
	return []core.Capability{platform.CapWindow, gfx.CapRenderer, world.Capability}
}

func (e *studio) Init(a *core.App) error {
	if dev, ok := a.Resource[gfx.Device](); ok {
		if surface, ok := dev.(gfx.SurfaceDevice); ok {
			if r, ok := a.MustResource[gfx.Renderer]().(*render.Renderer); ok {
				if err := r.PrewarmBuiltins(surface.SurfaceFormat()); err != nil {
					return err
				}
			}
		}
	}
	scene, err := project.Open(a, e.root, e.path, document.Recovery{Replay: e.recover})
	if errors.Is(err, document.ErrRecovery) {
		return fmt.Errorf("%w: pass -recover to replay edits", err)
	}
	if err != nil {
		return err
	}
	e.scene = scene
	e.commands = extension.Commands(a)
	if err := e.view.init(a); err != nil {
		return err
	}
	e.refresh(e.current().id)
	e.view.focus = e.current().pose.Position
	e.status = "Transform preview    /    Cubes mark entity positions"
	return e.view.sync(&e.session)
}

func (e *studio) Build(a *core.App) error {
	if err := a.AddSystem(core.Update, core.System{Name: "editor.inputs", Run: func(*core.SystemCtx) {
		events := e.events
		e.events = e.events[:0]
		for _, ev := range events {
			if ev.Kind == core.InputPointer {
				e.pointerX, e.pointerY = ev.X, ev.Y
			}
			if ev.Kind == core.InputReset || ev.Kind == core.InputFocus && ev.X == 0 {
				e.ctrl = false
			}
			if ev.Device == core.DeviceKeyboard && (ev.Code == platform.KeyLeftControl || ev.Code == platform.KeyRightControl) {
				e.ctrl = ev.Kind == core.InputPress
				continue
			}
			if ev.Kind != core.InputPress || ev.Device != core.DeviceKeyboard && (ev.Device != core.DeviceMouse || ev.Code != platform.MouseLeft) {
				continue
			}
			x, y := e.pointerX, e.pointerY
			ctrl := e.ctrl
			if err := a.Post(func() {
				if ev.Device == core.DeviceMouse {
					e.click(x, y, ctrl)
				} else {
					e.execute(ev.Code, ctrl)
				}
			}); err != nil {
				e.err = err
				a.RequestQuit()
			}
		}
	}}); err != nil {
		return err
	}
	return a.AddSystem(core.Render, core.System{Name: "editor.overlay", After: []string{render.SystemDraw}, WritesRes: core.Types(core.T[gfx.Renderer]()), Run: func(*core.SystemCtx) {
		w, h := e.win.FramebufferSize()
		if w < 1 || h < 1 {
			return
		}
		size := logical(w, h, e.win.ScaleFactor())
		if e.layer == nil || e.layer.Rect.Size() != size {
			e.paint(size)
		}
		e.upload = false
		if err := e.win.DrawOverlay(e.layer); err != nil {
			e.err = err
			a.RequestQuit()
		}
	}})
}

func (e *studio) execute(key platform.Key, ctrl bool) {
	id := e.current().id
	doc := e.scene.Document
	var err error
	switch {
	case key == keyPlay || key == platform.KeyEscape && e.play != nil:
		err = e.toggle()
		e.status = "Stopped    /    Play changes discarded"
		if e.play != nil {
			e.status = "Playing a copy    /    Changes are temporary"
		}
	case ctrl && e.play != nil:
		err = errors.New("stop Play before editing the document")
	case ctrl && key == platform.KeyS:
		err = doc.Save()
		e.status = "Saved    /    " + e.path
	case ctrl && key == platform.KeyZ:
		err = doc.Undo()
		e.status = "Undo"
	case ctrl && key == platform.KeyY:
		err = doc.Redo()
		e.status = "Redo"
	case ctrl && key == platform.KeyN:
		id, err = e.add()
		e.status = "Added marker"
	case ctrl:
		return
	case key == platform.KeyTab && len(e.nodes) > 0:
		id = e.nodes[(e.selected+1)%len(e.nodes)].id
	case key == platform.KeyF:
		e.view.focus = e.current().pose.Position
	case key == platform.KeyQ:
		e.view.yaw -= .25
	case key == platform.KeyE:
		e.view.yaw += .25
	case key == platform.KeyMinus:
		e.view.distance = min(100, e.view.distance*1.2)
	case key == platform.KeyEqual:
		e.view.distance = max(1, e.view.distance/1.2)
	default:
		for axis, pair := range directions {
			if key == pair[0] {
				err = e.move(axis, -.25)
				break
			}
			if key == pair[1] {
				err = e.move(axis, .25)
				break
			}
		}
	}
	if err != nil {
		e.status = err.Error()
	}
	e.refresh(id)
	e.redraw()
}

// extend runs a registered command on the document and the selection, and
// reports its error in the status line like any other command's.
func (e *studio) extend(c extension.Command) {
	ids := e.selection()
	err := errors.New("stop Play before editing the document")
	if e.play == nil {
		err = e.commands.Run(c.ID, extension.Context{Document: e.scene.Document, Selection: ids})
	}
	e.status = fmt.Sprintf("%s    /    %d selected", c.Label, len(ids))
	if err != nil {
		e.status = err.Error()
	}
	e.refresh(e.current().id)
	e.redraw()
}

var directions = [3][2]platform.Key{{platform.KeyLeft, platform.KeyRight}, {platform.KeyPageDown, platform.KeyPageUp}, {platform.KeyUp, platform.KeyDown}}

func (e *studio) redraw() {
	e.layer = nil
	if err := e.view.sync(&e.session); err != nil {
		e.err = err
		e.view.w.App().RequestQuit()
	}
}
