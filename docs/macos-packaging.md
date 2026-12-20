# Package a Goi app for macOS

This walkthrough builds a double-clickable `.app` with a stable Finder name, bundle identifier, optional icon and code signature. Start on macOS with Go and the Apple Command Line Tools (`xcode-select --install` if missing). The app uses `goicocoa` with `CGO_ENABLED=0`; it needs neither an SDL installation nor a Go toolchain on the destination Mac.

## 1. Build and launch the showcase

From the Goi repository root:

```sh
go run ./cmd/goi-bundle \
  -name "Goi Showcase" \
  -id io.github.loissascha.GoiShowcase \
  ./examples/showcase
open "dist/Goi Showcase.app"
```

The command prints the absolute path after signing and verifying the bundle. You can also double-click it in Finder or copy the whole `.app` to Applications. The default signature is ad hoc, for local testing.

Quit with **Command-Q** before trying other launch arguments. To test Metal and menu-bar-only startup:

```sh
open "dist/Goi Showcase.app" --args -renderer metal -tray-only
```

Choose **Open** from the status item. The Dock icon appears while the window exists. Close the window: the menu-bar item stays, the Dock icon disappears. Choose **Quit** from the status item when finished. These arguments belong to the showcase. For your own double-click defaults, set `Options.Renderer` and the initial window or tray behavior in Go.

The tool refuses to overwrite an existing app. For a second build use a new directory, for example `-out dist/build-2`, or move the old bundle aside first.

For [webcam capture](camera.md), pass `-camera "Show a live preview."` before the package path. For [microphone capture](sound.md#microphone-input), use `-microphone "Display the input level."` Replace the examples with the reason your app needs each device. The bundler includes the corresponding usage descriptions and signing entitlements only for the options supplied.

## 2. Package your own project

Install the tool from this checkout:

```sh
go install ./cmd/goi-bundle
```

Put `$(go env GOPATH)/bin` on your `PATH` unless you configured `GOBIN`. In your **application module**, use a Goi version with the Cocoa backend. Set `AppOptions.ID` (or `Options.AppID` for a standalone window) to the same reverse-DNS identifier as `-id`. macOS reads the installed identity from `Info.plist`; a Go option alone cannot set it.

For a main package in the current directory and your own square PNG:

```sh
goi-bundle -name "My Tasks" -id com.example.MyTasks \
  -version 1.2.0 -build 7 -icon ./assets/icon.png \
  -arch universal -out dist/7 .
open "dist/7/My Tasks.app"
```

Replace `.` with `./cmd/myapp` if your main package lives there. All flags precede the package. Run `goi-bundle -h` for the full list.

| Option | What to choose |
|---|---|
| `-name`, `-id` | Required. Keep the ID stable across updates. Spaces in the name are fine. |
| `-version`, `-build` | Three-part release version and positive integer build number. Defaults: `1.0.0` and `1`. |
| `-icon` | Optional. A square PNG (ideally 1024×1024) is resized for standard and Retina displays and converted with `iconutil`. An existing `.icns` also works. |
| `-arch` | Defaults to the tool's architecture. `arm64` targets Apple silicon, `amd64` targets Intel, `universal` builds both and combines them with `lipo`. |
| `-out` | Parent directory, default `dist`. The tool creates `Name.app` inside it. |
| `-sign` | Defaults to `-` for local use. A Developer ID Application identity enables hardened runtime and a secure timestamp. |

`-icon` is the installed Finder icon. A runtime `Options.Icon` or `AppOptions.Icon` can override the Dock image while a window is open. The status-item image is configured separately. Embed application assets with Go's `//go:embed`; Finder does not guarantee that the working directory is your project folder. The tool packages the executable, plist and optional icon, not arbitrary working-directory files.

## 3. Check identity, architecture and notifications

```sh
app="dist/7/My Tasks.app"
plutil -p "$app/Contents/Info.plist"
lipo -archs "$app/Contents/MacOS/My Tasks"
codesign --verify --strict --all-architectures --verbose "$app"
```

Expect `CFBundleIdentifier` to match your ID and `x86_64` and `arm64` for a universal build. To see logs when troubleshooting, run `"$app/Contents/MacOS/My Tasks"` in Terminal. Changing a resource after signing invalidates the signature; rebuild instead.

To check notifications, open the bundled showcase, choose **Desktop** and request a notification. Allow notifications when prompted, then check **System Settings → Notifications** and Notification Center. Focus settings or foreground presentation can suppress a banner. `go run` uses a different fallback sender, so it cannot verify your installed identity or permission.

## 4. Optional: distribute outside the App Store

For downloads on other Macs, use your Apple Developer ID Application certificate. List installed identities with `security find-identity -v -p codesigning`. With Apple's notarization tools available, configure a Keychain profile once using `xcrun notarytool store-credentials GoiNotary`, then substitute your actual identity below:

```sh
goi-bundle -name "My Tasks" -id com.example.MyTasks \
  -version 1.2.0 -build 7 -arch universal -icon ./assets/icon.png \
  -sign "Developer ID Application: Example Company (TEAMID)" -out release .
ditto -c -k --keepParent "release/My Tasks.app" release/submission.zip
xcrun notarytool submit release/submission.zip --keychain-profile GoiNotary --wait
```

After Apple reports **Accepted**, staple the ticket and create the archive to share:

```sh
xcrun stapler staple "release/My Tasks.app"
xcrun stapler validate "release/My Tasks.app"
spctl --assess --type execute --verbose "release/My Tasks.app"
ditto -c -k --keepParent "release/My Tasks.app" release/MyTasks-1.2.0.zip
```

Signing runs in `goi-bundle`; submission and stapling are separate steps. See [Apple's notarization guide](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution) for credentials and rejected submissions.
