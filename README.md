# Trogon Studio

Edit scenes in Studio with `CGO_ENABLED=0 go run ./cmd/editor`. For custom scenes, pass `-project /path/to/project -scene scenes/a.scene,scenes/b.scene`. After a crash, `-recover` reopens the same scenes, selections and undo history. A scene that also changed on disk waits for 1 (keep mine) or 2 (keep disk) per field before saving.

- Click or Tab selects a marker. Q/E orbit and +/− zoom.
- Arrows and Page Up/Down move it. Ctrl+N adds one.
- Ctrl+Tab switches scenes. Ctrl+Z/Y undo and redo across them. Ctrl+S saves all.
- F5 toggles Play. Stopping discards play-only movement.

[Headless example](examples/minimal) · [Waterworks tools](https://github.com/TrogonEngine/waterworks/tree/main/cmd/editor)

Go 1.27.1 · `GOWORK=off CGO_ENABLED=0 go test -short ./...`

[Trogon SDK](https://github.com/TrogonEngine/trogon) · No project-wide license selected.

## Releases

This module has its own [version](VERSION). A release tag must match that file. The [SDK](https://github.com/TrogonEngine/trogon) tests compatible updates before adopting them.

[Changelog](CHANGELOG.md) · [Release policy](https://github.com/TrogonEngine/trogon/blob/main/docs/versions.md)
