# iOS Simulator prototype

[Coverage, missing features and next checks](ios-todos.md)

`goi-ios` targets an Apple silicon Mac, full Xcode and an iOS 15+ Simulator runtime. It builds one Go `main` package as a C archive and links a UIKit host. A temporary Go overlay calls the existing `main()` without changing the app's sources. The backend reports `goiios` and accepts the default renderer or `software`.

**2026-12-22:** Xcode 27.3 (27C47), iPhone 18 Pro simulator, iOS 27.3 (24C64). User confirmed checklist taps, reset, basic typing and double-click selection. A synthetic drag test exercised both [selection handles](editor-followups.md#ios-prototype). There is no physical-device signing or App Store build yet.

## First simulator check

Install Xcode, open it to finish setup and install an iOS runtime in Settings → Components. If the command-line tools are selected, set `DEVELOPER_DIR` for this shell. In Xcode 27, open DeviceHub and select one iPhone. Earlier releases use Simulator.app.

```sh
export DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer
xcrun --sdk iphonesimulator --show-sdk-path
open "$DEVELOPER_DIR/../Applications/DeviceHub.app"
xcrun simctl bootstatus "iPhone 18 Pro" -b
xcrun simctl list devices booted
```

From the repository root:

```sh
go run ./cmd/goi-ios -run -id io.goi.checklist ./examples/starterchecklist
go run ./cmd/goi-ios -run -id io.goi.counter ./examples/startertext
```

1. In Checklist, tap two rows. Check the count and progress bar, rotate, return from Home and tap **Start over**. Check that the safe area stays clear and taps still line up.
2. In the counter, tap the draft. Disconnect Simulator's hardware keyboard if needed. Type `one été three`, double-click or hold `été`, then drag the upper and lower blue handles to select the entire line. Delete it, add two lines, then hide the keyboard. Check the counter and available height as the keyboard moves.

`-run` installs a temporary ad hoc signed simulator bundle and launches it. Use a distinct `-id` per app; reinstalling the same identifier replaces that simulator app. To keep the bundle, specify a new path with `-o Checklist.app`. Without `-run` the default output is `Goi.app`.

## Scope and validation

UIKit owns the main thread, one scene, the display link and a retained RGBA bitmap. The shared mobile loop runs layout and input on the goroutine that called `goi.Run`. UIKit supplies touches in points and the display scale separately. `UIKeyInput` handles committed text, Return and Backspace. The view draws draggable range handles using Goi's editor geometry. Marked text, the edit menu, clipboard integration, VoiceOver, native media, document services and GPU acceleration remain open.

On Apple silicon with the command-line tools, the following check uses `GOOS=ios` with **macOS C objects** and a C test driver. It exercises startup, a retained frame, taps, progress and counter changes, Unicode deletion and resizing. The linker may warn that it assumes macOS for `go.o`. This test never loads UIKit.

```sh
GOI_TEST_IOS_BRIDGE=1 go test -count=1 -run TestBridge ./cmd/goi-ios
sh scripts/check-backends.sh
```
