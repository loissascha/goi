# Android development

[Application guide](guide.md) · [Your own module](#your-own-go-module) · [Internet access](#internet-access) · [USB phone](#usb-phone) · [Emulator](#emulator) · [Release checklist](android-release.md) · [Android TODOs](android-todos.md)

[Goi v1.8.0](releases/v1.8.0.md) introduces `goiandroid`, an experimental native backend. It runs one `goi.Run` window. A Java Activity forwards input and displays the rendered bitmap. The builder uses a temporary Go overlay to add the JNI entry point. You can keep your existing Go `main` and frame callback.

The default is a signed debug APK. For direct distribution or Google Play, see [release APKs and Android App Bundles](android-release.md). If you already have `tasks.apk`, skip the build and use [ADB](#usb-phone) or [install directly](#install-without-adb).

[Goi v1.10.0](releases/v1.10.0.md) adds `-icon` and a [configurable minimum SDK](#minimum-android-version). For one APK covering camera, microphone, playback, input, storage and networking, use [Goi Hardware](../examples/hardware/README.md).

## Rendering

Set `goi.Options{Renderer: "auto"}` to try OpenGL ES 3 with the usual `goi-android` build command. If EGL or GLES initialization fails, Goi starts in software. If rendering or readback fails later, Goi releases the device and requests a fresh software frame. Use `"gles"` to surface these errors during testing. The empty string and `"software"` select CPU rendering.

GLES draws into an offscreen EGL surface and reads changed pixels into the Activity's bitmap. A new bitmap gets the entire frame. This preserves native video underlays and input handling. Readback cost varies by device; compare both modes on target hardware. `Renderer.Name()` inside a canvas reports the active renderer.

## Touch scrolling

Pinching leaves the app scale unchanged by default on Android and iOS. Set `PinchZoom: true` in `goi.Options` to enable app-wide zoom. Canvases with `CaptureWheel: true` still receive pinch gestures as wheel deltas either way. Web apps keep app-wide pinch zoom enabled.

Dragging follows the finger. On release, Android's `VelocityTracker` measures the swipe speed and `OverScroller` supplies the remaining movement using the device's fling settings. A new touch stops the motion. To pick up this behavior, rebuild the APK with the `goi-android` command from the same version as the app's Goi dependency.

## Launcher icon

Pass `-icon ./icon.png` before the package name in `goi-android` or `goi-ios`. Use a square PNG up to 4096 pixels per side, preferably 1024×1024, with important details near the center. Without a file, both builders use the Goi development icon. The installed icon comes from the package, independently of `Options.Icon`.

Android includes five legacy densities and an adaptive icon for API 26+. Use full-bleed opaque artwork for consistent results under launcher masks. The TV banner is separate.

## Setup

These commands use a Linux x86_64 host. Install Go 1.27.4 or newer and a full JDK (tested with 21). Use Android Studio's **SDK Manager** to install:

- SDK Platform **Android 16 (API 36)** or newer. The builder prefers API 36 and also accepts newer platforms such as `android-37.0`.
- Android SDK Build-Tools (tested with 36.0.0), Platform-Tools (`adb`) and NDK (Side by side, tested with 30). Select **Show Package Details** to choose versions.
- For virtual devices, Android Emulator and an x86_64 system image. Enable hardware virtualization and check Linux KVM access.

Set these in each development shell, adjusting the SDK path if necessary:

```sh
export ANDROID_HOME="${ANDROID_HOME:-$HOME/Android/Sdk}"
export PATH="$ANDROID_HOME/platform-tools:$ANDROID_HOME/emulator:$PATH"
go version
javac -version
adb version
```

The builder also accepts `ANDROID_SDK_ROOT` if `ANDROID_HOME` is unset. Set `ANDROID_NDK_HOME` to a specific NDK directory to override automatic selection. The builder calls the JDK, Go and SDK tools directly; Gradle and `gomobile` are unnecessary.

On **Apple silicon**, use an ARM64 emulator image (tested with `system-images;android-35;default;arm64-v8a`) and `-abi arm64-v8a` for single-architecture builds. With Homebrew `openjdk@21` and the standard macOS SDK location:

```sh
export ANDROID_HOME="$HOME/Library/Android/sdk"
export JAVA_HOME="$(brew --prefix openjdk@21)/libexec/openjdk.jdk/Contents/Home"
export PATH="$JAVA_HOME/bin:$ANDROID_HOME/platform-tools:$ANDROID_HOME/emulator:$ANDROID_HOME/cmdline-tools/latest/bin:$PATH"
emulator -accel-check
```

## Build a debug APK

From the Goi repository root:

```sh
go run ./cmd/goi-android -id io.goi.tasks -name Tasks \
  -o dist/android/tasks.apk ./examples/todo
```

The first build creates a debug signing key in `goi/android/debug.keystore` under the user cache directory (usually `~/.cache` on Linux). Keep the same key for repeat installs. The `.apk` is sufficient; you can leave any `.idsig` file on the build machine.

| Flag | Default | Use |
|---|---|---|
| `-id` | `io.goi.demo` | Android application ID. Use a distinct ID per app. This controls installation and private data independently of `goi.Options.AppID`. |
| `-name` | `Goi` | Launcher label. Quote names containing spaces. |
| `-icon` | Goi G | [Square PNG launcher artwork](#launcher-icon). |
| `-o` | `dist/android/app.apk` or `dist/android/app.aab` | Output path matching the format. |
| `-release` | off | Disable debugging and sign with `-keystore` and `-key-alias`. See [signing](android-release.md). |
| `-format` | `apk` | Use `aab` with `-release` and a `-bundletool` JAR or `BUNDLETOOL_JAR` for Play. |
| `-version-code`, `-version-name` | `1`, `1.0` | Increasing integer (1–2100000000) and user-visible version. |
| `-min-sdk` | `24` | Minimum Android API level, from 24 through 36. |
| `-abi` | `arm64-v8a,x86_64` | TV releases also include `armeabi-v7a` by default. Override with a comma-separated list. |
| `-internet` | `false` | Enable [Internet access](#internet-access) for the application. |
| `-microphone` | `false` | Allow runtime permission requests for [microphone input](sound.md#microphone-input). |
| `-camera` | `false` | Allow runtime permission requests for [camera capture](camera.md). |
| `-background-playback` | `false` | Package the foreground service for [background audio](sound.md#background-playback) and [video soundtracks](video.md#background-playback). |
| `-http-host` | unset | With `-internet`, opt one development hostname or IPv4 address into Android's cleartext policy for [native video playback](video.md). No scheme, port or wildcard. |
| `-allow-cleartext` | off | With `-internet`, allow HTTP to **all hosts** for apps with user-configured servers. Mutually exclusive with `-http-host`. This applies app-wide, including beyond the LAN. Prefer HTTPS to protect credentials, tokens and media. |
| `-tv` | `false` | Also list the app in the [Android TV launcher](#android-tv-and-remote-navigation). |
| `-scheme` | unset | Register a lowercase custom scheme for [deep links](routing.md#native-input-and-links). For example, pair `-scheme goiroutes` with `nav.LinkOrigin = "goiroutes://app"`. |
| `-tv-banner` | Generated from `-name` | Custom 16:9 PNG launcher banner. Requires `-tv`. |

Put flags before the main package (default `.`). A plain `go build` does not package an Activity, manifest or signed APK.

### Minimum Android version

Goi defaults to Android 7.0 (API 24). Raise the minimum if your app or a dependency requires a newer Android API. For example, to require Android 11:

```sh
go run ./cmd/goi-android -min-sdk 30 -id io.goi.tasks -name Tasks ./examples/todo
```

The builder uses this level for the manifest, NDK compiler and D8. Install an NDK with a matching compiler for each requested ABI. The target stays at API 36. Devices below the minimum cannot install the APK or update to it. This also applies to `-tv`: the tested API 28 Fire TV Stick needs a minimum of 28 or lower and `armeabi-v7a` support.

To check compatibility, boot an Android 7.0 x86_64 emulator (`system-images;android-24;default;x86_64`) and an API 30+ x86_64 emulator. From the repository root run `sh scripts/check-android-sdk.sh emulator-5554` once per emulator, using its serial from `adb devices`. The script launches the default Tasks APK, checks that Android 7 rejects the API 30 update and that newer devices launch it, then removes the test app.

## Your own Go module

Run these commands from your application's module after [setup](#setup). If the module already uses a newer Goi version, skip `go get`. Check for a local `replace` directive or Go workspace override if `go list` shows a different source than expected.

```sh
go get github.com/loissascha/goi@latest
go mod tidy
go list -m github.com/loissascha/goi
go run github.com/loissascha/goi/cmd/goi-android \
  -id com.example.notes.debug -name "Notes Dev" -o dist/android/notes.apk .
adb -d install -r dist/android/notes.apk
adb -d shell am start -W -n com.example.notes.debug/io.goi.GoiActivity
```

Use `./cmd/notes` instead of `.` if that contains `main`. Choose your own `-id` and use it before the slash in the launch command. Keep `io.goi.GoiActivity` after the slash. For an emulator, substitute `-e` for `-d`. The builder runs from the same Goi module version as your app. For development against a checkout, see [local replacements](starters.md#copy-into-your-own-module).

### Porting an existing app

- Start with a single-window app. Choose [a renderer](#rendering) and lay out controls using the available space: rotation and the keyboard can change it.
- Embed bundled resources with `//go:embed`. Use [portable storage](storage.md) for app-private data and save during use: Android may stop the process without calling close handlers. Use [Open, Save as and Share](#open-save-and-share-documents) for user files.
- Check Linux-specific dependencies. Go also selects `_linux.go` files on Android. Use `//go:build linux && !android` for desktop-only code and `_android.go` for the alternative implementation.
- Enable [Internet access](#internet-access) if the app calls a server. See [Android TODOs](android-todos.md) for missing platform services and remaining device checks.
- Add `-camera` for [Camera2 preview](camera.md) or `-microphone` for [audio capture](sound.md#microphone-input). These flags are independent. The Activity requests permission when capture starts and releases devices on pause.
- Add `-background-playback` for [clips and PCM streams](sound.md#background-playback) or [video soundtracks](video.md#background-playback). This declares a private `mediaPlayback` service, `FOREGROUND_SERVICE`, `FOREGROUND_SERVICE_MEDIA_PLAYBACK` and `WAKE_LOCK`. Only an opted-in session starts it.
- [Audio playback](sound.md#android-playback) needs no permission or flag. Handle interrupted playback and offer a restart after returning to the app.

## Open, save and share documents

Use [Goi v1.9.1](releases/v1.9.1.md) or newer and rebuild the APK with the matching `goi-android` builder. From your application module, `go run github.com/loissascha/goi/cmd/goi-android` uses the builder from your selected Goi version. No storage flag, broad filesystem permission or Internet permission is needed for the picker. Android's Storage Access Framework lets the user choose a destination such as Downloads or an installed document provider. Keep automatic recovery copies in [private storage](storage.md).

Try the [draft example](../examples/documents/main.go) from this repository:

```sh
go run ./cmd/goi-android -id io.goi.documents -name Documents \
  -o dist/android/documents.apk ./examples/documents
adb -d install -r dist/android/documents.apk
adb -d shell am start -n io.goi.documents/io.goi.GoiActivity
```

Tap **Save as**, choose Downloads, then find the file in Files. Edit the draft and tap **Open** to reload it. **Share** offers a snapshot of the current draft even if it has never been saved.

For an image editor, run each action on a worker and send its result back to the UI with a channel and `u.Waker()`. Import `github.com/loissascha/goi/desktop`. For example:

```go
func openImage(ctx context.Context) ([]byte, error) {
    docs, err := desktop.OpenDocuments(ctx, desktop.FileDialog{
        Filters: []desktop.FileFilter{{Name: "Images", Extensions: []string{"png", "jpg", "jpeg"}}},
    })
    if err != nil {
        return nil, err
    }
    return docs[0].ReadAll(ctx, 32<<20) // example encoded-file limit: 32 MiB
}

func exportPNG(ctx context.Context, data []byte, share bool) error {
    if share {
        return desktop.ShareDocument(ctx, "drawing.png", data)
    }
    return desktop.SaveDocument(ctx, desktop.FileDialog{}, "drawing.png", data)
}
```

- **Open** uses `ACTION_OPEN_DOCUMENT`. Set `Multiple: true` for several files. Android returns `content://` references, so use `Document.Stat` and `ReadAll` instead of `os.Open`, `desktop.OpenFiles` or reconstructing a path. Metadata is a snapshot; size may be `-1`. Treat names and data as untrusted. Check image dimensions before decoding. Extension filters are MIME hints; unknown custom extensions leave all files selectable.
- **Save as** uses `ACTION_CREATE_DOCUMENT`. The provider controls naming and may add a suffix for duplicates. Keep the data unchanged until the call returns. A failed transfer can leave a partial file. This API does not remember a writable URI for later overwrites or retain access across restarts.
- **Share** uses `ACTION_SEND` with a read-only URI grant for a copy in the app cache. The receiving app can keep its own copy. Success means the Sharesheet opened. Android can evict cached copies; Goi cleans up copies older than a day on the next share. [iOS sharing](ios.md#files-network-and-media) waits for activity completion.
- Start one picker at a time from a foreground app. Back returns `desktop.ErrCanceled`; canceling the context dismisses a pending picker. A provider query or open already in progress may take time to finish. Folder selection returns `desktop.ErrUnsupported`; Android controls the picker title and starting location.

## Internet access

Starting with [v1.9.0](releases/v1.9.0.md), pass `-internet` before the package path to add `android.permission.INTERNET`. Android grants this normal permission at installation without a runtime prompt. It applies to the whole app, including dependencies. Omit the flag for offline apps.

From your application module, build and reinstall. Use the same ID and signing key to update an existing app.

```sh
go run github.com/loissascha/goi/cmd/goi-android -internet -id com.example.notes.debug -name "Notes Dev" \
  -o dist/android/notes.apk .
adb -d install -r dist/android/notes.apk
adb -d shell am start -W -n com.example.notes.debug/io.goi.GoiActivity
```

Use Go's `net/http` as usual. Prefer HTTPS, keep certificate verification enabled and set a timeout. Run requests outside the frame callback, publish results over a channel and wake on-demand windows with `ui.Waker()`. The flag leaves Android's cleartext policy unchanged. For a server running on the development machine, the Android emulator uses `10.0.2.2` to reach host loopback. `localhost` inside the app refers to the Android device.

### Test a connection

From the Goi checkout, build the [network check](../cmd/goi-android/testdata/netcheck/main.go). It contacts `https://example.com/` only when you tap the button.

```sh
go run ./cmd/goi-android -internet -id io.goi.netcheck -name "Network check" \
  -o dist/android/netcheck.apk ./cmd/goi-android/testdata/netcheck
adb -d install -r dist/android/netcheck.apk
adb -d shell am start -W -n io.goi.netcheck/io.goi.GoiActivity
```

Expect `HTTPS: 200 OK` on a working connection. If you see `no such host`, check connectivity and run `adb -d shell dumpsys package io.goi.netcheck | grep INTERNET` to verify `granted=true`. If the builder rejects the flag, check the module version. Apps pinned to v1.8.0 can build the newer tool from a Goi checkout with `go build -o dist/android/goi-android ./cmd/goi-android` and run that executable from the application module for Internet access.

## USB phone

1. Enable [Developer options and USB debugging](https://developer.android.com/studio/debug/dev-options) on the phone.
2. Connect a data-capable USB cable, unlock the phone and authorize the computer after checking the fingerprint.
3. Run these commands from the same directory as the build:

```sh
adb devices -l
adb -d shell getprop ro.product.cpu.abi
adb -d install -r dist/android/tasks.apk
adb -d shell am start -W -n io.goi.tasks/io.goi.GoiActivity
```

`-d` selects the single USB device even if an emulator is running. With multiple phones use `adb -s SERIAL` instead, taking the serial from `adb devices -l`. For each code change, rebuild, reinstall with `-r` and relaunch. With the same application ID and signing key, `-r` preserves app data.

### Install without ADB

Copy the APK to the phone, open it in Files and allow installation from that source if prompted. Open the app from the launcher. Revoke the source's installation permission afterwards. Only install builds you trust.

## Emulator

Create a virtual device in Android Studio's **Device Manager** with an x86_64 image at API 24 or above. Start it there or run:

```sh
emulator -accel-check
emulator -list-avds
emulator -avd Pixel_9_Pro
```

Replace `Pixel_9_Pro` with a listed name. After Android boots, open another terminal with the [same environment](#setup). Use the two-architecture APK above:

```sh
adb devices -l
adb -e install -r dist/android/tasks.apk
adb -e shell am start -W -n io.goi.tasks/io.goi.GoiActivity
```

Use `-s emulator-5554` with the actual serial if more than one emulator or TCP device is connected. To stop the selected emulator, run `adb -e emu kill`. If the keyboard stays hidden, enable the virtual keyboard while a physical keyboard is connected in Android's keyboard settings.

## Android TV and remote navigation

The experimental `-tv` option keeps the phone launcher entry and adds `LEANBACK_LAUNCHER`. Leanback and touchscreen hardware are both optional. Apps must provide a complete remote-only workflow themselves. See [TV readiness](device-roadmap.md#android-tv-readiness).

Use `-tv -tv-banner ./assets/banner.png` before the package name to supply your own artwork. Include the app name in the image because TV launchers can display the banner alone. The builder scales a 16:9 PNG (up to 4096×2304) to 320×180 without adding text. Omit `-tv-banner` to generate a debug banner from `-name`.

Some Android TV and Fire OS devices support only 32-bit apps even on a 64-bit CPU. Check `adb shell getprop ro.product.cpu.abilist` for supported app architectures and `adb shell getprop ro.build.version.sdk` for the API level ([default minimum 24](#minimum-android-version)). For a single APK covering both ARM variants and x86_64, add `-abi armeabi-v7a,arm64-v8a,x86_64` before the package path. A Fire TV Stick (AFTSSS, API 28) selected `armeabi-v7a` from this APK and passed the physical remote checklist.

On Apple silicon, install an Android TV ARM64 image and create a 1080p virtual device. For Intel/AMD hosts use an available x86_64 image instead.

```sh
sdkmanager 'system-images;android-36;android-tv;arm64-v8a'
avdmanager create avd -n Goi_TV_36 -d tv_1080p -k 'system-images;android-36;android-tv;arm64-v8a'
emulator @Goi_TV_36
```

In another terminal with the [same environment](#setup), install the checklist. Use `adb -s SERIAL` instead of `adb -e` if multiple emulators are running.

```sh
go run ./cmd/goi-android -tv -id io.goi.tvcheck -name "TV Checklist" \
  -o dist/android/tvcheck.apk ./examples/starterchecklist
adb -e install -r dist/android/tvcheck.apk
```

From the TV home screen open **Apps → TV Checklist**. Expect a focus outline on **Start over**. Press Down and Select four times to complete all four items. Back returns to the launcher. To send a pair of keys from the host:

```sh
adb -e shell input dpad keyevent DPAD_DOWN DPAD_CENTER
```

- On TV, use `ui.Focus` for a specific initial control or let Goi select the first enabled tab stop. On phones, the first D-pad direction establishes focus if none exists.
- Directions move spatially, skip disabled controls and reveal scrolled targets. Popups handle their own arrow keys. Holding Select does not repeat activation.
- You can navigate past a [slider](widgets/slider.md) in any direction. Press Select to adjust it, then use Left/Right for a horizontal slider or Up/Down for a vertical one. Select again keeps the value. Back restores the starting value. Both leave focus on the slider for further navigation.
- In `Tabs` and `TabItems`, Left/Right move the outline between enabled tabs. The underline stays on the active page until you press Select. At either end, another press moves to a neighboring control if available. Up/Down leave the strip without activating a tab. Mouse clicks and keyboard arrows still activate immediately.
- In a [GridView](widgets/collections.md), arrows move the cursor and reveal the tile. Select activates it. At a grid edge, focus can move to a neighboring control.
- In a [HorizontalCollection](widgets/collections.md#horizontal-collections), Left/Right scrolls through one row. Up/Down moves to a neighboring row or control. Each row keeps its own cursor.
- Moving over a text field does not summon the keyboard. Select enters editing. Back dismisses the keyboard or active overlay before stepping through [route history](routing.md#native-input-and-links). At the root, normal fullscreen and close handling resumes. Try `examples/stream`: move down to Frequency, open and dismiss the keyboard, then move down to Gain.
- On TV the keyboard can preview ordinary single-line fields up to 16 KiB of UTF-8. Passwords and multiline text are excluded. [Fire TV keyboard checks](editor-followups.md#android-prototype) cover single delete, clear, submit and Back.

### Remote regression check

Build [Remote Check](../cmd/goi-android/testdata/remotecheck/main.go) for a 32-bit Fire TV Stick with:

```sh
go run ./cmd/goi-android -tv -abi armeabi-v7a -id io.goi.remotecheck \
  -name "Remote Check" -o dist/android/remotecheck.apk ./cmd/goi-android/testdata/remotecheck
```

1. Leave **All rows** selected. Navigate to C01 and hold Down to C40. Check that focus stays visible and stops at the last row. Move Left to B40 and hold Up to return to the filter.
2. Highlight **Odd rows** in the dropdown and press Back. The filter should remain **All rows**. Reopen it and select **Even rows**. Check the label and row numbers.
3. Select B06, move Right to **Confirm** and press Back. Expect focus on B06. Reopen and confirm. Expect **Selected B06** and focus on B06.

For image rendering, try `./examples/images`. Switch between Contain, Cover and Stretch using Left/Right and Select. Toggle the background and check for stale pixels.

## Device checks

- **Tasks:** Add enough rows to scroll. Toggle items, clear completed tasks and rotate. Wait for **Tasks saved**, then test a cold start with the commands below. Submitted tasks should return. An unsubmitted draft is process-local and may disappear.

```sh
adb -d shell am force-stop io.goi.tasks
adb -d shell am start -W -n io.goi.tasks/io.goi.GoiActivity
```

- **Text counter:** For a separate, temporary draft, run the following. It leaves Tasks and its data alone. Replace `-d` with `-e` for the emulator.

```sh
go run ./cmd/goi-android -id io.goi.textcounter -name "Text counter" \
  -o dist/android/textcounter.apk ./examples/startertext
adb -d install -r dist/android/textcounter.apk
adb -d shell am start -W -n io.goi.textcounter/io.goi.GoiActivity
```

Type `café` and `München` on separate lines. Look for duplicated or missing characters, try backspace and check the caret near the bottom of the field. Rotate with the keyboard open. Press Back to dismiss it, tap again, then go Home and return via Recents. Record the keyboard app and the first step that behaves unexpectedly. This example does not persist drafts across process death.

Multiline fields request a Return key. After hiding the keyboard with Back, tap the same field once to reopen it.

Try `😀🚀👍` using the keyboard's emoji panel. The Android fallback draws individual supported emoji in color (U+1F300–U+1FAFF). Complex sequences such as families and skin-tone combinations may display as separate symbols. Full IME composition, predictive Back, accessibility and GPU rendering remain open. See [validation notes](editor-followups.md#android-prototype).

## Text selection and clipboard

`TextField` and `TextArea` use Android's themed handles and floating edit menu. No app setup is required. With both example APKs updated, try these checks:

1. In Text counter, type `one two three four`. Hold **two** and lift. Drag the left handle to the start of **one**, then the right handle to the end of **three**. Choose **Copy**.
2. Switch to Tasks, hold the empty draft field and choose **Paste**. Check that `one two three` appears. Also try copying `München 😀` from a different Android app.
3. Tap in the draft and drag the single insertion handle between words. Type a character to verify its position. Tap the handle to open the menu.
4. Choose **Select all**, then **Cut**. Paste back into Text counter. Repeat across multiple lines, near the keyboard and after rotation.

The menu adapts to the field. Read-only text supports selection and copying. Password fields suppress Cut and Copy. Hardware keyboards can use Ctrl+X, Ctrl+C, Ctrl+V and Ctrl+A.

For app commands, `desktop.ReadText(ctx)` and `desktop.WriteText(ctx, text)` use the same Android system clipboard. Call them while the app has window focus, in response to a user action, and handle errors. The menu checks clipboard availability without reading the contents. Android can display a clipboard preview or paste notification. Only plain text is supported; image and file clipboard formats are unavailable.

## Troubleshooting

| Symptom | Check |
|---|---|
| `unauthorized` or no phone | Unlock and accept the USB debugging prompt. Check the cable and [Linux USB permissions](https://developer.android.com/studio/run/device). |
| `INSTALL_FAILED_NO_MATCHING_ABIS` | Compare `adb -d shell getprop ro.product.cpu.abi` with `-abi`. Rebuild with both defaults if unsure. |
| `INSTALL_FAILED_UPDATE_INCOMPATIBLE` | Restore the previous signing key or choose a separate `-id`. Uninstalling deletes private data, including saved tasks. |
| App exits at launch | Check `adb -d logcat -b crash -d` and `adb -d logcat --pid="$(adb -d shell pidof -s io.goi.tasks)"` for a running app. Review logs for private data before sharing. |
| Missing `android.jar`, `aapt2` or `clang` | Verify the SDK root, exact platform 35, build tools and side-by-side NDK. |
