# Project settings

Use **Ctrl+.** in Studio to set up one project. The **folder beside the gear** opens the same panel. Studio keeps a draft until you choose **Apply** or press **Ctrl+S** inside the panel. The shared file is `trogon.project.json` in the project root. It can be checked into source control.

## Set up a project

1. Open a project with `editor -project /path/to/project`. Add `-scene scenes/start.scene` to open a particular scene.
2. Under **General**, enter the project name and, optionally, the team, version label and application ID. Use a reverse-domain identifier such as `org.example.forest`. Enable **Project in window title** in Startup to display the name.
3. Under **Maps & startup**, click **Studio maps**. Type part of the path to filter the list, then click a scene. To save several tabs as a set, first open them together with `-scene scenes/a.scene,scenes/b.scene` and select the multi-scene entry. Choose **None** for a project that opens without a screen.
4. Select **Editing** and choose a snap distance. Each Studio override starts at **Inherit** and shows your current personal value. Click the undo arrow beside an override to restore inheritance. **Reset section** resets every setting in the current section.
5. Choose **Apply**. The next time you open the project without explicit file flags, Studio uses the new startup files.

**Ctrl+F** searches across sections. Click the middle of a choice to search its values. The arrow buttons beside the page count move through longer lists. **Esc** leaves a choice list or cancels the current text edit. **Cancel** closes the panel without writing the draft.

## Save and compare setups

Use a named profile for a recurring task such as level editing, presentation or testing on a smaller display. Each profile captures the game map, player window and renderer, Studio startup files, preview and project overrides. An inherited preference continues to use each developer’s own value. The project name, company, version and application ID stay shared.

1. Make changes in Project settings. Open **Profiles**, enter a unique name such as `Art review` and choose **Save copy**. The copy reflects the draft at that moment. Names are case-sensitive and can contain up to 40 printable characters. **Default** is reserved.
2. Choose **Review** to see the saved and draft values side by side. **Revert** restores one field or one profile entry. To save a new profile while keeping the previous default, revert the setup edits and leave the new profile entry in the draft.
3. Choose **Apply** to write the draft and profiles to the same project file. **Cancel** discards all pending changes.
4. To edit the new profile directly, launch Studio with its name.

```sh
editor -project /path/to/project -profile "Art review"
```

The footer identifies the setup being edited. A named launch saves setup changes to that profile. Launch without `-profile` to edit the default setup. Other profiles stay available under **Profiles**. To copy a different setup into the open one, pick it and choose **Compare**, then go back and confirm **Load into draft**. You can still revert fields before Apply. **Replace** updates a saved copy from the current draft. **Delete** removes a copy. Each of these actions requires a second click, then Apply to write the file.

A missing profile name stops a normal launch. Explicit file flags still win over the profile's startup choices. A game host can call `project.ReadProfile(root, "Art review")` in place of `project.ReadSettings(root)` in the example below. The host chooses the name explicitly.

## Adjust the 3D preview

**Stage lighting** controls the background, sun color and direction, ambient fill and shadow distance. Turn on **Performance → Preview shadows** for shadows. **Camera & floor** controls elevation, opening heading, near clipping, grid spacing and colored axes. The heading changes on a new launch or when you edit it. Other adjustments preserve your current orbit.

These controls affect the Studio preview only. A finer floor grid leaves snapping unchanged. Use **Editing → Snap spacing** to change movement. The floor is hidden on terrain and when **Viewport → 3D floor grid** is off.

For planned settings, delivery order and plugin ownership, see the [Studio settings roadmap](https://github.com/TrogonEngine/trogon/blob/main/docs/settings-roadmap.md).

## Which settings take effect?

| Scope | Behavior |
| --- | --- |
| User | **Ctrl+,** edits your personal defaults. Studio marks preferences with a project override. Appearance, shortcuts, saving, recovery, update checks and timers always stay personal. |
| Project | Workspace, viewport, navigation, editing and preview shadows apply when saved. Studio startup, window and other performance changes take effect when opening Studio. Removing an override restores the current personal value. |
| Launch | Explicit `-scene`, `-screen` and `-character` flags take precedence independently. An explicit `-screen=` disables the screen for that launch. |
| Update | The replacement process recovers the files that were open when Studio saved the session. A changed startup map waits for a normal launch. |
| Game | Game map, player window and rendering defaults are available to game hosts. Studio Play keeps using the current scene. |

When no Studio maps are configured, Studio looks for `scenes/marker.scene`. If that file is absent, a normal launch tries the first sorted scene with a valid sidecar. Explicit scene paths and `-recover` skip this fallback. To recover an earlier session after changing maps, pass `-recover -scene` with the original scene list.

## Example file

This example uses files in the minimal project. Omitted fields use their defaults. Paths start at the project root and use forward slashes. A missing `startup.screen` key follows the default `screens/hud.screen`. An empty string disables the screen.

```json
{
  "schema_version": 1,
  "name": "Forest",
  "app_id": "org.example.forest",
  "game_scene": "scenes/grove.scene",
  "window": { "width": 1280, "height": 720, "max_fps": 60 },
  "rendering": { "anti_aliasing": "fxaa", "scale_percent": 75 },
  "startup": {
    "scenes": ["scenes/marker.scene", "scenes/platform.scene"],
    "screen": "screens/hud.screen",
    "locale": "en"
  },
  "studio": { "snap": true, "snap-step": 50, "move": 25 }
}
```

If someone changes the file while you edit it, Studio keeps your draft open and reports the conflict. **Reload from disk** discards the draft and loads the other version. Reapply the edits you want to keep. For invalid JSON or unsupported fields, fix the file first, then reload. For a missing scene or sidecar, supply a valid `-scene` path to reopen Studio and update the selection.

## Read player defaults in Go

Game hosts can read the project file before constructing the window and renderer plugins. Apply device and player preferences after reading these defaults. Load `GameScene` through your own scene loader when it is set.

```go
package game

import (
    "github.com/trogonengine/editor/project"
    "github.com/trogonengine/editor/project/launch"
    "github.com/trogonengine/render"
    "github.com/trogonengine/render/window"
)

func defaults(root string) (string, window.Config, render.Config, error) {
    file, err := project.ReadSettings(root)
    if err != nil {
        return "", window.Config{}, render.Config{}, err
    }
    w, r, err := launch.Config(file.Values)
    return file.Values.GameScene, w, r, err
}
```

The quality buttons set the following starting values. Adjust individual choices afterward. The presets leave memory management to the device. A custom budget is measured in MiB.

| Preset | Anti-aliasing | Scene scale | Shadow map | Sun cascades |
| --- | --- | --- | --- | --- |
| Low | Off | 50% | 512 px | 1 |
| Medium | FXAA | 75% | 1024 px | 2 |
| High | Automatic | 100% | 2048 px | 4 |
