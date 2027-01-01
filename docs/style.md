# Themes and styling

[Application guide](guide.md) · [Widgets and layout](widgets/README.md)

Leave `Options.Theme` nil to use the system appearance when the window opens.
Goi checks the Windows app theme, macOS appearance, or Linux XDG Settings portal.
It defaults to dark when no preference is available. Open windows keep their theme.

Use `theme := goi.HighContrast()` for a high-contrast dark palette. See [visual preferences](accessibility.md#set-visual-preferences) for focus outlines and reduced motion.

For custom colors, call `goi.PrefersDark()` at startup and pass `Options{Theme: &theme}`.
An explicit theme skips the automatic lookup:

```go
theme := goi.Light()
if goi.PrefersDark() {
    theme = goi.Dark()
    theme.Accent = goi.Color{R: 236, G: 165, B: 80, A: 255}
} else {
    theme.Accent = goi.Color{R: 145, G: 76, B: 10, A: 255}
}
theme.Padding, theme.Gap = 24, 10
theme.Height, theme.FontSize = 44, 18
theme.Radius = 10
```

Use `Options.Scale` for an extra zoom factor. `Options.Font` accepts font bytes (for example via `go:embed`); the default Go Regular font is included. Set `ui.Theme` colors temporarily within a frame to style a section.

Use [NewTypeface, FontPicker and Theme.Typeface](widgets/studio.md#fontpicker) to switch fonts within a window. Set `theme.Typeface = primary.WithFallbacks(symbols, other)` to supply [additional glyphs](widgets/studio.md#font-fallback). Build the stack once before the frame loop.

## Shared themes

Run `go run ./cmd/goi-theme` or install `goi-theme` using `go install ./cmd/goi-theme`. The old `go run ./examples/themes` shortcut opens the same tool. Choose [Harbor](../internal/themeplayground/harbor.toml), [Paper](../internal/themeplayground/paper.toml) or High contrast. Drag a slider or type a value in the adjacent field. Numeric fields accept fractions and the full TOML range, even beyond the slider endpoints.

Type `sidebar` into the region field to edit just the navigation area. Try changing **radius** and **padding** around Places, then enter `toolbar` for the search strip. Clear the field to edit the whole theme. **Reset** removes an individual override. The TOML tab accepts hand edits and keeps the last valid preview on errors. Visual edits rewrite TOML formatting and remove comments.

Enter a name such as `Ocean` and choose **Save copy**. This creates `themes/Ocean.toml` under the Goi config directory. It refuses to overwrite an existing theme. Use **Load** with the name, or `go run ./cmd/goi-theme Ocean`, to reopen it. To select the theme for participating applications, put this line in `appearance.toml` alongside the `themes` directory:

```toml
theme = "Ocean"
```

For automatic selection at startup, install both themes and use:

```toml
theme_light = "Paper"
theme_dark = "Harbor"
icons = "system"
icons_dark = "lucide"
window_buttons = "right"
```

`window_buttons` also works by itself, independently of themes and icons.
Use `"left"`, `"right"` or a split layout such as `"close:minimize,maximize"`.
See [window button placement](windows.md#window-button-placement) for
the default order and live updates.

`theme.Global()` uses `goi.PrefersDark()` when either override is set. The matching override wins. If omitted, `theme` supplies the fallback, so `theme = "Paper"` plus `theme_dark = "Harbor"` also works. A mode with neither a matching override nor a fallback uses Goi's built-in appearance. Only the selected file is loaded. A fixed `theme` alone skips the OS lookup. Open windows retain their theme by default.

On Linux desktop, `stop, err := theme.WatchGlobal(changed)` opts into an
initial `Global()` result and debounced directory and portal color-scheme
updates. The config root must exist; Goi subdirectories may appear later.
The callback `func(*goi.Theme, error)` runs on a worker. Keep the last
working theme on parse errors. Nil with no error means use system defaults.
Publish the snapshot before waking an ordinary window with `goi.Waker`
and use `ui.WithTheme` for its contents, or call `surface.SetTheme` for a
[desktop surface](layer-shell.md). Call `stop()` on shutdown. Other
platforms return `errors.ErrUnsupported`. No watcher starts by default.

The directory is `os.UserConfigDir()/goi`, normally `~/.config/goi` on Linux, respecting `XDG_CONFIG_HOME`. Names exclude the `.toml` extension and cannot contain path separators. Each application owns its settings, layout and behavior.

The icon lines are optional. `icons.Global()` chooses `icons_light` or
`icons_dark`, then `icons`, then the selected theme file's `icons`
recommendation, then the desktop provider. Omit the icon lines to follow a
theme recommendation. An explicit `icons = "system"` overrides it.
Applications opt into colors and icons independently. An icon-only
`appearance.toml` leaves `theme.Global()` at the built-in defaults.

In the **Icons** tab, choose a collection and filter by icon name. **Recommend
set** writes the choice into the editable theme; **Clear recommendation**
removes it. **Save copy** preserves the recommendation without changing
`appearance.toml`. Reopening a theme previews its recommendation when
installed. See [icon selection and live desktop updates](widgets/icons.md).

Run `go run ./examples/files` to see the selected theme. Applications opt in at startup:

```go
// import "github.com/loissascha/goi/theme"
selected, err := theme.Global()
if err != nil {
    log.Print(err)
}
return goi.Run(goi.Options{Title: "Library", Theme: selected}, frame)
```

Missing `appearance.toml` returns `nil, nil`. Invalid settings or a missing selected file return a nil theme and an error. Passing nil keeps Goi's usual system appearance and touch sizing. Explicit themes supply their own metrics. Restart the application to pick up file changes.

Use `mobile := goi.TouchTheme(t)` when supplying your own touch theme. It enforces minimums of 48 for control and row height, 10 for gap and 17 for font size, including after applying region overrides. An unset row height still follows control height. It also raises undersized button, tab, menu, table, list and tree heights in shared widget styles without changing the source theme. Explicit per-call widget dimensions still take precedence.

For a private look, use `theme.Parse(embeddedTOML)` or `theme.Load(path)` and pass the resulting `goi.Theme` by address. Neither reads the global selection. Applications can also use just the core Go API below. The TOML dependency is confined to the optional `theme` package.

### Theme file

```toml
base = "dark"
icons = "lucide" # optional recommendation, before the first table

[colors]
accent = "#78DFCA"
panel = "#1D2D38"
raised = "#34505E"
sunken = "#14232C"

[metrics]
radius = 4
row-height = 28

[regions.sidebar.colors]
background = "#14232C"
selection = "#78DFCA"
on-selection = "#12292A"

[regions."library.preview".metrics]
gap = 0
```

Start from `dark` (default), `light` or `high-contrast`. All other keys are optional. Both the root and every region accept the same `colors` and `metrics` tables. Use hex RGB or RGBA strings, including short forms; all-zero RGBA is reserved for inheritance. Unknown properties, invalid colors and out-of-range dimensions produce errors.

| Color keys | Where they apply |
|---|---|
| `background`, `surface`, `hover` | Window, base surfaces and hover fills |
| `panel`, `raised`, `sunken` | Panels, interactive controls and text inputs. Panels default to the midpoint of background and surface. Raised inherits surface; sunken inherits raised. |
| `overlay`, `header`, `sidebar` | Menus, modals and popovers; menu/table headers and the `header` and `toolbar` regions; the `sidebar` region |
| `text`, `muted`, `disabled` | Primary, secondary and disabled text |
| `accent`, `on-accent`, `focus` | Accent, primary button text and focus marks. Keyboard navigation retains its contrasting accessibility ring. |
| `selection`, `on-selection` | Selected rows and their text in lists, trees, collections and tables. Text editing has its own `TextFieldStyle.Selection`. |
| `border`, `divider` | Control outlines and separators |
| `success`, `warning`, `danger` | Application feedback; danger also supplies destructive buttons and error labels |

Metrics are logical units: `padding` (0–256), `gap` (0–128), `height` and `row-height` (8–256), `font-size` (6–128), `radius` (0–128), `border-width` (0–16). Choose heights that fit your font. `row-height` defaults to `height`; grid tiles keep independent sizing. Explicit widget styles take precedence, including the high-contrast base's outlined controls.

## Named regions

`UI.RegionPanel` paints the region's background with its local radius and padding. The playground and files example use it for the toolbar, sidebar, content and status bar. For a transparent scope or custom panel, `UI.Region` applies the same named override with the layout and ID semantics of `WithTheme`, adding no padding, clipping or background.

```go
ui.RegionPanel("sidebar", func(side *goi.UI) {
    side.Button("home", "Home")
})
```

Names are exact, case-sensitive strings. Quote names containing dots in TOML. Nested regions inherit the current values, including local Go changes. Unknown names inherit unchanged. `sidebar` uses `Theme.Sidebar` and `header`/`toolbar` use `Theme.Header` as local background and panel defaults when set. Explicit region overrides apply afterward. For a custom widget, `ui.Theme.ResolvedColors()` supplies a snapshot with palette fallbacks filled in. Keep the original theme for further inheritance.

| Suggested name | Purpose |
|---|---|
| `toolbar` | Commands and navigation |
| `sidebar` | Folders, bookmarks or other navigation |
| `content` | Main working area |
| `statusbar` | Status and summary information |
| `header` | Window or section heading |
| `inspector` | Properties or details pane |
| `preview` | Secondary content preview |
| `dialog` | Application-defined dialog content |

The playground and file browser use the first four names. Applications choose which regions to expose; widgets do not infer them from layout. Document additional names alongside the application. For private Go overrides, assign the map once before opening a window:

```go
t := goi.Dark()
t.Regions = &goi.Regions{
    "library.preview": func(local goi.Theme) goi.Theme {
        local.Gap = 2
        local.Raised = local.Hover
        return local
    },
}
```

`t.Region("library.preview")` returns the same local theme without laying out anything. Treat shared region maps and style sheets as immutable. Keep region functions cheap: they run during layout. The TOML loader parses colors and validates dimensions before rendering.

## Presets

Presets return ordinary `LabelStyle` or `ButtonStyle` values using the current
region's theme. Customize the result without changing any other control:

```go
ui.Label("Account", ui.HeadingStyle())
ui.Label("Only you can see these details.", ui.CaptionStyle())
if invalid { ui.Label("Enter an email address.", ui.ErrorStyle()) }

save := ui.PrimaryButton()
save.Radius = 12
ui.Button("save", "Save changes", save)
ui.Button("cancel", "Cancel", ui.OutlineButton())
```

`GhostButton()` has a transparent resting surface. `DangerButton()` and
`ErrorStyle()` use `Theme.Danger`. `PrimaryButton()` uses `Theme.Accent` and
chooses black or white text by contrast unless `Theme.OnAccent` is set.

## Widget styles and scoped defaults

Most controls accept one optional style, or options with a `Style` field when
behavior is configurable. The short calls still use the built-in appearance.
Use `Theme.Styles` to share defaults across a window:

```go
theme := goi.Dark()
theme.Styles = &goi.WidgetStyles{
    Button:    goi.ButtonStyle{Align: goi.AlignCenter, Radius: 10},
    Scrollbar: goi.ScrollbarStyle{Width: 10, Padding: 2},
    TextField: goi.TextFieldStyle{BorderWidth: 1, FocusBorderColor: theme.Accent},
    Table:     goi.TableStyle{RowHeight: 32},
}
// Pass &theme in goi.Options.Theme.
```

Nonzero fields on a call override the corresponding sheet fields. Colors,
paints and nested structs are each a single field. Zero values (including
`false`) inherit. To clear a sheet setting, copy the sheet and reset that
field. Use `goi.Solid(goi.Color{})` for an explicitly transparent paint.
Where a radius or padding inherits a nonzero default, a negative value
requests square corners or no padding. `Surface` supplies shared backgrounds
and outlines for standard interactive controls, underneath widget styles.

```go
ui.Label("Storage", goi.LabelStyle{FontSize: 24, Height: 36})
ui.Label("Choose a destination for saved files.", goi.LabelStyle{
    Text: ui.Theme.Muted, FontSize: 14, Wrap: true, Height: 20,
})
ui.Space(8)
ui.Disabled(path == "", func(body *goi.UI) {
    if body.Button("save", "Save", goi.ButtonStyle{
        Background: goi.Solid(body.Theme.Accent),
        Text: body.Theme.Background, HoverText: body.Theme.Text,
        DisabledBackground: goi.Solid(body.Theme.Surface),
    }) {
        save(path)
    }
})
```

`Disabled` still runs layout. Its controls skip queued actions, pointer hits,
keyboard focus and tab stops, including through panels, splits and scroll
areas. `WithTheme` uses the same scoped layout without adding a surface.
Use the callback's UI for the whole region. A theme copy shares the pointer
to its stylesheet, so copy the sheet too before editing its fields:

```go
compact := ui.Theme
compact.Height, compact.Gap, compact.FontSize = 30, 4, 14
var sheet goi.WidgetStyles
if compact.Styles != nil { sheet = *compact.Styles }
sheet.Button.Radius = -1
compact.Styles = &sheet
ui.WithTheme(compact, func(body *goi.UI) {
    body.Button("browse", "Browse")
})
```

Font sizes are in logical units. Measurement, wrapping, hit testing and glyph
rendering use the same size, including inside panels. The window caches glyphs
by physical size while in use.

See the [widget references](widgets/README.md) for individual options and the
[showcase](../examples/showcase) for working examples. When migrating code
that stores UI methods as function values, include the new variadic parameter
in the type or use a wrapper. Use keyed literals for extensible structs.

## Panels

Use a [panel](widgets/panel.md) to give a group of widgets its own background, padding and rounded corners:

```go
ui.Panel(goi.PanelStyle{
    Background: goi.LinearGradient(ui.Theme.Surface, ui.Theme.Background),
    Radius:     12,
    Padding:    16,
}, func(body *goi.UI) {
    body.Label("Storage")
    body.Label("12 GB available")
})
```

For a solid fill, use `Background: goi.Solid(ui.Theme.Surface)` or pass a custom `goi.Color` to `goi.Solid`. Set `BorderColor: ui.Theme.Hover` and `BorderWidth: 1` for a thin outline.

## Images and backgrounds

Use `ui.Image(photo, 180)` for a row or `ui.Background(goi.ImageBackground(photo))` for wallpaper. Backgrounds paint in declaration order, so put the window background first.

The [image demo](../examples/images/main.go) works without assets. Pass a file to try your own: `go run ./examples/images photo.jpg`. See [images and backgrounds](widgets/images.md) for decoding, fitting and custom drawing.
