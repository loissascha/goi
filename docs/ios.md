# iOS development

For distribution archives, privacy manifests, entitlements and IPA export, see [Apple packaging](cli.md#apple). The development and simulator commands below still produce `.app` bundles.

[v1.11.0 release notes](releases/v1.11.0.md) · [iOS introduction in v1.10.0](releases/v1.10.0.md) · [Coverage, missing features and next checks](ios-todos.md)

`goi-ios` requires an Apple silicon Mac and full Xcode. It targets the iOS 15+ simulator by default. Use `-device` for a physical device build. It builds one Go `main` package as a C archive and links a UIKit host. A temporary Go overlay calls the existing `main()` without changing the app's sources. The backend reports `goiios`.

**2026-12-22:** Xcode 27.3 (27C47), iPhone 18 Pro simulator, iOS 27.3 (24C64). User confirmed checklist taps, reset, basic typing and double-click selection. A synthetic drag test exercised both [selection handles](editor-followups.md#ios-prototype).

On a physical iPhone 12 Pro Max running iOS 26.3, the user opened the Personal Team build of Checklist and checked boxes. `devicectl` also launched the app after developer trust was granted. [All nine Goi Hardware checks passed](ios-todos.md#physical-iphone-results), including live camera preview, responsive shutdown, microphone input and audible playback.

## Physical iPhone or iPad

For one installation covering camera, microphone, playback, input, storage, networking and accessibility, use [Goi Hardware](../examples/hardware/README.md).

1. Sign in under **Xcode → Settings → Apple Accounts**. A free Personal Team works for local testing, with limits on app IDs, installed apps and profile lifetime. Reuse a unique bundle ID for updates to the same test app.
2. Connect by USB, unlock the device, approve pairing and trust the Mac. Open Xcode's device manager and let preparation finish. On iOS 16 or later enable **Settings → Privacy & Security → Developer Mode** after pairing, restart and confirm.
3. Use the physical UDID from **Devices** in `xcrun xctrace list devices` and the ten-character development team ID. If needed, select the team under Signing & Capabilities in an Xcode app project and check its Development Team build setting. Keep credentials in Xcode.

```sh
export DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer
xcrun xctrace list devices
# Set UDID and TEAM_ID first and replace the example bundle ID.
go run ./cmd/goi-ios -device "$UDID" -team "$TEAM_ID" -run \
  -id org.example.myuniquechecklist -name Checklist ./examples/starterchecklist
```

Goi generates a temporary Xcode project. Signed builds allow Xcode to manage development certificates, app IDs and profiles and to register the selected device with the specified team. `-run` installs and launches through `devicectl`; use a recent Xcode and a device supported by that tool. Keep the phone unlocked and approve signing or developer trust prompts if shown. Without `-run`, use `-o Checklist.app` to keep the bundle. This is a development build, with no App Store or TestFlight export.

If installation succeeds but iOS denies launch, check **Settings → General → VPN & Device Management** on the phone. Under **Developer App**, select your own Apple Account and follow the trust prompt. Keep the device online for verification and restart if requested. Developer Mode and trusting the developer are separate steps. Open the installed app from the Home Screen. If it still fails, check the signature, entitlements and profile expiration. The Personal Team profile in the first test lasted seven days; rebuild with the same ID to renew it.

To check compilation without a device or account, run `go run ./cmd/goi-ios -device generic -unsigned -o Phone.app ./examples/starterchecklist`. Unsigned builds cannot be installed. Existing simulator commands remain unchanged.

## First simulator check

Install Xcode, open it to finish setup and install an iOS runtime in Settings → Components. If the command-line tools are selected, set `DEVELOPER_DIR` for this shell. In Xcode 27, open DeviceHub and select one iPhone. Earlier releases use Simulator.app.

```sh
export DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer
xcrun --sdk iphonesimulator --show-sdk-path
open "$DEVELOPER_DIR/../Applications/DeviceHub.app"
xcrun simctl bootstatus "iPhone 18 Pro" -b
xcrun simctl list devices booted
```

From your own Go module with Goi v1.10.0 or newer, run the matching builder against your `main` package:

```sh
go run github.com/loissascha/goi/cmd/goi-ios -run -id io.example.notes -name Notes .
```

From the Goi repository root:

```sh
go run ./cmd/goi-ios -run -id io.goi.checklist -name Checklist ./examples/starterchecklist
go run ./cmd/goi-ios -run -id io.goi.counter -name 'Text Counter' ./examples/startertext
go run ./cmd/goi-ios -run -id io.goi.tasks -name Tasks ./examples/todo
go run ./cmd/goi-ios -run -id io.goi.showcase -name Showcase ./examples/showcase
```

1. In Checklist, tap two rows. Check the count and progress bar, rotate, return from Home and tap **Start over**. Check that the safe area stays clear and taps still line up.
2. In the counter, tap the draft. Disconnect Simulator's hardware keyboard if needed. Type `one été three`, double-click or hold `été`, then drag the upper and lower blue handles to select the entire line. Delete it, add two lines, then hide the keyboard. Check the counter and available height as the keyboard moves.

`-run` installs a temporary ad hoc signed simulator bundle and launches it. Use a distinct `-id` per app; reinstalling the same identifier replaces that simulator app. `-name` sets the Home Screen label (default `Goi`). To keep the bundle, specify a new path with `-o Checklist.app`. Without `-run` the default output is `Goi.app`.

## Navigation and deep links

Attach a [router](routing.md) to enable controller Back and a left-edge swipe when a previous visit is available. To open a route from another app, set `nav.LinkOrigin = "goiroutes://app"` and pass `-scheme goiroutes` to `goi-ios`. For example, with a simulator booted:

```sh
go run ./cmd/goi-ios -run -scheme goiroutes -id io.goi.routes -name Routes ./examples/router
xcrun simctl openurl booted 'goiroutes://app/movies/42?tab=cast'
```

Use your own lowercase scheme for your app. Treat incoming URLs as untrusted. See [native input and links](routing.md#native-input-and-links) for origin matching and the limits of custom schemes.

## Rendering and scrolling

Set `goi.Options{Renderer: "auto"}` to try Metal and fall back to software if initialization or frame submission fails. `"metal"` requires Metal and returns errors to the app. An empty renderer or `"software"` keeps the bitmap path. Rebuild with the matching `goi-ios` builder.

Metal presents directly to a `CAMetalLayer` under the selection handles. It shares the macOS shaders for clipped geometry, text, filtered images and transparent video regions. Unchanged frames skip drawable acquisition.

Both renderers use UIKit pan velocity and the normal `UIScrollView` deceleration rate. Touch again to stop a fling. Reduce Motion disables momentum.

Set `PinchZoom: true` in `goi.Options` to enable app-wide pinch zoom. It defaults to off. Dynamic Type and pinch gestures on canvases with `CaptureWheel: true` work independently of this option.

```sh
go run ./cmd/goi-ios -run -id io.goi.metalprobe -name MetalProbe ./cmd/goi-ios/testdata/scroll
SIMCTL_CHILD_GOI_RENDERER=software xcrun simctl launch --terminate-running-process --console booted io.goi.metalprobe
```

The probe defaults to `auto` and prints the active renderer, offset and tap count. Check that the four colors blend, then swipe the same distance slowly and quickly. The quick swipe should travel farther. Tap during motion to stop without activating a row, tap again to increment the count, then rotate and return from Home.

## Launcher icon

```sh
go run ./cmd/goi-ios -run -id io.example.notes -name Notes -icon ./icon.png ./examples/startertext
```

Use the [same square PNG as Android](android.md#launcher-icon). Xcode compiles the artwork into an iPhone and iPad asset catalog before signing. Transparent pixels are composited over dark gray. Let iOS round the corners. The default is a mint G. Rebuild and reinstall older apps to replace their placeholders.

## Editing and clipboard

Double-tap a word or hold in a field to request the system edit menu. Drag either blue handle to change the selection. Cut and Copy require a selection outside a password field. Read-only fields disallow Cut and Paste. Hold in an empty editable field to paste text. The menu checks for a string without reading its contents.

`desktop.ReadText` and `desktop.WriteText` use the general iOS pasteboard. Use a worker with a context deadline for explicit clipboard operations. Read only on a user request: iOS may ask permission to paste from another app. Image and file clipboard formats are unsupported.

To check interoperability, copy `one été three` from Text Counter into another app, edit it there and paste back. Also try denying paste permission and confirm the draft stays intact. The [automated checks](editor-followups.md#ios-prototype) use an isolated pasteboard.

## Rotation, Home and restart

On iOS 27.3, a temporary XCUITest run on the iPhone 18 Pro simulator checked these flows:

1. In Text Counter, enter several lines, rotate to landscape and keep typing. Press Home and reopen the app. Once the editor is visible, type again without tapping it, then repeat in portrait. The same draft and insertion point should remain active. The automation used simulated typing; repeat with the software keyboard visible.
2. In Tasks, submit a task with Return, wait for **Tasks saved**, and type a second task without submitting it. After Home and return both should be visible. Terminate and relaunch the app: only the submitted task should persist. This example uses [persistent and session storage](storage.md) separately.

## Files, network and media

```sh
go run ./cmd/goi-ios -run -id io.goi.documents -name Documents ./examples/documents
go run ./cmd/goi-ios -run -id io.goi.net -name Network ./cmd/goi-android/testdata/netcheck
go run ./cmd/goi-ios -run -id io.goi.video -name Video -background-playback ./examples/video
go run ./cmd/goi-ios -run -id io.goi.meter -name Meter -microphone 'Display live input levels.' ./examples/microphone
go run ./cmd/goi-ios -run -id io.goi.webcam -name Webcam -camera 'Preview camera frames without recording.' ./examples/webcam
```

Use `desktop.OpenDocuments`, `SaveDocument` and `ShareDocument` on a worker. Open imports temporary local copies through Files. Read them promptly with a size limit and store any data you need to keep. Save exports a copy. Share waits for the activity to finish. Dismissal returns `desktop.ErrCanceled`; canceling the context also dismisses the sheet. Use one sheet at a time. Folder picks and persistent provider access are unavailable.

The network check makes a user-initiated HTTPS request and verifies the TLS chain. No Internet flag is required on iOS.

Prefer HTTPS for video. For a development server, `-http-host media.example.org` adds an App Transport Security exception for that single domain. Specify the port in the URL. Prefer a hostname for compatibility with iOS versions before 17. For LAN apps, include `-local-network 'Play videos from your home server.'` to explain access in the privacy prompt. The ATS exception applies to Apple networking APIs and does not restrict Go's own HTTP client.

An attached controller can navigate with the D-pad, hold to repeat, use A to activate or enter a field, and B to leave the editor or dismiss a layer. On a micro gamepad use X for Back. Try `./cmd/goi-android/testdata/remotecheck` with `goi-ios`.

`goi/sound` uses Audio Queue Services for PCM output and system-default microphone input. `goi/camera` uses AVFoundation. Supply app-specific usage descriptions to enable capture. Permission requests occur on opening a stream. Handle asynchronous errors from `Read` and always `Close` the stream. The iPhone simulator used here has no camera.

`goi/video` presents a single AVPlayer layer under Goi controls. Try the embedded clip, seek, cycle audio and captions, then expand the player. For background audio, build with `-background-playback` and opt in with `SetBackgroundPlayback(true)` or `sound.NewBackgroundStream`. For Video, select **Continue audio in background** before playback. The host detaches the video layer when inactive and restores it on return. Microphone capture and background playback require different audio sessions; close one before starting the other.

## Scope and validation

With one booted simulator, `sh scripts/check-ios-playback.sh` builds an isolated, muted Audio Queue probe. It checks concurrent foreground playback, audio category restoration, pause, resume, stop, stale commands and a simulated interruption, then removes the test app. Control Center and physical audio routes require separate checks.

UIKit owns the main thread, one scene, the display link and the Metal layer or retained RGBA bitmap. The shared mobile loop runs layout and input on the goroutine that called `goi.Run`. UIKit supplies touches in points and the display scale separately. `UITextInput` handles composition, committed text, Return and Backspace. UIKit can query and replace text in writable, non-password fields and text areas up to 16 KiB. Larger values and passwords support direct input without mirroring the document. The view draws draggable range handles using Goi's editor geometry. Native range geometry is limited to the caret. Core Text supplies missing CJK and emoji glyphs one Unicode scalar at a time; joined emoji can draw separately. See [VoiceOver and Dynamic Type](accessibility.md#ios-voiceover) for accessibility settings.

On Apple silicon with the command-line tools, the following check uses `GOOS=ios` with **macOS C objects** and a C test driver. It exercises startup, a retained frame, taps, progress and counter changes, Unicode deletion and resizing. The linker may warn that it assumes macOS for `go.o`. This test never loads UIKit.

```sh
GOI_TEST_IOS_BRIDGE=1 go test -count=1 -run TestBridge ./internal/ioscli
sh scripts/check-backends.sh
```
