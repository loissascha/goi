# Configurable shortcuts and localized layouts

[Application guide](guide.md) · [Example source](../examples/preferences/main.go) · [Keyboard shortcuts](widgets/menu-bar.md#keyboard-shortcuts) · [Layout](layout.md)

```sh
go run ./examples/preferences
```

1. Press Ctrl+J to enlarge the reading sample, or Cmd+J on macOS.
2. Change **Larger text** to `Primary+K` and press Enter. The two commands conflict. The toolbar still shows the working shortcuts.
3. Enter `Primary+L` instead and apply it. Try Ctrl+L (Cmd+L on macOS). Clear the field and apply to remove that shortcut. **Restore defaults** resets both bindings.
4. Choose **Deutsch**, enable **Anordnung spiegeln** and narrow the window. Labels move above their fields, the buttons stack and the toolbar wraps. Tab through the controls and try the arrow keys on the language tabs.

The sample keeps changes in memory. It uses English and longer German translations so you can test layout direction independently of text direction.

## Bind commands by stable ID

```go
defaults := []goi.Tool{
    {ID: "open", Label: "Open", Shortcut: goi.Shortcut{Mods: goi.ModShortcut, Key: 'O'}},
    {ID: "save", Label: "Save", Shortcut: goi.Shortcut{Mods: goi.ModShortcut, Key: 'S'}},
}
overrides := map[string]string{"open": "Primary+Shift+O", "save": ""}
tools, err := goi.BindShortcuts(defaults, overrides)
```

Keep the defaults and user settings in application state. On startup and after settings changes, call `BindShortcuts`. Replace the active tools only when `err == nil`. The returned slice works with `Toolbar`, `ConfiguredToolbar` and `CommandPalette`. Use each tool's `Shortcut` in corresponding menu items. `Shortcut.String()` formats a display label. Save the original override strings to keep `Primary` portable.

- A missing key keeps the default. An empty string clears the binding. Unknown IDs in saved settings are ignored.
- An empty or duplicate tool ID, malformed shortcut or conflicting chord rejects the whole update. Conflicts include disabled tools so enabling a command later is safe. Validation covers the supplied list only.
- Use `goi.ParseShortcut("Primary+Shift+S")` for a single binding. Modifiers are `Primary` (Cmd on macOS, Ctrl elsewhere), `Ctrl`, `Shift`, `Alt`, and `Super` (`Cmd`). Follow them with one graphic character, `Space`, `Esc` or `Escape`. `Ctrl++` denotes the plus key. Case and surrounding spaces are ignored.
- Letters are the most portable choice. The OS, keyboard layout, focused editor and local widget bindings can affect delivery. Parsing a combination does not register a global hotkey. See [shortcut precedence](widgets/menu-bar.md#keyboard-shortcuts).

## Translate labels and mirror rows

Keep translations in the application and use stable IDs across languages. Measure translated labels with `MeasureText`, wrap explanatory text, and stack controls when the available width gets too small. Change the window title with `ui.Window().SetTitle`. In an on-demand window, request another draw when a setting affects controls already laid out.

```go
if mirror {
    ui.Direction = goi.RightToLeft
}
row := ui.Split(goi.Fixed(140), goi.Flex(1))
row[0].Label(titleLabel)
row[1].TextField("title", "", &title)
row[1].Describe("title", goi.Accessible{Name: titleLabel})
```

`LeftToRight` is the default. Set `Direction` before layout each frame. Children inherit it and can override it locally. With `RightToLeft`, column zero starts on the right, retaining its width and ID. Tab still follows declaration order. Toolbars start on the right, and tab strips mirror their hit targets and arrow navigation. Default labels align to the starting edge; explicit `AlignLeft` and `AlignRight` remain physical. Checkboxes, radio indicators and toggle placement follow direction.

This covers row layout and common controls. Editors, canvas coordinates, complex tables, docking and menus still need individual review. Goi does not yet perform bidirectional text layout or complex-script shaping. A mirrored English or German preview cannot validate Arabic or Hebrew text editing.
