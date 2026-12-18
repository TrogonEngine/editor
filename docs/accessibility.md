# Studio keyboard controls and accessibility

Press **Ctrl+Enter** to focus the first enabled control. Look for a jade outline with a dark edge. The status bar shows the navigation keys when shortcut hints are enabled.

| Key | Effect while navigating controls |
| --- | --- |
| Tab, Right, Down | Move forward in visual order |
| Shift+Tab, Left, Up | Move backward |
| Enter or keypad Enter | Activate the focused control |
| Escape or Ctrl+Enter | Leave control navigation |

Navigation wraps at both ends and skips disabled controls. Moving focus does not select a row or change a value. Use Enter to select a row, switch views, adjust a value or run a command. An action keeps focus when its control is still present and enabled. After opening a new panel, press Ctrl+Enter again if the outline disappears.

Outside control navigation, Tab cycles through entities and arrow keys keep their usual scene shortcuts. A pointer click or loss of window focus exits control navigation.

## Editing and modal views

- Press Ctrl+, for Studio settings or Ctrl+. for project settings. Use Ctrl+F to search, Enter to finish typing, then Ctrl+Enter to browse the results. In a project picker Ctrl+Enter moves directly from search into navigation.
- Activating a text field transfers the keys to its editor. Finish editing with Enter or cancel a project field edit with Escape. The dialogue editor has its own keys. Tab advances through fields, Enter applies the draft and Escape cancels it.
- During route recording, use the configured Play key to keep the route or Escape to discard it. Active scene conflicts and drags also keep their own keyboard handling.
- Screen preview and focused text inputs inside the screen designer keep their input. Control navigation covers the Studio overlay around the designer.

## Screen designer and preview

Press **U** with a screen file open to inspect its layout. **F5** switches to the live screen. Screen readers can identify visible designer controls and controls in the live preview, including buttons, checkboxes, text fields, sliders and dropdowns. Focus and checked states update as you interact locally. The designer keeps its own keyboard and pointer handling. Even with `-atspi-actions`, its embedded controls are read-only to external clients.

Text fields use generic names. Studio omits their contents, placeholders and password lengths. Static captions and the custom-painted layout canvas stay outside the snapshot. Studio also skips clipped or overlapping controls behind other widgets and omits the embedded tree while a popup or settings panel is open. Visible button and checkbox labels and numeric slider values are available to the accessibility client.

## Linux screen readers

Start Studio with the optional AT-SPI bridge from the editor repository.

```sh
go run ./cmd/editor -atspi
```

Enable a screen reader such as Orca in the desktop session. Press **Ctrl+Enter** in Studio and use Tab to move between the controls. Studio publishes the application, window and visible controls to the desktop accessibility bus. A screen reader can query names, roles, descriptions, shortcuts, checked and selected states, and follow focus changes. The `-atspi` flag gives clients read-only access. Use Studio's keyboard controls for activation and text editing. The Linux adapter implements the [AT-SPI Accessible interface](https://github.com/GNOME/at-spi2-core/blob/main/xml/Accessible.xml) and publishes [object events](https://github.com/GNOME/at-spi2-core/blob/main/xml/Event.xml) for changes to the controls.

The bridge is off by default. When enabled, other clients on the accessibility bus can read displayed information, including unsaved field values, project names and status messages. The bridge uses the AT-SPI bus address supplied by the desktop or asks the session bus for it. It does not start a screen reader or send audio to a device. If the bus is unavailable or disconnected, Studio prints a warning to standard error and continues. Restart Studio with the flag to reconnect. Other platforms ignore the flag with a warning.

### Allow a screen reader to activate controls

Use the separate action flag when you trust other clients on the accessibility bus. It enables the bridge and also lets clients invoke visible controls, including commands that edit or save a document.

```sh
go run ./cmd/editor -atspi-actions
```

An enabled Studio control that allows activation exposes one default [AT-SPI action](https://github.com/GNOME/at-spi2-core/blob/main/xml/Action.xml), `activate`. Studio checks the current window, visible panel, control ID and repaint revision on its UI thread. It declines disabled, missing or ambiguous targets and requests made while the window is inactive or dragging. Local input takes priority. A pending request expires after 750 milliseconds. If the view changes before activation, find the control in the new view and try again. Activating a field focuses its editor. Enter text using the keyboard.

### Testing on a private bus

The optional integration test needs Linux, Unix socket access, `dbus-daemon` and `/usr/libexec/at-spi2-registryd`. It starts a private bus and registry, checks the controls and cache from a separate connection, and watches focus and removal events. The second command also uses native libatspi to inspect a fixture, activate a switch and check that a disabled button refuses activation. It needs Python 3, PyGObject and the Atspi 2.0 introspection bindings. Neither command needs a running screen reader.

```sh
TROGON_ATSPI_TEST=1 go test -count=1 ./internal/atspi
TROGON_ATSPI_TEST=1 TROGON_ATSPI_CLIENT=1 go test -count=1 ./internal/atspi
```

## Embedding Studio

Set `studio.Config.Accessibility` to receive a `studio.AccessibilitySnapshot` after each overlay repaint. The callback runs synchronously on the UI thread. For a slow adapter, queue the snapshot and return promptly. Each snapshot owns its controls slice and can be retained between frames.

The window provides a title, status, logical size and a flat list of visible controls in keyboard order. Each control has an ID, role, full name, logical bounds, state flags and, where applicable, a value and shortcut. Compare IDs across repaints to track focus. A selected list item can differ from the focused control. Disabled actions remain in the list so an adapter can describe them. Entry fields report their editing focus. Settings and dialogue snapshots exclude controls behind the modal.

For a trusted adapter, assign a fresh `new(studio.AccessibilityActions)` to `Config.AccessibilityActions`. On a worker goroutine call `actions.Activate(ctx, snapshot.Revision, control.ID)` with a deadline. Calling it from the UI callback would block dispatch. Only one request may wait at a time. A true result indicates the UI accepted the action. Check subsequent snapshots for its effect.

Embedded Screen controls follow Studio controls in tree order. Their `ReadOnly` flag is true, including when `Disabled` is false. Their IDs start with `designer/edit/` or `designer/play/` and identify paths in the current widget tree. Reordering or rebuilding the layout can change these paths. Repainting only the embedded surface also refreshes the snapshot. Viewport objects remain outside its scope.
