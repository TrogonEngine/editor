# Game UI screens

Studio's screen view (U) edits a `.screen` file: a [gameui](https://github.com/TrogonEngine/gameui) widget tree with the fields the game binds by name. Package [screens](../screens) reads, builds, checks and journals it without a window. Try `examples/minimal/screens/hud.screen`, a health meter and an inventory grid.

## Format

```json
{
  "schema_version": 1,
  "safe_area": {"left": 0.05, "top": 0.05, "right": 0.05, "bottom": 0.05},
  "fields": [
    {"name": "hp", "sample": "75 / 100"},
    {"name": "inventory.slots", "list": true, "items": ["Sword", "Shield"]}
  ],
  "root": {"id": "hud", "anchors": [0, 0, 1, 1], "children": []}
}
```

- Anchors and offsets are left, top, right and bottom, as in `gameui.Box`. Offsets are logical units: pixels of a 1080-line viewport. The root fills the safe area, given as a fraction of each viewport edge.
- `layout` arranges a widget's children: `kind` is `row`, `column` or `grid` (with `columns`), plus `gap`, `padding`, `justify`, `align` and `wrap`. Such children need no anchors or offsets. Without a layout each child is placed by its own anchors.
- `width` and `height` are `{"mode": "hug"}`, `{"mode": "fixed", "value": 240}` or `{"mode": "fill"}`, with optional `min` and `max`. `aspect` derives the height from the width.
- `text` is a message key of the project's `locale/en.json`, or literal text without one. `binding` shows a field's value instead.
- `meter` names a field whose value (`75 / 100`, `0.75` or `75%`) sets the filled share of the widget's width.
- `grid` (`cols`, `rows`, `gap`, `cell`, `items`) makes one slot per cell, at least `cell` units wide and tall, called `<grid>/<i>` and bound to item i of a list field.
- `components`, `use` and `bind` are gameui components. Meters and grids work only outside components.

In Studio, new panels are columns that hug their content, so they grow with longer text and translations. The inspector's "Auto layout" and "Size" sections change both: type `hug`, `fill 2`, `240` or `hug, min 340`, and padding as `16` or `16 12`. Drag a widget along its row, column or grid to reorder it, or use the arrows. Switching a panel between directions keeps its look.

Each edit is one undo step in the project journal (`.engine/journal`), the same journal, recovery and save markers as scenes and materials. `-recover` replays unsaved edits after a crash.

## Checks

Studio rechecks the screen after every edit, and the panel lists each problem by widget ID. Click one to select the widget.

- A compile error, such as an unknown binding, a text that conflicts with a binding, an unknown component or a component cycle, refuses Play.
- Every widget stays inside the safe area at 16:9 (1920 × 1080), 21:9 (2520 × 1080) and 4:3 (1440 × 1080).
- Every text fits its widget, padding included, and no parent cuts it, at 1× and 1.5× text, in English, the pseudo-locale (bracketed and padded about 40%, from the text module) and every other `locale/*.json`. Text is measured with the text module's shaper and Inter.

`screens/testdata/bad.screen` breaks each rule. `studio/canvas_test.go` authors the HUD in Studio from an empty screen, then checks undo, Play, recovery and a save and reopen by layout digest.

## Play

F5 plays a copy of the screen through a `gameui.Router`: arrows move focus, Enter activates and the status line shows the event. Drags change only the copy. Ctrl commands are refused until Stop, which leaves the screen, its journal and the file as they were.

## Not yet

- Fields and components are not shared between screens, and there is no component editor: components are written in the file.
- The undo history does not survive a save and a new app. The saved screen does.
- Typed text has no caret movement or selection: the first character replaces the value.
- Only one screen opens at a time.
