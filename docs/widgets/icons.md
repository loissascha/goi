# Widget icons

[Widgets](README.md) · [Label](label.md) · [Button](button.md) · [Canvas](canvas.md)

## System and file icons

Import `github.com/loissascha/goi/icons`. Construct a set before `goi.Run`.
Use `Preview` in a frame, including on-demand windows:

```go
set := icons.Global()
err := goi.Run(goi.Options{Title: "Files", OnDemand: true}, func(u *goi.UI) {
    result := set.Preview(icons.Request{
        Name: icons.Folder, Size: 24, Scale: u.Scale(),
    }, u.Waker())
    u.IconLabel(result.Icon, "Projects", goi.LabelStyle{IconSize: 24})
})
```

`Preview` immediately supplies a Lucide placeholder on a miss. The set
coalesces duplicate requests, processes up to 128 queued keys on a worker
and wakes interested windows. Query again on redraw. `Pending` distinguishes
loading from a final fallback; `Source` reports the provider or theme.
For long lists use `CollectionOptions.Icon` as in [files](../../examples/files/main.go).
It runs for visible cells, preserves explicit thumbnails and leaves the model
unchanged. Set `Directory` for known folders. Supply only trusted local paths
or Android content URIs in `Path`. Use `MIME` for browser picks and other
virtual documents. File icons do not decode document thumbnails.

`Resolve` and these convenience methods can perform I/O. Use them during
setup or on workers:

```go
folder := set.Lookup(icons.Folder, 24)
pdf := set.FileType("application/pdf", 32) // also accepts ".pdf"
file := set.File(path, 32)
app := set.Application(id, 48)
disk := set.Volume(mount, 48)
place := set.SpecialFolder(directory, 32)
```

`System()` uses the platform provider. `Lucide()` always uses embedded
artwork. `Open("MyIcons")` selects an installed freedesktop theme.
`Names()` lists portable names. `Themes()` enumerates indexed themes.
`Global()` reads `appearance.toml` beside the `themes` directory:

```toml
icons = "system"
icons_light = "MyIcons"
icons_dark = "lucide"
```

All three keys are optional. A matching light/dark setting wins, followed
by `icons`, the selected theme document's `icons` recommendation, then
system defaults. If the chosen collection is unavailable, `Global()` uses
the system provider. `Open(name)` requests that exact theme and its
fallbacks. The Icons tab in `goi-theme` previews, filters and sets
recommendations. `theme.Global()` works independently. Call `set.Reload()`
outside layout and request a redraw after changing preferences or assets.

Install trusted themes under `<goi config>/icons/MyIcons/index.theme`.
The loader searches indexed fixed, threshold and scalable directories by
physical size (logical size × scale, capped at 512), follows inheritance
and checks hicolor. PNG and SVG are supported. Symbolic variants use
the widget tint. Missing artwork falls back to Lucide.

* Linux checks the active desktop's settings, XDG theme directories, desktop
  entries and MIME mappings. On amd64/arm64, optional librsvg handles
  fixed-color SVG artwork; other SVGs use Goi's portable subset.
* Windows uses Shell stock and file icons and Segoe Fluent/MDL2 glyphs.
  Supply an executable path for applications.
* macOS uses NSWorkspace (including bundle IDs) and SF Symbols.
  iOS uses SF Symbols where available.
* Android uses framework drawables, package names, MIME handlers and
  document provider icons subject to visibility and URI permissions.
  Rebuild with `goi-android` to include the bridge.
* Web and builds without a native provider use bundled symbols by default.

### Linux desktop selection

`System()` uses the first recognized desktop in `XDG_CURRENT_DESKTOP`.
When absent, it checks `XDG_SESSION_DESKTOP` and `DESKTOP_SESSION`.
Installing another desktop does not by itself change the session.

