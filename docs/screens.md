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

Open it with `-project . -screen ui/settings.screen`. Studio only creates a missing screen when you edit and save it or explicitly save the open screen. Names such as `mail.save` are the program's; the editor shows something in their place. `uiscreen docs` in the ui module lists every widget and property.

| | |
|---|---|
| Click, Esc | Select a widget, or its container |
| Drag | Move it, also into another container; the corners and edges resize |
| Arrows | Move it in a Stack (Shift for 10), or among its siblings |
| Ctrl+D, Del, Ctrl+C / X / V | Duplicate, delete, copy, cut and paste |
| Ctrl+wheel | Zoom |
| Play (F5 by default) | Try the screen with its controls. Enable **Save before Play** in [Settings](../README.md#settings) to save first. |
| Ctrl+Z / Y, Ctrl+S | Undo, redo and save all open views |
| Ctrl+L | Show the next language of the project |
| U | Back to the scene, unless you type in a field |

The line below the canvas says what is wrong: a mistake in the file, or a widget that does not fit at the chosen window size. Comments and the order of properties stay as you wrote them.

Texts with a `textKey` come from the project's `locale` folder. Besides its languages there is a pseudo-locale, English in brackets and about 40% longer. Saving tries the screen in all of them, at 16:9, 21:9 and 4:3, and the status line names the first widget that does not fit. Forms are other `.screen` files in the same folder, and their changes show at once. The forms for games of `ui/screen/game`, such as `Meter` and `PauseMenu`, are there too; a program that uses them opens its files through `game.Files`.

Edits go to the project journal (`.engine/journal`) after a moment without input. Session restore replays unsaved edits by default. If you turned it off in [Settings](../README.md#settings), pass `-recover` to reopen the saved session. If somebody else has changed the file, the first Ctrl+S says so and the second one replaces it. An automatic save never confirms a replacement.

`examples/minimal/screens/hud.screen` is a game's HUD with a health meter and an inventory. Package [uiscreen](../uiscreen) opens, checks and journals a screen without a window. Its `Picture` draws a file into an image, at the layout a game window of that size has; agent hosts use it for `viewport.capture` with a `screen`.
