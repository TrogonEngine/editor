# Screens

Choose **UI Design** or press **U** to edit menus, HUDs and other game screens. Each tab represents a `.screen` file in your project.

- [Try a menu and reorder its entries](#lists-for-game-screens)
- [Build a list or grid](#build-a-list)
- [Test display sizes](#auto-layout-and-dpi) or [position widgets relative to one another](#relative-layout-and-spacing)
- [Open your own screen](#open-a-screen-from-the-command-line) or [check translations and save](#check-and-save)

## Lists for game screens

[Open the example project](getting-started.md#open-the-example-project) and press **U**. The [Expedition screen](../examples/minimal/screens/lists.screen) has a **Destination** list and a **Supplies** grid.

Select **places** or **supplies** in **Structure** to see its properties in the inspector. You can also click a widget on the canvas. With nothing selected, the inspector lists **Named widgets**, the canvas size, widget count and root.

![Expedition in UI Design with the Lists palette, screen tabs, canvas and inspector](images/expedition.png)

### Reorder menu entries and list items

1. Drag **Pine Ridge** directly down the **Destination** list. Watch for a line below **Fox Hollow**.
2. Release to put **Pine Ridge** fourth. The selection follows the item. Try dragging a supply tile too. Its icon moves with its label.
3. Press **Ctrl+Z** to undo one move or **Ctrl+S** to save.

![Dragging Pine Ridge to fourth place on the Expedition canvas](images/reorder.png)

| To do this | In UI Design |
| --- | --- |
| Reorder rows, tiles or radio options | Drag the entry inside its **ListView**, **GridView** or **Radio** group. Scroll over the list or grid to reach more items. |
| Reorder a dropdown menu | Click the **Dropdown** field to open its menu, then drag an entry inside the menu. |
| Cancel a drag | Press **Esc** or release outside the choices. |
| Move the entire widget | Hold **Shift** when you start dragging. |
| Reorder with the keyboard | Select the widget and press **Enter** with the canvas focused. Choose a row with **Up/Down**. Move it with **Alt+Up** or **Alt+Down**. |

Studio can reorder two or more entries written directly in the screen. For an `items` binding or a repeating **List**, change the order in the data source.

### Build a list

Select a container and choose **Add → Lists**.

| Widget | Choose it for | Layout |
| --- | --- | --- |
| **ListView** | One choice in a scrolling column, such as a destination or save slot | Set `rowHeight`. Toggle `divider` for lines between rows. |
| **GridView** | One choice in a grid of tiles, such as supplies | Set `cellWidth`, `cellHeight` and `gap`. The column count follows the available width. |
| **List** | Repeated game records with their own controls, such as quests with buttons | Bind the collection and design one child as its template. |

For **ListView** or **GridView**, set the following properties in the inspector.

1. Set `width` and `height` for the visible area. The view draws only the rows or tiles in that area.
2. Enter `Water, Rope, Map` in `items`. If a label includes a comma, enter a quoted list such as `["Port, North", "Pier"]`.
3. Set `selected` to `0` for the first choice or `-1` for no selection. Use `label` for an accessible name.
4. For a grid, set `icons` to `["items/key.png", "", "items/map.png"]` to illustrate the first and third tiles. Paths to PNG or JPEG files are relative to the screen. Use an empty string for a text-only tile. For large icons, try a `cellHeight` of 80 points or more.

### Test a menu in Play

Press **F5** and choose a destination and a supply. A check and mint highlight indicate the selection. Amber indicates focus. Use the arrow keys or **End** to reach another choice. Press **Esc** to return to the design with its original selections.

To connect game data, enter bindings such as `{bag.names}` and `{bag.index}` in the inspector. Provide a string slice or a signal of strings for the labels and a writable integer signal for the index. Selecting a different item triggers `onChange`. See the [binding example](https://github.com/TrogonEngine/ui/blob/main/docs/SCREENS.md#lists-and-grids).

## Auto layout and DPI

Save any edits, then open **trail.screen** in the example project. The [Field guide](../examples/minimal/screens/trail.screen) shows 15 supplies. Set the resolution to **1280 × 720** and change **Auto DPI** to a percentage.

| Display scale | Expected columns |
| --- | --- |
| 100% | 5 |
| 150% | 3 |
| 200% | 2 |

![Field guide at 150% DPI showing three columns and the Auto layout palette](images/auto-grid.png)

The resolution sets device pixels. **Auto DPI** follows your monitor. At 200%, 1280 × 720 pixels give the layout 640 × 360 points. Studio reevaluates `when` rules at that size. The inspector shows the result in points. **Fit** and zoom only change how you view the canvas.

Press **F5** to scroll through the cards at the selected scale. Switching tabs keeps the preview device for this session. In a game, pass the window to [game.Options.Display](https://github.com/TrogonEngine/ui/blob/main/docs/SCREENS.md#display-scale) to follow the monitor's scale.

### Choose a layout

Select a container, then open **Add**.

| Layout | Behavior |
| --- | --- |
| **Auto layout → AutoGrid** | Fit equal columns to the available width. Set `minCellWidth`, `gap` and `padding`. Use `maxColumns` to limit the count. |
| **Auto layout → Wrap** | Keep each child's width and start a new line when the next item would overflow. Try it for labels or action buttons. |
| **Layout → Grid** | Use a fixed number of columns. |
| **Lists → List** | For repeated records, set `minCellWidth` on a vertical list. Use `columns` to limit the count. |

## Relative layout and spacing

Open **waypoint.screen** in the example project. In **Structure**, select **name** to see how the [Moon Bay title](../examples/minimal/screens/waypoint.screen) lines up with the left edge of **camp** and sits below it.

![Moon Bay waypoint with the title selected and its relative placement settings visible](images/relative.png)

1. Choose **Add → Auto layout → Relative**. Set the container's size and give each reference widget an `id`.
2. Select the child you want to position. In **Relative placement**, choose a sibling for `xTarget` or `yTarget`. Each axis can use a different sibling.
3. Set `xAlign` to place the child to the left or right of its target, or align left edges, centers or right edges. Use `yAlign` for above, below, top, center or bottom.
4. Set the parent's `gap` for separation. Use `x` and `y` for individual offsets. An axis with no target or a hidden target uses the parent anchor. Studio flags unknown IDs and circular links on the same axis.

In **Spacing**, use `margin` for space outside the widget and `padding` for space inside. Enter values in layout points, then press **Ctrl+S**.

| Value | Meaning |
| --- | --- |
| `8` | 8 points on every side |
| `12, 6` | 12 horizontally and 6 vertically |
| `4, 8, 12, 16` | Left, top, right and bottom, in that order |

Fixed sizes include padding. Margins add to the space a fixed widget occupies. Widgets set to fill share the available space including their margins. `SafeArea.margin` uses a fraction of the screen.

## Open a screen from the command line

Create `ui/settings.screen` inside a Studio project that already has a scene. For a small form, use this example.

```qml
Column {
    padding: 24
    gap: 12

    Text { text: "Mail"; style: heading }
    TextField { id: address; placeholder: "Address"; width: fill }
    Checkbox { text: "Tell me about new mail"; checked: mail.notify }
    Button { text: "Save"; action: mail.save }
}
```

Run the [installed editor](getting-started.md#install-studio-with-automatic-updates) from the project root, then press **U**.

```sh
editor -project . -screen ui/settings.screen
```

If the file is missing, Studio shows a template. It creates the file when you edit and save it or explicitly save the open screen. Studio previews names such as `mail.notify` and `mail.save` with placeholders. Your game supplies the values and actions.

## Edit widgets and switch screens

Use **Structure** to select unnamed children. Its header shows the widget count and controls to expand or collapse branches. Selecting a named widget reveals its row even inside a collapsed branch.

Press **Ctrl+S** before switching tabs. Each screen opens with a fresh undo history. Switching tabs keeps your [startup screen](project-settings.md#set-up-a-project) unchanged. Click the refresh icon beside **Screens** after adding or removing files outside Studio.

| Action | Shortcut |
| --- | --- |
| Select a widget or move up to its container | Click or **Esc** |
| Resize a widget | Drag a corner or edge |
| Move in a Stack or reorder among siblings | Arrow keys. Hold **Shift** for 10-point moves in a Stack. |
| Duplicate or delete | **Ctrl+D** or **Del** |
| Copy, cut or paste | **Ctrl+C**, **Ctrl+X** or **Ctrl+V** |
| Zoom | **Ctrl+wheel** |
| Try the controls on a copy | **F5** by default. Enable **Save before Play** in [Settings](getting-started.md#settings) to save first. |
| Undo, redo or save all open views | **Ctrl+Z**, **Ctrl+Y** or **Ctrl+S** |
| Next or previous screen | **Ctrl+Tab** or **Ctrl+Shift+Tab** |
| Next language | **Ctrl+L** |
| Return to the scene | **U** when outside a text field |

## Check and save

The line below the canvas reports file errors and widgets that do not fit. Studio preserves comments and property order.

- **Check translations.** Set `textKey` on the widget and add `locale/en.json` to the project. **Ctrl+L** cycles through English, a test translation with brackets and about 40% longer text, then your other languages.
- **Check sizes.** Save with **Ctrl+S** in UI Design. Studio checks the preview size plus 16:9, 21:9 and 4:3 in every language. The status line names the first widget that does not fit.
- **Recover edits.** After a pause in input, Studio records edits in `.engine/journal`. Session restore replays unsaved edits by default. If restore is off, [reopen with `-recover`](getting-started.md#recover).
- **Resolve a disk change.** The first **Ctrl+S** warns if another editor changed the file. Check the other version before pressing **Ctrl+S** again to replace it. Autosave never confirms replacement.

### Use screens in a game

Keep reusable forms as `.screen` files in the same folder. Changes appear in the preview. The [example HUD](../examples/minimal/screens/hud.screen) includes a health meter and inventory. For game forms such as `Meter` and `PauseMenu`, open files through `game.Files` in `ui/screen/game`.

The [uiscreen package](../uiscreen) opens, checks and journals screens without a window. Its `Picture` function renders a file at the requested game window size. Agent hosts use it for `viewport.capture` with a `screen`.

For the complete widget and property reference, run `go run ./cmd/uiscreen docs` from the root of a [Trogon UI](https://github.com/TrogonEngine/ui) checkout.
