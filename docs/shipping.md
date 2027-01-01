# Shipping a Goi application

Start with the [unified CLI](cli.md) for Linux tar, DEB, RPM, Flatpak and AppImage, Windows ZIP and NSIS, macOS app and DMG, Android, iOS and web. The manual recipes below remain available. Use the [release checklist](release-checks.md) before publishing.

[Starter apps](starters.md) · [Application guide](guide.md) · [Backends and renderers](backends.md) · [Window and launcher icons](icons.md)

For browsers, publish one static build. For desktop, build one package for each operating system and CPU architecture you support. Your users don't need Go installed. These examples package an app called **Notes**, version `1.2.0`, with its main package in the current directory. Substitute your own name and replace `.` with `./cmd/notes` if that's where `main` lives.

If you import `goi/icons` or `goi/icons/lucide`, include the [Lucide and Feather license notices](../icons/lucide/LICENSE) with your distribution. The system resolver includes bundled fallback artwork. Check separate redistribution rights before packaging third-party icon themes. See [shared appearance settings](style.md#shared-themes) and [widget icons](widgets/icons.md) for user configuration.

| Target | Deliverable | Build environment |
|---|---|---|
| [Browser](#browser) | Contents of `dist/web/` | Go with `js/wasm` support |
| [Android](android-release.md) | [Debug APK](android.md), signed release APK or Play App Bundle | Linux x86_64 or Apple silicon Mac, Go, JDK, Android SDK and NDK, bundletool for AABs |
| [iOS](ios.md) | Simulator `.app` or [development-signed device build](ios.md#physical-iphone-or-ipad); TestFlight and App Store export pending | Apple silicon Mac, Go and full Xcode |
| [Windows](#windows) | ZIP with `Notes.exe` and any required DLLs | PowerShell, or cross-compile the executable |
| [Linux](#linux) | `.tar.gz` with the executable, launcher and icon | A Linux shell with `tar` |
| [macOS](#macos) | ZIP containing a signed `.app` | macOS with Apple Command Line Tools |

## Media dependencies

If your app uses [video](video.md), [microphone input](sound.md#microphone-input) or a [camera](camera.md), test the packaged app on a clean target with the formats and devices you support. Check permission denial and missing codecs. Keep the rest of the app usable if a device or decoder is unavailable.

- **Linux:** declare GStreamer 1.x, its base and good plugins, audio output and the required codecs for video playback. For `FrameAt`, also provide `ffprobe` and `ffmpeg` on `PATH`. See the [runtime checklist](video.md#linux).
- **Windows:** target Win32 amd64 for video and frame extraction. Check Media Foundation availability on Windows N. The optional [Direct3D 11 renderer](win32.md#direct3d-11) uses the system shader compiler.
- **macOS:** pass `-camera` or `-microphone` with a clear usage description to [goi-bundle](macos-packaging.md) for each device you access.
- **Android:** select the [builder flags](android.md#build-a-debug-apk) for network access, capture and background playback individually. Review the [production distribution requirements](android-release.md).
- **iOS:** supply a usage description with `-camera` or `-microphone` for each capture device. [Background audio](ios.md#files-network-and-media) requires `-background-playback` and an opt-in for each session.
- **Web:** serve capture apps over HTTPS or loopback. Test playback from a user gesture and check codec and audio track support in the browsers you ship for.

## Browser

From your [web-enabled application module](web.md#build-your-app), choose a standard build or an installable build with offline support:

```sh
go run github.com/loissascha/goi/cmd/goi-web .
go run github.com/loissascha/goi/cmd/goi-web -pwa -name Notes .
```

Publish the contents of `dist/web/` to a static HTTPS host. Follow the [deployment checklist](web.md#publish-to-a-static-host) to verify paths, compression, MIME types and updates. The remaining packaging steps apply to desktop builds.

## Prepare the app

Run `go test ./...` from your application module. Pick a stable application ID such as `io.example.Notes` for `goi.AppOptions.ID` and the installed launcher. For a standalone `goi.Run` window, `Options.AppID` sets the Wayland identity. Set the installed Windows and macOS icons separately from `Options.Icon`.

Launchers can start your app in a different working directory. Embed read-only files such as pictures, fonts and sounds so they travel with the executable:

```go
import _ "embed"

//go:embed assets/regular.ttf
var fontBytes []byte

// In main, pass goi.Options{Title: "Notes", Font: fontBytes} to goi.Run.
```

Keep editable settings outside the installation directory. For example, use `os.UserConfigDir()` and create an app-specific subdirectory with `os.MkdirAll`. Test an upgrade with existing settings.

## Windows

The default [Win32 backend](win32.md) uses software rendering and sets the window's AppUserModelID from `Options.AppID`.

In PowerShell, build a 64-bit GUI executable. `-H=windowsgui` prevents a console window from appearing when the user double-clicks the app. Omit it while debugging if you want console output.

```powershell
$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = "amd64"
New-Item -ItemType Directory -Force dist/Notes-windows-amd64 | Out-Null
go build -trimpath -ldflags="-H=windowsgui" -o dist/Notes-windows-amd64/Notes.exe .
```

The default Goi backend needs no SDL DLL. If you built with `-tags sdl3`, put the matching 64-bit `SDL3.dll` beside `Notes.exe` before archiving. For an Explorer icon, compile an `.ico` into a Windows resource (`.syso`) in your main package **before** building. If you sign releases, sign the finished executable with your publisher certificate using [SignTool](https://learn.microsoft.com/en-us/windows/win32/seccrypto/signtool) before creating the ZIP.

```powershell
Compress-Archive -Path dist/Notes-windows-amd64 -DestinationPath dist/Notes-1.2.0-windows-amd64.zip
```

Send the ZIP. Users extract the entire folder and open `Notes.exe`. If you need Start menu shortcuts or an uninstall entry, use the same staged folder as the input to your Windows installer.

## Linux

This example stages a per-user installation. Supply a square 256 × 256 PNG at `assets/icon.png`. The launcher uses the executable name, so `~/.local/bin` must be on the graphical session's `PATH`.

```sh
stage=dist/Notes-linux-amd64
mkdir -p "$stage/bin" "$stage/share/applications" "$stage/share/icons/hicolor/256x256/apps"
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$stage/bin/notes" .
cp assets/icon.png "$stage/share/icons/hicolor/256x256/apps/io.example.Notes.png"
cat > "$stage/share/applications/io.example.Notes.desktop" <<'EOF'
[Desktop Entry]
Type=Application
Name=Notes
Exec=notes
Icon=io.example.Notes
Terminal=false
Categories=Office;
EOF
tar -czf dist/Notes-1.2.0-linux-amd64.tar.gz -C "$stage" bin share
```

Send the `.tar.gz` with these installation instructions. Extracting under `~/.local` preserves the executable bit and places the launcher and icon in the standard per-user directories.

```sh
mkdir -p "$HOME/.local"
tar -xzf Notes-1.2.0-linux-amd64.tar.gz -C "$HOME/.local"
"$HOME/.local/bin/notes"
```

Check that **Notes** also launches from the desktop menu. If the desktop cannot find `notes`, set `Exec=` to the absolute installed path on that machine. Desktop entries don't expand `$HOME` or `~`.

The default backend supports X11 and Wayland. The Wayland client requires a Wayland compositor and `libxkbcommon.so.0`; its `AppID` should match the `.desktop` filename without the suffix. Document any additional [desktop services](desktop.md) or [sound server](sound.md) your app uses. For a distro package, stage the same `bin` and `share` trees under `/usr` and declare runtime dependencies in the package metadata.

## macOS

Use the [macOS packaging walkthrough](macos-packaging.md) on a Mac. Goi's `goi-bundle` tool builds the **`goicocoa` backend**, creates the bundle metadata and icon, and signs the result. Test your application with that backend before release.

Install the tool from a Goi checkout with `go install ./cmd/goi-bundle`. Then, from your application module:

```sh
goi-bundle -name Notes -id io.example.Notes -version 1.2.0 -build 7 \
  -arch universal -icon assets/icon.png -out dist/7 .
open dist/7/Notes.app
```

`universal` includes both Apple silicon and Intel. The default ad hoc signature is for local testing. For direct distribution to clients, rebuild with a Developer ID Application identity, submit the signed app for notarization, staple the accepted ticket, then archive the complete `.app` with `ditto`. Follow the [distribution commands](macos-packaging.md#4-optional-distribute-outside-the-app-store) in order. Send the final ZIP, not the submission archive or the executable inside the bundle.

## Smoke-test the starters on Linux

From the Goi checkout root, run either command:

```sh
sh scripts/check-packaging.sh                       # no display needed
GOI_PACKAGING_LIVE=1 sh scripts/check-packaging.sh  # also open both unpacked apps
```

The script needs Go, a POSIX shell, `mktemp`, `tar` with gzip support and `cmp`. The live check also needs `timeout` and a working X11 or Wayland session. It gives each app 30 seconds to open and close from its first frame. Use `TMPDIR` to choose an executable temporary filesystem.

Each starter gets a fresh module with `GOWORK=off`, a local replacement pointing to this checkout and its own dependency resolution via `go mod tidy`. The script reuses your Go caches and may download dependencies. It runs `go test` and builds with cgo disabled and the default backends. On Linux it uses the host architecture, archives the executable and a minimal `.desktop` file, extracts both and compares them to the originals. It checks launcher syntax if `desktop-file-validate` is installed. It also builds a Windows amd64 GUI executable and a macOS arm64 executable. Temporary files are removed on exit.

This checks a fresh consumer module against local source. It doesn't test a published module, a clean OS install, desktop menu integration, icons, signing, or execution on Windows or macOS. Run the target-specific release checks below with your actual packages.

## Cross-compiling and release checks

Goi supports `CGO_ENABLED=0`. If your other dependencies do too, you can build executables for different targets from a single machine. For example, from a POSIX shell:

```sh
mkdir -p dist
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-H=windowsgui" -o dist/Notes.exe .
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o dist/notes .
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -o dist/notes-mac .
```

Use `amd64` for 64-bit Intel/AMD and `arm64` for 64-bit ARM where supported by your backend and dependencies. These commands produce executables only. Package and sign them using the target instructions above.

Before sharing, unpack the actual download on a clean target machine without your source tree. Launch from the desktop, check the icon and embedded assets, save and reopen a document, and exercise any tray, notification or audio features you use. A successful cross-build verifies compilation, not the target's graphics drivers or desktop services.
