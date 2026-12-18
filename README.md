# Trogon Studio

Edit scenes in Studio with `CGO_ENABLED=0 go run ./cmd/editor`. For a custom scene, pass `-project /path/to/project -scene scenes/marker.scene`. Use `-recover` to replay unsaved edits.

- Click or Tab selects a marker. Q/E orbit and +/− zoom.
- Ctrl+click adds a marker to the selection or removes it.
- Arrows and Page Up/Down move it. Ctrl+N adds one.
- Ctrl+Z/Y undo and redo. Ctrl+S saves.
- F5 toggles Play. Stopping discards play-only movement.
- Commands that plugins register with `extension.Commands` appear as buttons under EXTENSIONS. A program adds its plugins with `studio.Run`; see the [plugin tool example](examples/distribute).

[Headless example](examples/minimal) · [Plugin tool example](examples/distribute) · [Waterworks tools](https://github.com/TrogonEngine/waterworks/tree/main/cmd/editor)

Go 1.27.1 · `GOWORK=off CGO_ENABLED=0 go test -short ./...`

[Trogon SDK](https://github.com/TrogonEngine/trogon) · No project-wide license selected.

## Releases

This module has its own [version](VERSION). A release tag must match that file. The [SDK](https://github.com/TrogonEngine/trogon) tests compatible updates before adopting them.

[Changelog](CHANGELOG.md) · [Release policy](https://github.com/TrogonEngine/trogon/blob/main/docs/versions.md)
