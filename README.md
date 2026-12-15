# Trogon Studio

Edit scenes in Studio with `CGO_ENABLED=0 go run ./cmd/editor`. For custom scenes, pass `-project /path/to/project -scene scenes/a.scene,scenes/b.scene`. After a crash, `-recover` reopens the same scenes, selections and undo history. A scene that also changed on disk waits for 1 (keep mine) or 2 (keep disk) per field before saving.

- The switch at the top moves between the 3D, 2D, Screen and Character views. The status bar lists the keys of the view in front.
- Click or Tab selects a marker. Q/E orbit and +/− zoom.
- Drag a marker to move it on a 0.25 m grid; release is one undo step and Esc cancels. Arrows and Page Up/Down move it by one step. Ctrl+N adds one.
- Ctrl+click adds a marker to the selection or removes it.
- Ctrl+Tab switches scenes. Ctrl+Z/Y undo and redo across them. Ctrl+S saves all.
- A scene can attach a [procedural graph](procgraph) (try `-scene scenes/grove.scene`). The graph panel beside the viewport lists its nodes and the first invalid edge, with both node IDs and pin types; click the edge to select the node that takes it. `[`/`]` or a click picks a node, and R re-reads the graph file and regenerates only the outputs downstream of it, cell by cell. Re-runs never edit the scene.
- Generated instances move like markers. A moved one keeps its position across re-runs and, if the graph stops generating it, stays as an orphan until Del releases the edit. Ctrl+B bakes the preview into the scene as one undo step; Play refuses it.
- V toggles a 2D view of the XY plane (try `-scene scenes/platform.scene`). Ctrl+N, Ctrl+G and Ctrl+P add a tile, a goal and the player as physics colliders and a character. The inspector's −/+ buttons edit their fields, and F5 plays a fixed route with the same result after save, reload and undo/redo. See [2D maps](docs/2d.md), including the missing 2D physics primitives.
- Ctrl+R adds a [layout](docs/layout.md) from worlds, or regenerates it with the next seed, as one undo step. The 3D view shows its 3D projection and V its 2D map. F5 walks the solver's route through the projection in front. Both projections record the same rooms, keys and objective. Ctrl+L locks the selected room, and regeneration then keeps its entities exactly as they are.
- U opens the [screen view](docs/screens.md): a Game UI screen (`-screen`, default `screens/hud.screen`, created if missing) on a live canvas, painted by gameui/paint with sample values. Ctrl+N/L/B/M/G add a panel, label, button, meter or grid and Ctrl+F a field (`hp=75 / 100`, `inventory.slots[]=Sword,Shield`). Drag to move, drag the corner to resize, and type properties such as `binding` in the inspector. A, L and T switch aspect, locale and text size. The panel lists compile errors, which block Play, and widgets that leave the safe area or overflow at 16:9, 21:9, 4:3, 1.5× text, the pseudo-locale or a project locale.
- C opens the [character view](docs/characters.md) of `-character`, a `.character` preset of glTF parts by stable part ID (try `-project character/testdata -scene level.scene -character guide.character`). `[`/`]` swap the selected slot's part as one undo step; a part with another bind pose or without its attachment is refused with the characters module's diagnostic. M and −/+ set morph values, and F5 auditions a dialogue line with speech, face, gaze and body on a copy. Source files are never written.
- F5 toggles Play on a copy of the scene. Moves during Play change only the copy, and Ctrl commands are refused until Stop. Stop, or a failure in the copy, discards it and leaves the scene, its journal and the `-recover` session as they were.
- Commands that plugins register with `extension.Commands` appear under Extensions and run on the document and the selection. A program adds its plugins with `studio.Run`; see the [plugin tool example](examples/distribute).

[Headless example](examples/minimal) · [Plugin tool example](examples/distribute) · [Waterworks tools](https://github.com/TrogonEngine/waterworks/tree/main/cmd/editor)

Go 1.27.1 · `GOWORK=off CGO_ENABLED=0 go test -short ./...`

[Trogon SDK](https://github.com/TrogonEngine/trogon) · No project-wide license selected.

## Releases

This module has its own [version](VERSION). A release tag must match that file. The [SDK](https://github.com/TrogonEngine/trogon) tests compatible updates before adopting them.

[Changelog](CHANGELOG.md) · [Release policy](https://github.com/TrogonEngine/trogon/blob/main/docs/versions.md)
