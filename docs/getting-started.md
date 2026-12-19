# Set up Studio and edit a project

Use Studio to edit 3D scenes, 2D maps, game screens and character presets. **Play** runs a copy so you can try changes without changing the original.

[Documentation](https://trogonengine.github.io/docs/editor/) · [All modules](https://trogonengine.github.io/docs/modules/) · [Changelog](https://trogonengine.github.io/docs/changelogs/editor/)

## Open the example project

You need a desktop and Go 1.27 or later. Run these commands in a shell to open the [minimal project](../examples/minimal) from source.

```sh
git clone https://github.com/TrogonEngine/editor.git
cd editor
CGO_ENABLED=0 go run ./cmd/editor
```

1. In **3D**, select the marker in **Hierarchy**. Press an arrow key to move it, then **Ctrl+Z** to put it back.
2. Press **U** to open **UI Design**. The **lists.screen** tab shows the Expedition menu.
3. Drag **Pine Ridge** down the **Destination** list. Release when the line appears below **Fox Hollow**. The selected destination moves to fourth place.
4. Press **F5**, choose another destination, then press **Esc**. The preview closes and your design still has **Pine Ridge** selected.
5. Press **Ctrl+S** to save the new order or **Ctrl+Z** to undo the drag.

| What do you want to do? | Where to go |
| --- | --- |
| Build a menu or HUD | [Lists and grids](screens.md#lists-for-game-screens) · [Layout and DPI](screens.md#auto-layout-and-dpi) · [Margin and padding](screens.md#relative-layout-and-spacing) |
| Build a level | [2D maps](2d.md) · [Terrain](#terrain) · [Generated rooms](layout.md) · [Blender models](#models-from-blender) |
| Edit a character | [Open the character example](#characters) |
| Configure Studio | [Install and update](#install-studio-with-automatic-updates) · [Personal settings](#settings) · [Project settings](#project-settings) |
| Get changes back | [Undo and save](#save-your-work) · [Recover a session](#recover) |

## Open your project

### Install Studio with automatic updates

Install the standalone `editor` command once. It builds the current main revision. Keep Go on your PATH so Studio can build future releases. [Manage update timing and live reload](#manage-updates).

```sh
CGO_ENABLED=0 go install github.com/trogonengine/editor/cmd/editor@main
```

Add the Go executable directory to your PATH if needed. Use `go env GOBIN` to find it. If that prints a blank line, use `$(go env GOPATH)/bin`. From the editor repository root, run `editor` to open the example. From any directory, pass your project's path.

```sh
editor -project /path/to/project
```

Studio reads the startup files in [Project settings](#project-settings). To choose different files for one launch, specify paths relative to the project root.

```sh
editor -project /path/to/project -scene scenes/a.scene,scenes/b.scene -screen ui/menu.screen
```

| Flag | Effect |
| --- | --- |
| `-project` | Choose the project directory. The default is `examples/minimal` relative to your working directory. |
| `-scene` | Open one or more scenes. Separate paths with commas. |
| `-screen` | Open a [screen](screens.md). The fallback is `screens/hud.screen`. A missing file is created on save. Use `-screen=""` to disable UI Design. |
| `-character` | Open a [character preset](characters.md). Use `-character=""` to disable the Character view. |
| `-profile` | Open and edit an existing named setup. Omit this flag to use the default setup. |
| `-recover` | Request the saved session and replay unsaved edits from the project journals. |

### Run from source

From the checkout in [Open the example project](#open-the-example-project), replace `editor` with `go run ./cmd/editor`. The same flags work in both builds.

```sh
CGO_ENABLED=0 go run ./cmd/editor -project /path/to/project -scene scenes/a.scene,scenes/b.scene
```

Development builds and programs that embed `studio.Run` do not update automatically.

Use `-atspi` for [Linux accessibility](accessibility.md) and `-atspi-actions` to let bus clients activate enabled controls, including edits and saves.

## Work in the editor

### Keys

The top bar switches views. The status bar shows shortcuts for the active view when hints are enabled. These are the defaults.

| Action | Shortcut |
| --- | --- |
| Switch from 3D to 2D, UI Design or Character | **V**, **U** or **C**, respectively |
| Select a marker | Click or **Tab** |
| Add or remove a marker from the selection | **Ctrl+click** |
| Move freely or snap to the grid | Drag. Release to commit one undo step or press **Esc** to cancel. |
| Move one step | Arrow keys or **Page Up/Down** |
| Orbit or zoom | **Q/E** or **+/−** |
| Add a marker in 3D | **Ctrl+N** |
| Switch scenes, or screens in UI Design | **Ctrl+Tab** |
| Play or stop | **F5** |
| Undo or redo | **Ctrl+Z** or **Ctrl+Y** |
| Save all open views | **Ctrl+S** |
| Open personal settings or Project settings | **Ctrl+,** or **Ctrl+.** |

Press **G**, **T** or **S** to move, rotate or scale. **L** switches world and local axes. Use **Ctrl+I** for component fields. **Ctrl+Shift+Enter** opens the [object browser](accessibility.md#scene-and-canvas-objects).

Press **Ctrl+Enter** to [focus Studio controls](accessibility.md), then **Tab** and **Enter** to select and activate actions.

## Edit position, colour and asset references

Select an authored object in a 3D scene and choose **Fields** in the Inspector, or press **Ctrl+I**. The left panel shows asset sources and the right panel shows the selection. **Back** returns to the hierarchy. Layouts, generated objects, terrain and prefab instances use their own controls.

- Drag a position or colour value horizontally to adjust it by 0.01 per logical pixel. A click lets you type a number or an expression such as `1,25*2`. Press **Enter** to apply. When the selection contains both a parent and a child, position edits affect the selected roots. The child follows the parent.
- For mesh instances, drag the swatch to adjust red, green and blue together, or type six sRGB hex digits. Hex edits preserve the HDR multiplier and alpha. The four numeric channels use linear values. Dragging adjusts each object's original value. Typing sets an absolute value.
- Drag a glTF source onto **Mesh** to assign its `mesh/0` subasset, or a material file onto **Material**. Use **Ctrl+Enter**, then **Tab** and **Enter** to activate a source from the keyboard. Studio checks the imported asset in the background. Changing the selection or scene discards the pending assignment. To add a complete model with its hierarchy, return to the normal **Models** list.

Release commits a drag as one edit. **Esc**, losing focus or resizing during a gesture discards the preview. Use the toolbar undo and redo controls or **Ctrl+Z** and **Ctrl+Y**. Saving and reopening retains the history, including which default fields the source left out.

## Transform a 3D selection

Click a visible mesh in the 3D viewport to select it. A click through an opening selects the object behind it. The grid lets clicks through, and the transform handles take priority. Use **Ctrl+click** in the viewport or hierarchy to select multiple objects.

Studio reads the mesh ID at the physical pointer pixel on demand. Selection takes effect on the next update, including any drag or release since the press. Resizing the panel, switching scenes or losing focus cancels a pending pick. Hosts without ID readback use oriented bounds. The 2D canvas keeps its own hit testing.

Press **F** to frame the active object. Drag any selected marker to translate the group on a horizontal plane. For precise work choose a tool under **Transform** in the Inspector.

- **Move** uses the labelled X, Y and Z handles. The outlined squares move in the plane perpendicular to the matching axis. When a constraint points straight at the camera, use **Q** or **E** to orbit until it is visible. Grid snapping uses the current axes.
- **Rotate** uses the coloured rings. When a ring is edge-on, drag along the visible line. The status bar shows the angle in degrees.
- **Scale** applies the same positive factor on all axes. Drag the square up and right to grow, down and left to shrink. Mirrored objects keep their handedness.

**World** turns and scales around the centre of the selected positions. **Local** uses the last active object's position and orientation. The inspector's X, Y and Z steppers still edit the active object's parent-relative coordinates.

Dragging previews the entire hierarchy. When a parent and child are selected together, the child follows its parent once. Release commits one undo step, even after a save and reopen. **Esc** or losing focus cancels. Locked selections and non-invertible parent transforms prevent the edit. Direct manipulation requires **Drag to move**. Generated graph overrides, terrain tools and Play keep their own controls.

## Compare prefab properties

From this directory, try the three copies in [examples/prefabs](../examples/prefabs) on a temporary project.

```sh
project=$(mktemp -d)
cp -R examples/prefabs/. "$project/"
go run ./cmd/editor -project "$project" -scene lamps.scene
```

Select **Source** and open **Prefab properties**. Each property shows the immediate prefab's base value, any local override and the resolved value used by Play. Change a colour channel. **Revert** removes just that property's override. **Review** shows which copies would inherit the new value in open and unopened scenes. Look for **Nested** and the unchanged green **Custom**. **Cancel** keeps your edit local.

**Promote** stages the change. **Ctrl+S** saves it with the scene. After reopening, **Ctrl+Z** restores the previous source and returns the selected edit to a local override. Save again to write the restored source. Promoting a member of a nested variant updates that variant. It leaves the inner prefab alone.

Keep each project prefab and its GUID sidecar together, for example `lamp.prefab` and `lamp.prefab.meta`. Studio scans regular project files outside hidden directories. A missing dependency stops expansion and leaves the authored instance on disk. Restore the file and its original sidecar before reopening. Review again after changing a scene. References to prefab-local IDs are read-only in this view.

### Play

Press **F5** to start a copy of the active scene. Editor preferences for nudging, snapping and navigation do not affect the copy. You can move objects during Play. Stop before using Ctrl commands.

Press **F5** again to stop. Stopping or a failure in the copy discards the preview. The scene, its journal and the recovery session stay as they were.

### Screens

Choose **UI Design** or press **U**. Select a widget on the canvas, in **Structure**, or in the inspector's **Named widgets** list. Press **Ctrl+S** before switching to another screen.

| Example tab | Try it |
| --- | --- |
| **lists.screen** | [Reorder destinations and supplies](screens.md#reorder-menu-entries-and-list-items) or [build a list](screens.md#build-a-list). |
| **trail.screen** | Switch **Auto DPI** to **150% DPI** to see the [supply cards reflow](screens.md#auto-layout-and-dpi). |
| **waypoint.screen** | Select **name** in **Structure** to edit [relative placement and spacing](screens.md#relative-layout-and-spacing). |
| **hud.screen** | Inspect a health meter and inventory in a [game HUD](../examples/minimal/screens/hud.screen). |

### 2D maps

V shows the XY plane (try `-scene scenes/platform.scene`). Ctrl+N, Ctrl+G and Ctrl+P add a tile, a goal and the player as physics colliders and a character. Select Player to [tune movement](2d.md#tune-a-character) or choose **Record route**. Move with Left and Right, jump with Space and use Down to drop through [one-way platforms](2d.md#one-way-platforms). Keep the route with F5 or discard it with Esc. The inspector edits individual inputs and durations. F5 replays the route through 2D physics. See [2D maps](2d.md) for saving, undo and replay checks.

See [2D maps](2d.md) for routes and current physics limits.

Try `-scene scenes/slope.scene` to [edit a convex collider](2d.md#convex-polygons). Select the ramp and adjust its vertices. F5 runs the player up the slope.

Try `-scene scenes/push-crate.scene` to [push a rigid body](2d.md#dynamic-rigid-bodies). Select the crate in 2D and press F5 to track its velocity as it falls and slides.

### Characters

Press C for the [character view](characters.md). Try the [skinned robot](character-preview.md) with `-project character/testdata -scene level.scene -character mesh.character`.

- `[` and `]` swap the part in the selected slot as one undo step. A part with another bind pose, or without its attachment, is refused with the reason.
- M and −/+ set morph values.
- G opens the [animation graph](animation-graph.md). Edit states and transitions, try inputs on the character and capture playback during a fade.
- J opens [Review reimport](characters.md#review-a-reimport) to map references changed by a new export. Simulate before saving.
- R opens the [rig editor](characters.md#edit-the-rig) for slots, attachments and the base pose. Choose [Edit skeleton](characters.md#edit-the-skeleton) to change joint names, parents and rest transforms.
- H opens [preview lighting](character-preview.md#adjust-preview-lighting) on a visible mesh. Changes last for the session.
- F opens the [face timeline](characters.md#edit-face-keys) for speech cues, gaze targets, blinks and expressions.
- Enter edits the selected dialogue line. Ctrl+N adds one. Each applied change is one undo step.
- I opens the [motion clip picker](characters.md#import-motion). F5 previews a clip and stops playback. Enter applies it.
- K opens the [body key editor](characters.md#edit-body-keys). Select a joint, drag the time bar and adjust its rotation. Press I in the timeline to edit [translation, rotation and scale](clip-edit.md) on imported tracks. Press B to compare with the body layer off.
- F5 auditions a dialogue line on a copy, with Ogg Vorbis speech, face, gaze and body.

Source files are never written.

### Models from Blender

1. Put a `.blend`, `.fbx`, `.obj`, `.usd` or `.glb` file in the project's `assets` folder.
2. Click the model under **Models** to add it to the scene. Studio runs your local Blender in the background.
3. Save in Blender. Studio updates the shape and materials wherever the model is used. To pick up new part positions, add the model again.
4. Commit each asset with the `.meta` file beside it. That file keeps the asset's stable ID.

The [assets guide](https://github.com/TrogonEngine/assets#work-in-blender-and-other-programs) also covers Inkscape drawings, compressed audio and the Blender add-on for sending changes without saving.

## Review asset links and move files

Open **Assets** beside the 3D hierarchy. Select a project file to see what it uses and which documents use it. **Broken** lists missing files, GUIDs, part nodes and unreadable documents. **Orphans** lists files without known consumers. A game might load any of them from code.

Save outstanding edits. Enter a new project-relative path in an existing folder and choose **Review**. Inspect the consumers and path edits before choosing **Move**. **Cancel** discards the proposal. The source keeps its extension, library and GUID sidecar. For example, moving a texture leaves material GUIDs alone. Moving a glTF hair model updates the paths in character presets while keeping each `#node` suffix. The scanner also reads scene and prefab bindings, glTF and GLB buffers and images, WGSL includes, character audio and clip paths, and project startup paths.

To try it from this directory with two characters, use a disposable copy.

```sh
project=$(mktemp -d)
cp -R character/testdata/. "$project/"
cp "$project/guide.character" "$project/friend.character"
go run ./cmd/editor -project "$project" -scene level.scene
```

Select `parts/hair_a.gltf` and enter `parts/wavy.gltf`. Review should list both character files. To inspect the same project offline, close Studio and use the commands below on a fresh copy or after cancelling the review.

```sh
go run ./cmd/editor -project "$project" -asset-links
go run ./cmd/editor -project "$project" -move-asset parts/hair_a.gltf parts/wavy.gltf
```

Neither command writes to the project. Inspect the JSON, then substitute the returned `Token` for `TOKEN` to confirm the exact proposal.

```sh
go run ./cmd/editor -project "$project" -move-asset parts/hair_a.gltf -confirm-move TOKEN parts/wavy.gltf
```

Studio scans regular files outside hidden directories. Unknown game components, references embedded in scripts and custom file formats are outside this index. Unreadable supported documents prevent a complete review. Keep affected documents closed while using the offline command. Use version control for history. Move checks for stale inputs and rolls back publication errors, but multiple file renames can be interrupted by a process or machine failure.

## Replace a material

Run the following from the editor module. The target is an existing path under the project's `assets` directory. Keep the replacement source outside the watched directory. The command runs without a Studio window.

```sh
go run ./cmd/editor -project /path/to/project -reimport-material room/wall.material /path/to/revised.material
```

The command reads the proposed file, converts it, samples its textures and renders a thumbnail. A missing texture, invalid material or conflicting edit stops publication. **Ctrl+C** cancels before the final rename. Repeat the same command to retry. Success prints the unchanged GUID and target path. The existing sidecar and all its settings stay in place. A running Studio receives the normal file change event.

Editor integrations can call `browser.ReimportMaterial` on the asset worker. Serialize writes to each target. The optional progress function runs on that worker. Keep the current thumbnail until the call returns a new one successfully. A cancellation after the rename cannot roll back the committed edit.

### Terrain

Choose **Terrain** under the hierarchy. Generated ground replaces the grid, and new markers and models land on the surface. Adjust the seed, view distance and other settings with the inspector's **−/+** buttons. Each change is one undo step. The inspector explains incompatible settings.

The scene stores the generation settings. Use the [terrain plugin](https://github.com/TrogonEngine/worlds) in a game to reproduce the same surface, or supply your own plugin to Studio for custom colors and trees.

### Generated content

Select a generated instance and click **Trace cell**. Blue markers show other outputs from that cell. **Previous operation** steps back through the input pins, including nested nodes. The status line shows graph coordinates before hand edits. Changing selection hides the highlight and a successful rerun clears the trace.

From the repository root, run `editor -scene scenes/grove.scene` to inspect a [procedural graph](../procgraph). The panel shows the graph's nodes and the first invalid edge, including the node IDs and pin types.

- Click a node or press `[` or `]` to select one. Click an invalid edge to select its receiving node.
- Press **R** to reread the graph and regenerate dependent content. This leaves the scene unchanged.
- Move a generated instance like a marker to keep its position. If the graph stops producing it, press **Del** on the orphan to release the edit.
- Stop Play and press **Ctrl+B** to bake the preview into the scene as one undo step.

For an [interior layout](layout.md), press **Ctrl+R** to add rooms or regenerate them with the next seed. Each regeneration is one undo step. Press **Ctrl+L** to lock the selected room's entities before regenerating. The 3D and 2D views share the rooms, keys and objective. **F5** follows the solver's route.

## Save your work

**Ctrl+S** saves edits across all open views, including inactive scenes, the screen, a separate look draft and the character preset. **Ctrl+Z** and **Ctrl+Y** undo and redo scene changes across open scenes. Inside the Project settings panel, **Ctrl+S** applies that panel's draft.

In **Settings → Saving & recovery**, choose how often to save. The default is five minutes after the first unsaved change. Autosave waits for a pause in input and skips Play, auditions, gestures, open settings, unresolved conflicts and unfinished look drafts.

**Save on focus loss** and **Save before Play** are independent of the timer and off by default. If saving before Play fails, Studio keeps your edits open.

### Window controls and unsaved work

Use the buttons at the top right to minimize, maximize, restore or close Studio. Both the close button and your desktop's close command check all open views and the Project settings draft. A clean project closes immediately.

| Choice | Result |
| --- | --- |
| **Save and close** (**Enter**) | Save pending edits. If any save fails, Studio stays open with an error. Earlier successful saves remain on disk. |
| **Cancel** (**Esc**) | Return to the editor to finish an edit or resolve a conflict. |
| **Discard** | Close without saving the remaining edits. Studio archives pending journal records in `.engine/journal/archive` so they won't replay on the next launch. The archive excludes unapplied settings and separate look drafts. |

![Studio asking whether to save a changed scene before closing](images/close.png)

### Recover

Reopen the same project and scene list to restore the active scene, selections and journaled edits. Choosing a different scene list with `-scene` normally takes precedence. To request the saved session even with automatic restore off, run this command with the original project path.

```sh
editor -project /path/to/project -recover
```

If a file has also changed on disk, check which kind of file Studio reports.

| File | What to do |
| --- | --- |
| Scene | Choose **1** for your value or **2** for the disk value. Hold **Ctrl** to choose for all fields. Saving resumes after the last choice. **Esc** postpones the decision. |
| Screen | Review the disk change. A second manual **Ctrl+S** confirms replacement. Autosave never confirms it. |
| Character preset | Studio stops the save and preserves both versions. Keep a copy of the disk version before reconciling changes. |

## Settings

Press **Ctrl+,** or click the **gear** to change your personal preferences across projects. Use [Project settings](#project-settings) to share values with a team.

Press **Ctrl+F** and type a term such as `zoom`. Use the arrows beside the results count to change pages. **Esc** clears the search, then closes the panel. **Reset section** restores the current group. **Reset all settings** restores all ten groups.

| Section | Controls |
| --- | --- |
| Appearance | Studio, Midnight, Graphite or Contrast theme, accent color, 80–200% interface scale, status hints and button shortcuts |
| Workspace | Hierarchy and inspector widths, project-relative paths, models and extension commands |
| Startup | Opening view, window dimensions, initial 3D camera distance and project folder in the title. Studio falls back to 3D if a view needs a file you haven't opened. |
| Viewport | Floor, 2D grid and axes, selection highlight and editor camera field of view |
| Navigation | Orbit speed and direction, zoom step, mouse wheel zoom and its direction |
| Editing | Snapping, grid spacing, movement step, drag editing and automatic framing. By default the grid follows the 25 cm move step. |
| Shortcuts | Assign F1–F12 to Play or Stop, Save All, Undo, Redo and Settings. Each function key serves one action. Standard Ctrl shortcuts stay available. |
| Saving & recovery | [Autosave](#save-your-work) every 15 seconds to 30 minutes, restore sessions, save on focus loss or before Play |
| Studio updates | [Release checks, idle restarts and live reload](#manage-updates) |
| Performance | Vertical sync, frame limit, preferred GPU, anti-aliasing and preview shadows. GPU selection depends on the hardware. |

Most changes apply immediately. Startup and performance changes take effect on the next launch, except for preview shadows. Small windows reserve room for the viewport and adjust interface scale to keep the settings panel accessible.

Studio saves personal preferences in `Trogon/Studio/settings.json` under the operating system's user configuration directory. If a change cannot be saved, the previous preferences stay active.

### Arrange the scene panels

In 2D or 3D, drag a divider to resize the hierarchy or inspector. Drag a panel title onto the other panel to swap sides. Release to save the layout. Press **Esc** to cancel. Changing window size or losing focus also cancels a drag.

Open **Settings → Workspace** to adjust either width with the keyboard or turn on **Inspector on the left**. **Reset layout** restores automatic widths, the inspector on the right and 100% interface scale. Your theme, scene and other preferences stay intact. A width set in **Project settings → Workspace** takes priority. Choose **Inherit** there to resize that panel locally.

Studio keeps the preferred widths in logical points. When a smaller display needs more room for the scene, both docks shrink without overwriting their saved sizes. The character view keeps its own panel order.

### Manage updates

Open **Settings → Studio updates** to change the switches and timers. Installed copies follow [Studio releases](https://github.com/TrogonEngine/editor/releases) in their current major version independently of the SDK. Stable installations skip previews. Alpha installations can take both previews and stable releases.

| Option | Default behavior | What happens if you turn it off |
| --- | --- | --- |
| **Automatic updates** | Check at launch and hourly. Set the interval from 15 minutes to 24 hours. | Stop background checks and launch the original installation without loading staged builds. |
| **Restart when idle** | After one minute without input, switch to a prepared build. Set the delay from 15 seconds to 30 minutes. | Keep working until the next launch. |
| **Live reload** | Apply changes to [Studio colors and scripted extensions](../studio/live.json) in the same window when only those files and release metadata change. | Ignore live project overrides and use full updates for releases. |

The status bar announces a pending restart. Studio waits for Play, auditions, drags, conflicts and unfinished look drafts to end. Before restarting, it saves all edited views **even with autosave off**, flushes the journals and records the session. The new window restores open scenes, selections, camera and active view.

Studio builds the published tag with the Go module proxy and checksum database. It stages the executable in `Trogon/Studio` under your user cache and checks its build information and SHA-256 digest before launch.

- Closing Studio cancels a build in progress. A failed download or build leaves the working version available.
- If saving, recording the session or starting the update fails, the current editor stays open.
- If the new build cannot open the session, Studio tries the original build once with automatic updates off.

| Command | Result |
| --- | --- |
| `editor -version` | Show which build would start, including a ready update. |
| `editor -check-update` | Check published releases without installing anything. |
| `editor -update` | Prepare an update now and exit. |

### Try live reload

Save this as `studio.live.json` at the root of an open project. Within a second, the status bar changes color and **Raise selection** appears under **Extensions**. Click it to move selected objects up, then press **Ctrl+Z** to undo the command.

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

The file overrides the built-in settings. Delete it to restore them. Invalid changes leave the last working settings in place. Theme keys are `accent`, `selection`, `panel`, `status`, `text` and `muted`, each a six-digit RGB color. Personal themes and accents take precedence. Choose **Studio** and **Theme** to follow the live colors again.

Up to four tools can each run 32 steps. A step moves the selection in local XYZ coordinates or snaps it to a positive grid spacing. Scripts run only on a click. Native Go plugins and general-purpose code require a compiled update.

## Project settings

Press **Ctrl+.** or click the **folder beside the gear**. You can also choose **Project settings** in your personal settings panel. Studio keeps changes as a draft until you apply them.

1. Search with **Ctrl+F**. Click a choice to filter its values by name or use **−/+** to step through them. Star frequently used fields.
2. Choose **Modified** to find changes and **Review** to revert individual fields. **Reload** replaces the draft with the last saved values.
3. Choose **Apply** or **Ctrl+S** to save `trogon.project.json` in the project root. Commit this file to share defaults. Choose **Cancel** to discard the draft.

| Section | Controls |
| --- | --- |
| General | Project name, company, version and application ID |
| Maps & startup | Game map and the separate scenes, screen, character and preview language that Studio opens |
| Player window | Size, resizing, vertical sync and frame limit |
| Rendering | Quality preset, anti-aliasing, resolution scale, shadow size, sun cascades and video memory budget |
| [Modules](project-settings.md#module-settings) | GPU memory ceiling, deferred deletion, frames in flight, allocation step, probe resolution, shader variants, occlusion culling and background warmup. Platform overrides apply across profiles. |
| Stage lighting | Preview background, sun color and direction, ambient light and shadow distance |
| Camera & floor | Elevation, initial heading, near clipping, grid spacing and 3D axes |
| Studio overrides | Workspace, Startup, Viewport, Navigation, Editing and Performance. **Inherit** follows your personal preference. |

Use [Profiles](project-settings.md#save-and-compare-setups) to save, compare or load named setups. Open one with `editor -project /path/to/project -profile "Art review"`. Changes apply to that profile while project identity stays shared. [Presets](project-settings.md#transfer-settings-between-projects) copy one group between projects.

Studio checks for disk changes before saving. The active scene stays open after **Apply**. Startup files change on the next normal launch. Automatic restarts wait for the panel to close. See [game integration](project-settings.md#read-player-defaults-in-go) to use the player defaults with `project/launch`.

## Live Go preview

From this module, point Studio at a trusted Go main package. Use a copy of the minimal project if you want to keep its scene and journal untouched.

```sh
project=$(mktemp -d)
cp -R examples/minimal/. "$project/"
go run ./cmd/editor -project "$project" -preview ./examples/live
```

Choose **Run Go** in the scene view or press the Play shortcut (F5 by default). Move the bird with A/D or the arrow keys. Hold Space or the primary mouse button to climb. Change `sky` in [the example](../examples/live/main.go) and save. Studio watches the package tree, coalesces saves and runs `go build -buildvcs=false -mod=readonly` in a worker. The status bar shows the PID, build time and time from launch to first frame. Escape, Stop or the Play shortcut returns to editing. With no `-preview`, scene Play still uses the ordinary scene copy. Screen and character modes retain their own previews.

The directory is relative to the editor launch directory. Only pass code you trust. The build inherits the toolchain environment, including Go's cache and workspace selection. The executable inherits user permissions and runs in the project directory with the scene path list in `TROGON_SCENE`. The game decides how to load those files. Unsaved editor state stays in Studio. Go and native source changes under the selected tree trigger rebuilds. To pick up changes outside it, stop and start Play again.

Use [preview.Run](../preview/run.go) with your existing app and a drawing callback. Register core plugins exactly as for a standalone game. The child receives input through the normal snapshot and paints packed RGBA frames at up to 60 requests per second. The host accepts up to 4096 pixels per axis and 4096 × 2160 pixels in total. Reserve stdout for frames and log to stderr. A process that misses a three-second frame deadline is terminated. The last good game keeps playing during compilation or a failed first frame. Each successful replacement starts a new simulation, restores held buttons, and closes the old game's input for graceful shutdown. Both processes can briefly coexist. Make external saves and exclusive resources safe for this overlap.

On Linux with util-linux, `-preview-memory 2147483648` sets a hard 2 GiB virtual address space ceiling per game process, including its Go runtime reservations. The build and Studio run outside that ceiling. Zero inherits existing limits. The SDK's process plugins can have separate limits and restart independently. Plugins compiled into a shared process share its failure and memory boundaries.

### Manage live plugins in Studio

To expose workers in the right dock, pass the same live handles used to create the app to `preview.Run`. Games that pass no workers keep the scene inspector.

```go
app := core.NewApp(player, navigation, audio)
return preview.Run(app, draw, navigation, audio)
```

Each worker implements [control.Worker](../preview/control/control.go). The SDK’s `plugin.Live` implements this interface directly. Register each handle in the app and supply the last committed game state to its `Apply` method between frames, including when recovering a stopped worker. The editor sends requests to the preview. The game owns the replacement and decides when to adopt it.

- Select a row under **Live plugins**. The inspector shows the PID, accepted generation, build and startup duration, and the last resident and peak samples when enabled. PID zero appears as a stopped worker.
- **Rebuild plugin** stages the selected package, including after a crash. A failed build or restore leaves the active generation in place.
- On Linux, the resident controls move in 32 MiB steps and the virtual controls in 128 MiB steps. Starting from zero selects 64 MiB and 2048 MiB respectively. Zero turns off resident monitoring or inherits the parent’s virtual ceiling. **Reset** discards the draft. **Apply** stages both limits together. The game must accept the replacement before they take effect. The limits last for this preview session.
- **Ctrl+Enter** focuses the selected worker. Navigate with Tab, Shift+Tab or arrows. Enter activates a control. Escape leaves control navigation, then Escape stops Play.

The preview accepts at most 64 explicitly exposed workers with stable, unique IDs of up to 128 UTF-8 bytes. It rejects empty IDs, surrounding whitespace and control characters. Status reports travel on the frame pipe. A command identifies a slot, PID and generation. The host also checks the preview PID and worker ID before queuing it. Worker source paths and executable paths are never taken from an inspector command.

## Extend it

Start a custom editor with `studio.Run`. Plugins register [project settings pages](project-settings.md#register-a-plugin-page) with `extension.Settings` and commands with `extension.Commands`. Commands appear under **Extensions** and operate on the document and selection.

- [Plugin tool example](../examples/distribute)
- [Headless example](../examples/minimal/README.md#headless-scene-edit) for editing, undo, Play and saving without a window
- [Waterworks tools](https://github.com/TrogonEngine/waterworks/tree/main/cmd/editor) for game-specific rules

### Test

Run the editor module tests from the repository root.

```sh
GOWORK=off CGO_ENABLED=0 go test -short ./...
```

### Releases and license

Trogon is before 1.0. A release can change an API or a file format in place. Each module has its own [version](../VERSION) and tag. The [SDK](https://trogonengine.github.io/docs/trogon/) tests updates before it adopts them. See the [release policy](https://trogonengine.github.io/docs/trogon/versions/).

No license has been chosen for this module yet.
