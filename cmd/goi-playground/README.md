# Goi Playground

Run `go run ./cmd/goi-playground` from the repository root. Choose an example or start with **Blank**. Try this:

```go
var page int
cols := u.Split(goi.Dynamic(), goi.Flex(1))
cols[0].Button("new", "New")
cols[1].Tabs("tabs", []string{"Files", "Details"}, &page)
if page == 0 {
    row := cols[1].Columns(2)
    row[0].Label("Name")
    row[1].Label("Size")
}
if page == 1 {
    cols[1].Label("Select a file")
}
```

Change `"New"` to `"Create a document"`. The first column grows to fit its button on the next frame and the second takes the remaining width. Click **Details** to see the nested columns disappear from the measurements.

* **Fit** follows the window and divider. Type a width or height, drag the arrows beside the fields or choose a preset to lock the preview size. Scroll to see larger layouts. Dimensions are logical units; presets simulate sizes only. `u.AvailableWidth()` excludes theme padding.
* **Dark**, **Light** and **Touch** change the preview theme. Track measurements show each group's widths or heights in declaration order, excluding gaps.
* The editor marks errors and keeps the last valid preview interactive. Each example retains its own draft in memory until you quit. Copy code you want to keep. **Reset state** clears widget variables in the current example.

## Supported Go

Enter statements for a `*goi.UI` named `u`. The playground parses a limited subset with Go's parser and calls Goi directly. It accepts no imports, loops, arbitrary functions, event handlers or style arguments. Buttons show normal press feedback without application actions.

* Declare `var page int`, `var enabled bool`, `var text string` or `var level float32` at the top level. Variables persist across edits by name and type. In an application, move these declarations **outside** the frame callback.
* Assign `Columns(n)`, `Split(...)`, `SplitVertical(...)` or `Splitter("id", &level, 150)` with `:=`. Use `goi.Fixed(n)`, `goi.Dynamic()` and `goi.Flex(weight)` for tracks. Use literal indices and finish all children before resuming the parent.
* Use `Label("text")`, `Label(text)`, `Space(12)`, `Button("id", "Label")`, `Tabs("id", []string{"A", "B"}, &page)`, `Checkbox("id", "Label", &enabled)`, `TextField("id", "Hint", &text)`, `Slider("id", &level, 0, 1)` and `Progress(level)` or `Progress(0.5)`. Give every control a unique, nonempty ID across all branches.
* Use separate `if` blocks with `page == 0`, `enabled`, `u.AvailableWidth() < 500` or `u.AvailableWidth() >= 500`. A group created in a block is local to it. Validation conservatively treats any branch that resumes a parent as closing its existing children.

Limits: 32 KiB of source per draft, 64 tracks per group, 512 tracks total, 64 tabs per strip and 16 nested conditions.
