# Create and ship an app with `goi`

[Release checks](release-checks.md) · [Manifest example](../examples/starterchecklist/goi.toml) · [Manual packaging](shipping.md)

## Install the CLI and create an app

With [Go 1.27.4 or newer](https://go.dev/dl/), install the CLI directly from the module. The first release with `cmd/goi` is v1.15.0. If your proxy still returns an older version, replace `@latest` with `@v1.15.0`.

```sh
go install github.com/loissascha/goi/cmd/goi@latest
goi new --name "Goi Notes" --id org.example.GoiNotes notes
cd notes
goi doctor linux --check
goi test
goi run -- -smoke
goi run
goi package linux --format tar,deb
goi package windows
goi serve web --format pwa -- -routes /notes/
```

Click **Add one** and **Reset**, then close the desktop window. Open `http://127.0.0.1:8080/notes/` for the web version. Stop the server with Ctrl+C. Outputs are under `dist/`. Keep the generated `go.mod`, `go.sum`, icon and source. Replace the sample module path, ID, homepage, artwork, publisher and licensing before release. Match `Options.AppID` to the installed ID. Changing CLI metadata never rewrites application code.

`goi new` requires a new directory. It uses the CLI's release tag or `@latest` for development builds.

`goi version`, `goi playground` and `goi theme` work outside a project. `goi test -- -race` runs `go test -race ./...`. `goi build [target]` creates a standalone desktop executable (Windows GUI subsystem); universal macOS, web and mobile use their native builders. `goi doctor [target]` reports tools and optional components; `--check` compiles into a temporary directory, including a debug APK or simulator app for mobile. A missing optional tool only blocks its own feature. Linker or pkg-config results cannot confirm a sandbox, device, codec or driver will work.

## For contributors: test a local checkout

From the repository root, build a separate CLI and point the starter at your working tree:

```sh
go build -o ./dist/goi ./cmd/goi
./dist/goi new --local . ../counter
```

`--local` adds a machine-specific `replace` to the new project's `go.mod`. Remove it and pin a published Goi version before sharing.

## Configuration

Run in the project directory. Precedence: built-in defaults, optional `./goi.toml`, explicit CLI flags, then native flags after `--`. Use `goi package --help`. `--out` sets the exact destination; otherwise `output` is the parent of the target directory. `goi package` uses `targets` in order or the host; `goi package linux` selects just Linux. The first error stops the batch; completed formats remain. Example:

```toml
name = "Goi Notes"
id = "org.example.GoiNotes"
version = "1.2.0"
build = 7
package = "."
output = "dist"
description = "Edit short notes"
icon = "icon.png"
publisher = "Example Team <team@example.org>"
homepage = "https://example.org/notes"
license = "MIT"
license_file = "LICENSE"
targets = ["linux", "windows", "web"]
mime = ["text/plain"]
extensions = [".txt"]
permissions = ["network", "audio"]

[platform.linux]
formats = ["tar", "flatpak", "appimage", "deb", "rpm"]
arch = "amd64"
[platform.windows]
formats = ["zip"]
[platform.web]
formats = ["pwa"]

[dependencies]
deb = ["libgstreamer1.0-0"]
rpm = ["gstreamer1"]
```

Only declare associations your app handles and permissions it needs. Supply the listed files or omit their fields. Unknown keys fail. Default name: directory basename; ID: `org.example.` plus a sanitized basename. Use three or more dot-separated identifier components beginning with letters, and at least two characters in the last one. Prefer ASCII letters and digits for portability. The lowercase last component becomes the binary and Linux package name; underscores become hyphens. Choose a distinctive suffix to avoid collisions. Defaults: `1.0.0`, build `1`, `package = "."`, `output = "dist"`, development icon and `LicenseRef-proprietary`. Set your actual SPDX identifier and notices. Metadata uses single lines, a three-part numeric version, positive build up to 2100000000, local paths and a square PNG up to 4096 px. Use `./cmd/myapp` for nested main packages.

Use `--name`, `--id`, `--version`, `--build`, `--icon`, `--package`, `--arch` and `--format` to override settings. Desktop architectures: `amd64`, `arm64` (default host), plus `universal` for macOS. Default formats: Linux `tar`, Windows `zip`, macOS/iOS `app`, Android `apk`, web `static`. Choose one format at a time for mobile and web. Keep passwords out of flags, TOML and source control. Native builder flags and diagnostics remain available through `goi-android`, `goi-ios`, `goi-web`, `goi-bundle` and the existing playground commands.

## Linux

```sh
goi package linux --format all --fetch-runtime
goi package linux --format appdir,manifest
goi package linux --format deb,rpm --build 2
```

`all` builds the five distributable formats with one compilation. Names include the version, build and Go architecture. Use a new build or `--out` for existing AppDir or manifest directories. The tree includes `bin`, a desktop entry, 256 px icon, AppStream XML, license notice, and `license_file` or a local `LICENSE` if present. Desktop MIME associations pass local paths via `%F`. Embed assets or arrange their installation yourself.

| Format | Requirements and use |
|---|---|
| `tar` | Built in. Extract the `.tar.gz` into a private directory and run `bin/<slug>`. For user menu integration put `bin` on PATH and merge `share` under `~/.local/share`. |
| `deb` | Built in, Debian 2.0 ar with gzip control and payload, `libc6` plus declared dependencies. Inspect with `dpkg-deb -I` and `-c`. Use `apt install ./file.deb` on a test system. |
| `rpm` | Install `rpmbuild` (`rpm-build` on Fedora, `rpm` on Ubuntu). Includes a sibling `.spec` for review. Inspect `rpm -qpl file.rpm` and `rpm -qpR file.rpm`. Sign with your distribution's signing tools before publishing. |
| `appdir`, `appimage` | Move the `.AppDir` and run `AppRun`. For `.AppImage`, use `mksquashfs` with `--fetch-runtime` or point `GOI_APPIMAGE_RUNTIME` at a trusted, matching bare type-2 runtime. Without either, the CLI calls `appimagetool`. Make the downloaded app executable. If FUSE is unavailable use `./file.AppImage --appimage-extract-and-run`. |
| `flatpak` | Install `flatpak`. The builder exports a prebuilt payload and makes a single-file bundle. The target needs `org.freedesktop.Platform//25.08`. Install/update with `flatpak install --user --bundle ./file.flatpak`, run `flatpak run org.example.GoiNotes`, remove with `flatpak uninstall --user org.example.GoiNotes`. |
| `manifest` | In `.flatpak-src`, run `flatpak-builder --disable-download build org.example.GoiNotes.json` with the matching Platform and SDK 25.08 already installed. `payload/` contains the target binary and metadata. This is an offline repack, not a source build for Flathub. |

Flatpak starts with Wayland and fallback X11. Optional `permissions`: `network`, `audio` (Pulse socket, including capture), `graphics` (DRI), `ipc` and `notifications`. Use portal pickers for files. No blanket home access. Network downloads by Goi for AppImage are opt-in, size-limited and checksum-verified; upstream asset rotation can require a newer CLI or an offline runtime. Check third-party licenses before distributing.

On shared CI runners, set `GOI_APPIMAGE_TOKEN` to a short-lived, read-only
GitHub token for `--fetch-runtime` to avoid the anonymous API quota. The CLI
removes the authorization header on redirects and checks the same pinned
checksum for authenticated and anonymous downloads.

Portable artifacts rely on the target's fonts, desktop and dynamically loaded libraries. Provide suitable fonts and xkbcommon; accelerated graphics need EGL/GLES drivers. [WebView](webview.md) uses WebKitGTK 4.1. [Video](video.md) needs GStreamer app/base/good and the appropriate codecs; frame extraction uses FFmpeg. [Sound](sound.md) needs a Pulse-compatible server. Add distro dependencies or supply missing sandbox libraries for your features. Test software rendering and unavailable optional services explicitly.

## Windows

`goi package windows --format zip,installer` embeds version information, artwork and a per-monitor V2 DPI manifest. Each version component and build must fit in 16 bits. Install NSIS 3 (`makensis`) for the per-user installer. It registers a Start menu shortcut, optional Open With associations and an uninstall entry. Close the app before upgrading with the same ID. No recursive deletion of application data. Supply additional runtime DLLs separately if required. To sign and verify the executable and installer, put Windows SDK `signtool` on PATH, set `GOI_WINDOWS_CERT_SHA1` to the certificate store thumbprint and optionally `GOI_WINDOWS_TIMESTAMP` to an HTTPS timestamp service. Without the selector builds are unsigned.

## Apple

Use macOS and full Xcode. For local testing omit the signing and notary flags. Choose fresh output paths.

```sh
goi package macos --arch universal --format dmg -- -sign "$DEVELOPER_ID" -notary-profile "$PROFILE"
goi package ios --format app -- -run
goi package ios --format ipa -- -team "$TEAM_ID" -export-options ExportOptions.plist \
  -privacy-manifest PrivacyInfo.xcprivacy -entitlements App.entitlements
```

The [macOS builder](macos-packaging.md) creates an app, optionally submits a ZIP using the named Keychain profile, staples and validates the app, creates a compressed DMG with an Applications link, then signs and optionally notarizes the disk image. `-camera` and `-microphone` take usage explanations. Use Developer ID Application for distribution.

[iOS](ios.md) requires Apple silicon. `archive` produces an `.xcarchive` for a generic device. `ipa` additionally invokes Xcode export; provide your reviewed export options with **destination export** for local output. Use `-profile "Distribution Profile"` for manual distribution signing or leave signing to Xcode. The device privacy manifest and entitlements are optional inputs; review required-reason APIs and include truthful usage descriptions via `-camera`, `-microphone` and `-local-network` as applicable. Xcode can contact Apple to update profiles. Validate the archive and permissions in Organizer before uploading.

## Android and web

```sh
goi package android -- -abi x86_64
goi package android --format aab --build 8 -- -release -keystore "$KEYSTORE" -key-alias upload -internet
goi package web --format pwa -- -routes /notes/
```

Follow [Android setup](android.md) and [release signing](android-release.md). Set `BUNDLETOOL_JAR`, `GOI_ANDROID_STORE_PASS` and, if needed, `GOI_ANDROID_KEY_PASS` outside the project. Build numbers become version codes. Use `-tv` for TV. For [web deployment](web.md) publish the complete directory over HTTPS, serve Wasm as `application/wasm`, and configure HTML navigation fallback under the selected prefix. Test a new service worker with existing tabs and then offline. Use separate output directories for static and PWA deployments.
