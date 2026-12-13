# Headless scene edit

Run from the editor module root. The example copies the marker scene, moves the marker, tests undo and redo, simulates one tick, then saves and reopens the copy.

```sh
CGO_ENABLED=0 go run ./examples/minimal -project ./examples/minimal
CGO_ENABLED=0 go test ./project ./examples/minimal
```

`Scene.Play` clones the unsaved world. Destroy the clone after Play and close the document before shutting down the app.
