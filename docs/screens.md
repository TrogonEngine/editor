# Screens

Choose **UI Design** or press **U** to design a game menu, HUD or application window. Each tab opens a project `.screen` file built with [ui/screen](https://github.com/TrogonEngine/ui). Use the refresh icon beside **Screens** after adding or removing files outside Studio.

With nothing selected, the inspector shows the canvas size, widget count, root and named widgets. Click a name to jump to its properties. Use **Structure** to select unnamed children. Its header shows the widget count and buttons to expand or collapse branches. Selecting a named widget reveals its row, even inside a collapsed branch. Press **Ctrl+S** before switching screens. Each screen opens with a fresh undo history. Switching tabs leaves the [project startup screen](project-settings.md) unchanged.

## Open a screen from the command line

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

Open this example with `-project . -screen ui/settings.screen`. Studio only creates a missing screen when you edit and save it or explicitly save the open screen. Names such as `mail.save` are the program's; the editor shows something in their place. `uiscreen docs` in the ui module lists every widget and property.

| | |
|---|---|
| Click, Esc | Select a widget, or its container |
| Drag | Reorder a row, tile or option inside a widget. Drag a corner or edge to resize the widget. |
| Shift+drag | Move the entire list, grid or menu between containers |
| Arrows | Move it in a Stack (Shift for 10), or among its siblings |
| Ctrl+D, Del, Ctrl+C / X / V | Duplicate, delete, copy, cut and paste |
| Ctrl+wheel | Zoom |
| Play (F5 by default) | Try the screen with its controls. Enable **Save before Play** in [Settings](../README.md#settings) to save first. |
| Ctrl+Z / Y, Ctrl+S | Undo, redo and save all open views |
| Ctrl+Tab, Ctrl+Shift+Tab | Open the next or previous screen |
| Ctrl+L | Show the next language of the project |
| U | Back to the scene, unless you type in a field |

The line below the canvas says what is wrong: a mistake in the file, or a widget that does not fit at the chosen window size. Comments and the order of properties stay as you wrote them.

Texts with a `textKey` come from the project's `locale` folder. Besides its languages there is a pseudo-locale, English in brackets and about 40% longer. Saving tries the screen in all of them, at 16:9, 21:9 and 4:3, and the status line names the first widget that does not fit. Forms are other `.screen` files in the same folder, and their changes show at once. The forms for games of `ui/screen/game`, such as `Meter` and `PauseMenu`, are there too; a program that uses them opens its files through `game.Files`.

Edits go to the project journal (`.engine/journal`) after a moment without input. Session restore replays unsaved edits by default. If you turned it off in [Settings](../README.md#settings), pass `-recover` to reopen the saved session. If somebody else has changed the file, the first Ctrl+S says so and the second one replaces it. An automatic save never confirms a replacement.

`examples/minimal/screens/hud.screen` is a game's HUD with a health meter and an inventory. Package [uiscreen](../uiscreen) opens, checks and journals a screen without a window. Its `Picture` draws a file into an image, at the layout a game window of that size has; agent hosts use it for `viewport.capture` with a `screen`.

## Auto layout and DPI

Open **UI Design → trail.screen** in the minimal project. The [Field guide](../examples/minimal/screens/trail.screen) displays 15 supplies. Leave the resolution at **1280 × 720** and change **Auto DPI** to **150% DPI**. The grid goes from five columns at 100% to three at 150% and two at 200%. Scroll to the remaining cards in Play.

![Field guide at 150% DPI with three columns and the Auto layout palette](images/auto-grid.png)

Select a container, then choose **Add → Auto layout**.

| Container | How it places children |
|---|---|
| **AutoGrid** | Fits equal columns to the available width. Set `minCellWidth`, `gap` and `padding`. Use `maxColumns` to limit the count. |
| **Wrap** | Keeps each child’s width and starts a new line when the next item would overflow. Try it for labels, tags or action buttons. |

For a fixed number of columns use **Add → Layout → Grid**. For repeating game records, set `minCellWidth` on a vertical **List**. Its optional `columns` value limits the number of columns.

The resolution selector sets device pixels. **Auto DPI** follows the monitor. The percentage presets change how many pixels a layout point occupies. At 200%, a 1280 × 720 screen has 640 × 360 points. This changes the available space for text, images and controls and reevaluates `when` rules. **Fit** and zoom change only the view of the canvas.

The inspector shows the resulting size in points. **F5** tests the same device. Switching tabs keeps the preview settings for this session. For games, pass the window to [game.Options.Display](https://github.com/TrogonEngine/ui/blob/main/docs/SCREENS.md#display-scale) to follow the monitor’s scale.

## Relative layout and spacing

Open **UI Design → waypoint.screen** in the minimal project. The [Moon Bay card](../examples/minimal/screens/waypoint.screen) uses a tent badge, a camp number, a title and a distance row. Select **name** in **Structure** or **Named widgets** to inspect the title’s links.

![Moon Bay waypoint with sibling placement controls and the highlighted title in Structure](images/relative.png)

1. Choose **Add → Auto layout → Relative**. Set the container’s size and give each reference widget an `id`.
2. Select another child. In **Relative placement**, choose a sibling for `xTarget` or `yTarget`. You can choose different siblings for the two axes.
3. Choose `xAlign` to place the child to the left or right of its target, or align their left edges, centers or right edges. Use `yAlign` for above, below, top, center or bottom. The title in the example lines up with the left edge of **camp** and sits below it.
4. Set the parent’s `gap` for separation. Use `x` and `y` to adjust individual offsets. Axes without a target use the parent anchor. Hidden targets fall back to the parent anchor. Unknown IDs and circular links on the same axis produce a diagnostic.
5. In **Spacing**, use `margin` for space outside the widget and `padding` for space inside. Values are in layout points. Press **Ctrl+S** to save.

| Enter | Result |
|---|---|
| `8` | 8 points on every side |
| `12, 6` | 12 horizontally and 6 vertically |
| `4, 8, 12, 16` | Left, top, right and bottom, in that order |

Fixed sizes include padding. Margins add to the space a fixed widget occupies. Filling widgets share the available space including their margins. The existing `SafeArea.margin` setting is a fraction of the screen.

## Lists for game screens

Start the minimal project from an editor checkout. Its [startup screen](../examples/minimal/screens/lists.screen) is Expedition.

```sh
go run ./cmd/editor -project examples/minimal
```

Choose **UI Design**. In **Named widgets**, select **places** to edit the list or **supplies** to edit the grid.

![Expedition in UI Design with the Lists palette, screen tabs, canvas and inspector](images/expedition.png)

Press **F5** and click a destination and a supply. A check marks each selection. Mint shows a selected item and amber shows which selection has focus. Use the arrow keys or **End** to scroll to another choice. Press **Esc** to return to the design with its original selections.

### Reorder menu entries and list items

1. In **UI Design**, drag **Pine Ridge** directly down the **Destination** list. Watch for the line below **Fox Hollow**.
2. Release to put **Pine Ridge** fourth. The selection follows it. Press **Ctrl+Z** to undo the move or **Ctrl+S** to save.
3. Try dragging a supply tile. Its icon moves with its label. To move the entire list or grid instead, hold **Shift** when you start dragging.

![Dragging Pine Ridge to fourth place on the Expedition canvas](images/reorder.png)

Drag rows in a **ListView**, tiles in a **GridView** and options in a **Radio** group. For a **Dropdown**, click the field to open its menu and drag an entry there. Scroll over the list or grid to reach more items. Press **Esc** or release outside the choices to cancel.

For keyboard editing, select the widget and press **Enter** with the canvas focused. Choose an entry with **Up** or **Down** and move it with **Alt+Up** or **Alt+Down**.

You can reorder two or more entries written directly in the screen. For a repeating **List** or an `items` binding, change the order in the data source.

### Build a list

Select a container and open **Add → Lists**.

| Widget | Use it for | Inspector |
|---|---|---|
| **ListView** | One choice in a scrolling column, such as a level or save slot | Set `rowHeight` and toggle `divider`. |
| **GridView** | One choice in a grid of tiles, such as supplies | Set `cellWidth`, `cellHeight` and `gap`. The column count follows the available width. |
| **List** | A custom layout for each game record, such as a quest with its own button | Bind the collection and design one child as its template. |

For either selectable view, size the viewport and enter comma-separated labels in `items`. For labels with commas, use `["Port, North", "Pier"]`. Set `selected` to `0` for the first choice or `-1` for none. Use `label` to give the control an accessible name. The views only draw visible rows or tiles.

To illustrate grid tiles, set `icons` to an array such as `["items/key.png", "", "items/map.png"]`. Each PNG or JPEG path is relative to the screen file and matches the item at the same index. Use an empty string for a text-only tile. Keep labels short and allow at least 80 pixels of cell height for larger icons.

To connect a game, enter bindings such as `{bag.names}` and `{bag.index}` in the inspector. Provide a string slice or a signal of strings and a writable integer signal in the game's screen data. The `onChange` action runs after a different item is selected. See the [screen binding example](https://github.com/TrogonEngine/ui/blob/main/docs/SCREENS.md#lists-and-grids).
