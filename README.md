# Trogon Studio

Scene editor, documents, undo, project browsing and editing tools for Trogon.

Run `CGO_ENABLED=0 go run ./cmd/editor` from this checkout for the graphical editor. The [minimal example](examples/minimal) also works without a display via `go run ./examples/minimal -project ./examples/minimal`. The [Waterworks example](https://github.com/TrogonEngine/waterworks/tree/main/cmd/editor) shows how to extend Studio with project-specific tools.

## Development

Use Go 1.27.1. To test the pinned dependencies in a standalone checkout, run

```sh
GOWORK=off CGO_ENABLED=0 go test -short ./...
```

Extracted from [Trogon](https://github.com/TrogonEngine/trogon/commit/397f5c803608bfee4ca7b4846186c48aba93b707). See the [SDK](https://github.com/TrogonEngine/trogon) for the module map and integration checks. No project-wide licence has been selected.

## Controls

Open another project with `go run ./cmd/editor -project /path/to/project -scene scenes/marker.scene`. This standalone view draws each transform as a cube. Click a marker or press Tab to select one. Use Q and E to orbit, + and - to zoom, and the arrow keys and Page Up or Page Down to move. Ctrl+N adds a marker. Ctrl+Z and Ctrl+Y undo and redo edits. Ctrl+S saves. F5 toggles Play and discards play-only movement on Stop. Start with `-recover` to replay the unsaved journal.