| Session | Preferred source |
|---|---|
| Plasma | `kdeglobals` in the user config directory, then `XDG_CONFIG_DIRS` (including Plasma's `kdedefaults`); default Breeze |
| GNOME, Ubuntu, Budgie, Pantheon | `gsettings get org.gnome.desktop.interface icon-theme` |
| Cinnamon, MATE | `org.cinnamon.desktop.interface` or `org.mate.interface` via `gsettings` |
| Xfce | Xfconf `/Net/IconThemeName`, then saved `xsettings.xml` |
| LXQt, LXDE | `lxqt/lxqt.conf` or `lxsession/LXDE/desktop.conf` |

Other sessions such as Sway and Hyprland use the desktop portal,
xsettingsd, GTK settings and finally GNOME GSettings when available.
Shared fallback settings can reflect another desktop. If a selected theme
has no installed index, Goi checks installed defaults before using Lucide.
Use `icons` in `appearance.toml` to pin a collection.

For live updates, call `stop := set.Watch(u.Waker())` once on the first
frame and invoke `stop()` when the window closes. The playground and files
example do this. The worker monitors existing settings directories and,
where applicable, D-Bus notifications. It rechecks the desktop selection
after changes and wakes the window when the theme changes. Explicit sets
stay pinned. Use `Reload()` for Goi preference edits, newly installed
assets or environments that don't deliver desktop notifications.

## Raster artwork

`icon, err := goi.NewImageIcon(img)` snapshots a nonempty `image.Image`
up to 4096 pixels per side. Auto and Original preserve colors. Monochrome
tints its alpha mask. `icon.Symbolic()` makes that the default for a copy.

## SVG artwork

Import `_ "embed"` and put an SVG file next to your Go source. Parse it once
before calling `goi.Run`, then reuse the icon in every frame.

```go
//go:embed save.svg
var saveSVG []byte

func main() {
    save, err := goi.NewSVGIcon(saveSVG)
    if err != nil {
        log.Fatal(err)
    }
    err = goi.Run(goi.Options{Title: "Icons"}, func(ui *goi.UI) {
        ui.Icon(save, 32)
        ui.IconLabel(save, "Local copy")
        if ui.IconButton("save", save, "Save") {
            ui.Toast("Saved", 0)
        }
        if ui.IconButton("quick", save, "") {
            ui.Toast("Quick save", 0)
        }
        ui.Tooltip("quick", "Quick save")
    })
    if err != nil {
        log.Fatal(err)
    }
}
```

`Icon` reserves the requested height and aligns left. Labels and buttons use
`Theme.FontSize` and `Theme.Gap`. An empty button label centers the icon;
use a [fixed column](split.md) for a compact toolbar button. The default tint follows the text color.

Pass `IconStyle{Tint: c, Align: goi.AlignRight}` to `Icon`. `IconLabel` and `IconButton` take `LabelStyle` and `ButtonStyle` respectively. Both support `IconSize`, `IconTint`, `IconGap` and `TrailingIcon`; alignment positions the icon and text together.

For custom placement and color, use window coordinates inside a canvas:

```go
ui.Canvas(48, func(_ *goi.Renderer, bounds goi.Rect) error {
    return ui.DrawIcon(save, bounds, ui.Theme.Accent)
})
```

## Colors and theming

`goi.IconAuto` is the default. A `fill="#ff9900"` stays orange while a
`stroke="currentColor"` follows the tint. A shape with no fill specified
uses SVG's default black fill. `goi.IconOriginal` resolves `currentColor`
to black. To keep the old behavior for an existing fixed-color asset, use
`goi.IconMonochrome` or change the SVG paint to `currentColor`.

```go
ui.Icon(logo, 48)
ui.Icon(logo, 48, goi.IconStyle{Mode: goi.IconMonochrome, Tint: ui.Theme.Accent})
ui.IconLabel(logo, "Account", goi.LabelStyle{IconMode: goi.IconOriginal})
ui.IconButton("brand", logo, "Home", goi.ButtonStyle{IconMode: goi.IconOriginal})
```

`goi.LoadSVGIcon("save.svg")` loads from disk. For a wide logo or large
illustration, see [SVG images](images.md#svg-logos-and-illustrations).
Goi supports the SVG subset handled by `oksvg`. It caches monochrome masks
up to 128 physical pixels per side and scales them for larger widgets.
Full-color artwork uses the image cache.

## Optional Lucide icons

Import `github.com/loissascha/goi/icons/lucide` for a
[small collection](../../icons/lucide/icons.go) of embedded icons.
Include the [license notices](../../icons/lucide/LICENSE) when distributing them.

```go
ui.Icon(lucide.Home, 24)
ui.IconLabel(lucide.Folder, "Documents")
if ui.IconButton("save", lucide.Save, "Save") {
    ui.Toast("Saved", 0)
}
```
