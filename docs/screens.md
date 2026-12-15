# Screens

Studio's screen view (U) edits a `.screen` file of [ui/screen](https://github.com/TrogonEngine/ui): the layout of any program, be it a settings window, a tool or a game's menu.

```qml
// ui/settings.screen
Column {
    padding: 24
    gap: 12

    Text { text: "Mail"; style: heading }
    TextField { id: address; placeholder: "Address"; width: fill }
    Checkbox { text: "Tell me about new mail"; checked: mail.notify }
    Button { text: "Save"; action: mail.save }
}
```

Open it with `-project . -screen ui/settings.screen`. A file that does not exist is created when you save. Names such as `mail.save` are the program's; the editor shows something in their place. `uiscreen docs` in the ui module lists every widget and property.

| | |
|---|---|
| Click, Esc | Select a widget, or its container |
| Drag | Move it, also into another container; the corners and edges resize |
| Arrows | Move it in a Stack (Shift for 10), or among its siblings |
| Ctrl+D, Del, Ctrl+C / X / V | Duplicate, delete, copy, cut and paste |
| Ctrl+wheel | Zoom |
| F5 | Try the screen: its own controls work, and the file stays as it is |
| Ctrl+Z / Y, Ctrl+S | Undo, redo and save |
| U | Back to the scene, unless you type in a field |

The line below the canvas says what is wrong: a mistake in the file, or a widget that does not fit at the chosen window size. Comments and the order of properties stay as you wrote them.

Texts with a `textKey` come from the project's `locale/en.json`. Forms are other `.screen` files in the same folder, and their changes show at once. The forms for games of `ui/screen/game`, such as `Meter` and `PauseMenu`, are there too; a program that uses them opens its files through `game.Files`.

Edits go to the project journal (`.engine/journal`) after a moment without input. `-recover` brings back those that a crash left unsaved. If somebody else has changed the file, the first Ctrl+S says so and the second one replaces it.

# Game UI screens

A `.screen` file that is JSON opens in the older view: a [gameui](https://github.com/TrogonEngine/gameui) widget tree with the fields the game binds by name. Package [screens](../screens) reads, builds, checks and journals it without a window. Try `examples/minimal/screens/hud.screen`, a health meter and an inventory grid.

## Format

```json
{
  "schema_version": 1,
  "safe_area": {"left": 0.05, "top": 0.05, "right": 0.05, "bottom": 0.05},
  "fields": [
    {"name": "hp", "sample": "75 / 100"},
    {"name": "inventory.slots", "list": true, "items": ["Sword", "Shield"]}
  ],
  "root": {"id": "hud", "anchors": [0, 0, 1, 1], "offsets": [0, 0, 0, 0], "children": []}
}
```

- Anchors and offsets are left, top, right and bottom, as in `gameui.Box`. Offsets are logical units: pixels of a 1080-line viewport. The root fills the safe area, given as a fraction of each viewport edge.
- `text` is a message key of the project's `locale/en.json`, or literal text without one. `binding` shows a field's value instead.
- `meter` names a field whose value (`75 / 100`, `0.75` or `75%`) sets the filled share of the widget's width.
- `grid` (`cols`, `rows`, `gap`, `items`) makes one slot per cell, called `<grid>/<i>` and bound to item i of a list field.
- `components`, `use` and `bind` are gameui components. Meters and grids work only outside components.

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
