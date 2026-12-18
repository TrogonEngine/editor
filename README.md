# Trogon Studio

The scene editor: 3D and 2D scenes, screens and characters, with undo across scenes, recovery after a crash and Play on a copy.

[Documentation](https://trogonengine.github.io/docs/editor/) · [All modules](https://trogonengine.github.io/docs/#modules) · [Changelog](CHANGELOG.md)

## Install Studio with automatic updates

Install the standalone editor once with Go 1.27 or later. The first command builds the current main revision. Give the installed command the path to your project.

```sh
CGO_ENABLED=0 go install github.com/trogonengine/editor/cmd/editor@main
editor -project /path/to/project -scene scenes/marker.scene
```

The executable goes into `GOBIN`, normally `$(go env GOPATH)/bin`. Keep Go on your PATH. From the repository root you can run `editor` without arguments to open the minimal project.

By default, installed copies check [Studio releases](https://github.com/TrogonEngine/editor/releases) in the background at launch and every hour. Studio follows published versions in its current major version. Stable installations skip previews. Alpha installations can take newer previews and stable releases. Studio updates independently of the SDK.

Studio builds the published tag using the Go module proxy and checksum database. It verifies the executable and stages it under `Trogon/Studio` in your user cache.

- **Live changes** apply in the same window when only [the Studio theme and scripted extensions](studio/live.json) and release metadata change. Project assets already reload as you edit them.
- **Compiled changes** switch to a new process after one minute without input. The status bar announces the pending update. Studio waits through Play, auditions, drags, unresolved conflicts and unsaved look drafts. Before restarting, Studio saves edited scenes, the screen and the character preset, flushes the journals and records the session. The new window restores your open scenes, selections, camera and active view.

If saving, recording the session or starting the update fails, the current editor stays open. If the new build cannot open the session, Studio tries the original build once with automatic updates off. Closing the window during a build cancels it.

| Command | Result |
| --- | --- |
| `editor -version` | Show which build would start, including an update ready to use. |
| `editor -check-update` | Check published releases without installing anything. |
| `editor -update` | Prepare an update now and exit. |

A failed download or build leaves the working version available. Studio rechecks the cached executable's build information and SHA-256 digest before opening it.

## Settings

Click the gear next to the view switch or press **Ctrl+,**. Studio remembers these preferences for your user across projects. Changing them leaves the game configuration, exported files and project settings alone.

Press **Ctrl+F** and type a word like `zoom` to search all 50 settings. Use the arrows beside the results count to change pages. **Esc** clears a search, then closes the panel. **Reset section** restores just the current section. **Reset all settings** restores all ten sections.

| Section | What you can change |
| --- | --- |
| **Appearance** | Choose Studio, Midnight, Graphite or Contrast, choose an accent color and set interface scale from 80% to 200%. Show or hide status hints and button shortcuts separately. |
| **Workspace** | Size the hierarchy and inspector panels. Show project-relative file paths, models and extension commands. Small windows reserve space for the viewport. |
| **Startup** | Choose the opening view, window width and height, initial 3D camera distance and whether the title includes the project folder. Studio starts in 3D if the selected view needs a file you haven't opened. |
| **Viewport** | Toggle the 3D floor, 2D grid, 2D axes and selection highlight. Set the vertical field of view for the editor camera. |
| **Navigation** | Set orbit speed and direction, zoom step and mouse wheel zoom. Reverse the wheel independently. |
| **Editing** | Set snapping, snap spacing, arrow and inspector move step, drag editing and automatic framing of a selected row. By default the grid follows the 25 cm move step. |
| **Shortcuts** | Assign F1–F12 to Play or Stop and extra shortcuts for Save All, Undo, Redo and Settings. Each function key can serve one action. Standard Ctrl shortcuts stay available. |
| **Saving & recovery** | Choose the autosave interval from 15 seconds to 30 minutes, restore sessions and optionally save on focus loss or before Play. Autosave defaults to 5 minutes. |
| **Studio updates** | Toggle release checks, idle restarts and live reload. Checks range from 15 minutes to 24 hours and default to hourly. Idle time ranges from 15 seconds to 30 minutes and defaults to 1 minute. |
| **Performance** | Choose vertical sync, frame limit, preferred GPU, anti-aliasing and preview shadows for Studio. GPU selection depends on available hardware. |

Most changes apply immediately. Startup settings and performance changes other than preview shadows take effect when Studio next opens. The interface scale adjusts to keep the full panel accessible in small windows. A personal theme or accent takes precedence over matching colors in `studio.live.json`. Choose **Studio** and **Theme** to follow the live colors again.

**Ctrl+S** saves edits across all open views. Autosave starts its timer with the first unsaved change and waits for a pause in input. It skips Play, auditions, gestures, open settings, unresolved conflicts and unfinished look drafts. Use Ctrl+S to save a look draft. If a screen or preset changes on disk, Studio keeps your edits open and leaves the other version alone. Only a second manual save can confirm replacing a changed screen.

**Save on focus loss** and **Save before Play** are off by default. Enable them independently of the autosave timer. A failed save before Play keeps you in the editor with your edits intact.

**Studio always saves before an automatic restart**, even with autosave off. Turn off **Restart when idle** to keep working until the next launch. Turn off **Automatic updates** to stop background checks and launch the original installation without loading staged builds. Turn off **Live reload** to ignore project theme and tool overrides and use full updates for releases.

These switches and timers are available only in Settings. Studio stores them in `Trogon/Studio/settings.json` under the operating system's user configuration directory. If a change cannot be saved, the previous preferences stay active.

### Try live reload

Save this as `studio.live.json` at the root of an open project. Within a second, the status bar changes color and **Raise selection** appears under **Extensions**. Click it to move selected objects up, then press Ctrl+Z to undo the whole command.

```json
{
  "theme": {"status": "#1c5187", "accent": "#73e1c8"},
  "extensions": [
    {
      "id": "tools.raise",
      "label": "Raise selection",
      "script": [{"move": [0, 1, 0]}, {"snap": 0.25}]
    }
  ]
}
```

The file overrides the built-in settings. Delete it to restore them. Invalid changes leave the last working settings in place. Theme keys are `accent`, `selection`, `panel`, `status`, `text` and `muted`, each a six-digit RGB color.

Up to four live tools can each run 32 steps. A step moves the selection in local XYZ coordinates or snaps it to a positive grid spacing. Scripts run only on a click. Native Go plugins and general-purpose code require a compiled update.

## Project settings

Click the **folder beside the gear**, press **Ctrl+.** or choose **Project settings** from Studio settings. Use **Ctrl+F** to search the 49 project controls. Click a value to filter its choices by name, or use the minus and plus buttons to step through them.

| Section | What it controls |
| --- | --- |
| General | Project name, company, version and application ID |
| Maps & startup | Game map and the separate scenes, screen, character and preview language that Studio opens |
| Player window | Player width, height, resizing, vertical sync and frame limit |
| Rendering | Low, Medium and High presets plus anti-aliasing, resolution scale, shadow size, sun cascades and video memory budget |
| Studio overrides | 30 controls across Workspace, Startup, Viewport, Navigation, Editing and Performance. **Inherit** follows your personal preference. |

**Apply** or **Ctrl+S** saves the draft to `trogon.project.json` in the project root. Commit this file to share defaults with your team. **Cancel** discards the draft. **Reload from disk** replaces the draft with the latest saved values. Studio checks for changes on disk before replacing the file. Automatic restarts wait for the panel to close.

Studio keeps the current scene open after Apply. New startup files take effect on the next normal launch. Game hosts can opt into the player defaults with `project/launch`. Studio Play still uses a copy of the active scene. See [Project settings and game integration](docs/project-settings.md) for an example, override rules and recovery steps.

## Run from source

Local development builds and programs embedding `studio.Run` do not update automatically.

```sh
git clone https://github.com/TrogonEngine/editor.git
cd editor
CGO_ENABLED=0 go run ./cmd/editor
```

It opens the [minimal project](examples/minimal). Needs Go 1.27 or later and a desktop. For your own project:

```sh
CGO_ENABLED=0 go run ./cmd/editor -project /path/to/project -scene scenes/a.scene,scenes/b.scene
```

| Flag | What it does |
| --- | --- |
| `-project` | Project directory |
| `-scene` | Scenes to open, relative to the project, separated by commas. Overrides Studio maps for this launch. |
| `-screen` | [Screen file](docs/screens.md) to open, created when saved. An empty value disables it. Without a project override the default is `screens/hud.screen`. |
| `-character` | [Character preset](docs/characters.md) to open |
| `-atspi` | Expose visible controls for reading on the [Linux accessibility bus](docs/accessibility.md) |
| `-atspi-actions` | Also allow bus clients to activate enabled controls, including edits and saves |
| `-recover` | Reopens the last session and replays unsaved edits |

## Keys

The switch at the top moves between the 3D, 2D, Screen and Character views. The status bar lists the keys of the view in front when shortcut hints are enabled. The table shows the defaults.

| Key | What it does |
| --- | --- |
| Click, Tab | Select a marker |
| Ctrl+click | Add a marker to the selection, or remove it |
| Drag | Move freely or snap to the configured grid. Release is one undo step and Esc cancels. |
| Arrows, Page Up/Down | Move by one step |
| Q/E, +/− | Orbit and zoom |
| Ctrl+N | Add a marker |
| Ctrl+Z, Ctrl+Y | Undo and redo, across scenes |
| Ctrl+S | Save all open scenes, screens and character edits |
| Ctrl+, | Open personal Studio settings |
| Ctrl+. | Open Project settings |
| Ctrl+Tab | Switch scenes |
| F5 | Play or stop |
| V, U, C | 2D, screen and character views |
| Ctrl+Enter | [Focus Studio controls](docs/accessibility.md), then Tab through actions and press Enter to activate |

## Play

The Play key (F5 by default) starts a copy of the scene. Editor nudging, snapping and navigation preferences stay out of the controls for that copy. Moves during Play change only the copy, and Ctrl commands are refused until you stop. Stopping, or a failure in the copy, discards it. The scene, its journal and the `-recover` session stay as they were.

## Recover

By default, reopening the same scene list restores the active scene, selections and journaled edits. An explicit change to `-scene` takes precedence. Use `-recover` to request the saved session even if automatic restore is off. When a scene also changed on disk, each field in conflict waits for 1 (keep mine) or 2 (keep disk) before you can save.

## Models from Blender

Put a `.blend`, `.fbx`, `.obj`, `.usd` or `.glb` file into the project's
`assets` folder. It appears under **Models**: click it to add it to the scene.
Save the file in Blender, and Studio shows the new shape and materials at once,
wherever the model is used. Positions of the parts are copied when you add a
model; add it again to take over new ones.

Studio runs your own Blender for this, in the background. Inkscape drawings and
compressed audio work the same way. Details, and an add-on that sends changes
without saving: [assets](https://github.com/TrogonEngine/assets#work-in-blender-and-other-programs).

Studio writes a `.meta` file with a lasting ID beside each file in `assets`.
Commit it with the file.

## Terrain

**Terrain** under the hierarchy gives the scene a generated world, and the viewport shows it in place of the grid. The inspector's −/+ buttons change the seed, the view distance and the rest, each as one undo step. Settings that do not go together are explained there. New markers and models land on the ground. The scene keeps the settings, not the triangles: a game draws and stands on the same ground with the [terrain plugin](https://github.com/TrogonEngine/worlds). Pass your own to Studio for your colours and trees.

## 2D maps

V shows the XY plane (try `-scene scenes/platform.scene`). Ctrl+N, Ctrl+G and Ctrl+P add a tile, a goal and the player as physics colliders and a character. Select Player and choose **Record route**. Move with Left and Right, jump with Space and use Down to drop through [one-way platforms](docs/2d.md#one-way-platforms). Keep the route with F5 or discard it with Esc. The inspector edits individual inputs and durations. F5 replays the route through 2D physics. See [2D maps](docs/2d.md) for saving, undo and replay checks.

Try `-scene scenes/slope.scene` to [edit a convex collider](docs/2d.md#convex-polygons). Select the ramp and adjust its vertices. F5 runs the player up the slope.

Try `-scene scenes/push-crate.scene` to [push a rigid body](docs/2d.md#dynamic-rigid-bodies). Select the crate in 2D and press F5 to track its velocity as it falls and slides.

## Screens

U opens the [visual editor](docs/screens.md) for a `.screen` file, the layout of any program or game. Add widgets from the palette, drag them to move, reorder or resize, and set their properties in the inspector. Changes show at once, also those that a text editor makes to the file. F5 tries the screen with working controls.

## Characters

Press C for the [character view](docs/characters.md). Try the [skinned robot](docs/character-preview.md) with `-project character/testdata -scene level.scene -character mesh.character`.

- `[` and `]` swap the part in the selected slot as one undo step. A part with another bind pose, or without its attachment, is refused with the reason.
- M and −/+ set morph values.
- R opens the [rig editor](docs/characters.md#edit-the-rig) for slots, attachments and the base pose.
- H opens [preview lighting](docs/character-preview.md#adjust-preview-lighting) on a visible mesh. Changes last for the session.
- F opens the [face timeline](docs/characters.md#edit-face-keys) for speech cues, gaze targets, blinks and expressions.
- Enter edits the selected dialogue line. Ctrl+N adds one. Each applied change is one undo step.
- I opens the [motion clip picker](docs/characters.md#import-motion). F5 previews a clip and stops playback. Enter applies it.
- K opens the [body key editor](docs/characters.md#edit-body-keys). Select a joint, drag the time bar and adjust its rotation. Press I in the timeline to edit [translation and scale](docs/clip-edit.md) on imported tracks.
- F5 auditions a dialogue line on a copy, with Ogg Vorbis speech, face, gaze and body.

Source files are never written.

## Generated content

A scene can attach a [procedural graph](procgraph) (try `-scene scenes/grove.scene`). The panel beside the viewport lists its nodes and the first invalid edge, with both node IDs and pin types.

- `[`, `]` or a click picks a node. A click on the invalid edge selects the node that takes it.
- R reads the graph file again and regenerates only what depends on the change. It never edits the scene.
- Generated instances move like markers. A moved one keeps its place. If the graph stops generating it, it stays as an orphan until Del releases the edit.
- Ctrl+B bakes the preview into the scene as one undo step. Play refuses it.

Ctrl+R adds an [interior layout](docs/layout.md), or regenerates it with the next seed, as one undo step. The 3D view and the 2D map show the same rooms, keys and objective. F5 walks the solver's route. Ctrl+L locks the selected room, and regeneration then keeps its entities as they are.

## Extend it

Plugins add commands with `extension.Commands`. They appear under Extensions and run on the document and the selection. Start your own editor with `studio.Run`.

- [Plugin tool example](examples/distribute)
- [Headless example](examples/minimal): edit, undo, play and save without a window
- [Waterworks tools](https://github.com/TrogonEngine/waterworks/tree/main/cmd/editor): an editor that knows the rules of its game

## Test

```sh
GOWORK=off CGO_ENABLED=0 go test -short ./...
```

## Releases and license

Trogon is before 1.0, so a release can change an API or a file format in place. Each module has its own [version](VERSION) and tag. The [SDK](https://github.com/TrogonEngine/trogon) tests updates before it adopts them. See the [release policy](https://github.com/TrogonEngine/trogon/blob/main/docs/versions.md).

No license has been chosen for this module yet.
