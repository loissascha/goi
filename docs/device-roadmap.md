# Device roadmap

Start with reliable Android phone and tablet support, then bring the same APIs to Android TV. Keep device packages optional: importing Goi should not open hardware, trigger a permission prompt or require a media driver.

## Current coverage

Use the [media release checklist](media-release.md) for the Linux and Windows ports, playback acceptance tests and remaining feature gaps. See [platform parity](platform-parity.md) for window and renderer checks.

**Live** means a real device was reported working for at least one configuration. **Sim** means a virtual device or synthetic source. **Built** means a build only. **API** means implemented with hardware checks open. **Gap** means missing. Web results are browser-specific. Android TV emulator results are tracked separately below.

| Capability | Linux | Windows | macOS | Web | Android | iOS |
|---|---|---|---|---|---|---|
| [Clips and PCM streams](sound.md) | Live (PipeWire Pulse) | API | API (muted tests) | Live (browser unspecified) | Live (Pixel 9 Pro XL, Android 17) | Live (Audio Queue) |
| [Microphone](audio-followups.md) | Live | Built | Live (Cocoa) | Live (Safari), Sim (Chromium) | Live (Pixel 9 Pro XL) | Live (default input) |
| [Webcam](camera.md) | Live | Built | Live (Cocoa) | Live (Safari), Sim (Chromium) | Live (Pixel 9 Pro XL, front and rear) | Live (preview and stop) |
| [Video playback](video.md) | Live (Wayland and XWayland, software and GLES) | Sim (Win32 amd64 VM, no output device) | Live (Cocoa software and Metal) | Live (Safari), muted (Chromium) | Live (Fire TV Stick AFTSSS) | Live (AVPlayer) |
| [Pen and tablet](widgets/interactive-canvas.md) | API (X11/Wayland) | API | API | Verify | Verify | Verify |
| [Display transitions](platform-parity.md) | Verify mixed DPI | Verify mixed DPI | Live (same scale) | Verify density changes | Live (phone rotation) | Live (Touch & rotation) |

For each pass record revision, OS, backend, device or emulator, permissions, reproducer, observed result and remaining hardware work in the linked checklist. A successful build or muted playback does not establish audible quality.

## iOS prototype

The [UIKit port](ios.md) shares the mobile frame loop and touch handling with Android. [All nine Goi Hardware checks](ios-todos.md#physical-iphone-results) passed on an iPhone 12 Pro Max running iOS 26.3 on 2026-12-22. The update resolved silent playback, camera shutdown delays, pinch routing and canvas border flicker. See the [Android comparison](ios-todos.md#android-comparison) for platform differences and remaining coverage.

## Android first

1. **Playback.** Pixel 9 Pro XL passed [Bluetooth headphone playback](audio-followups.md#next-validation). Check speakers, wired outputs, competing media and route changes.
2. **Capture.** Pixel 9 Pro XL passed [microphone](audio-followups.md#microphone-validation) and [camera](camera.md#platform-coverage-and-checks) checks including denial, retry, Home, lock and restart. Test external inputs and devices without a camera or microphone.
3. **Input and lifecycle.** Test physical keyboards, directional focus, Back, IME composition, TalkBack, multi-touch and restored state after process death. Verify split screen and large layouts.
4. **Platform services and delivery.** Follow the [Android backlog](android-todos.md) for documents, sharing, networking, GPU fallback, release packaging and CI.

## Video playback

The optional [goi/video](video.md) package provides a reusable view and replaceable controls. The player owns decoding, audio sync and playback state. The application owns credentials, watch history and resume policy.

- [x] **Linux editor preview.** [FrameAt](video.md#frame-extraction) uses `ffprobe` and `ffmpeg` for local and staged clips on Wayland and X11. The shared fixture checks cover flash pixels, timestamps, cancellation and end of file.

- [x] **Fire TV prototype.** `MediaPlayer` and `TextureView`, embedded H.264/AAC MP4 staged to a private file, preview, Play, Pause, seek, replay, Home and paused return. Verified a remote HTTP range seek using an ADB tunnel and test credentials.
- [x] **Localstream movie over LAN HTTP.** [Fire TV results](editor-followups.md#android-prototype): authenticated MP4 playback, mid-movie seek and pause.
- [x] **[Expanded player](video.md#custom-overlays).** Timed controls, seek bar, volume, speed, subtitle menus and keyboard shortcuts. Fullscreen tested on macOS and Safari; remote navigation tested on Fire TV.
- [ ] **Presentation and sources.** Verify scrolling clips and Android phone fullscreen transitions with overlays. Check HTTPS, decoder failures and document picker sources.
- [x] **[External subtitles](video.md#subtitles).** WebVTT and SRT, track switching, Off, multiline Unicode and media-clock timing on macOS, Web and Fire TV.
- [x] **[Embedded audio tracks](video.md#embedded-audio-tracks).** Dual-AAC test clip, audible switching on macOS, Fire TV and Safari. Web requires browser audio track support.
- [x] **[Player overlays](video.md#custom-overlays).** Application-defined Goi controls over inline and expanded video, including pointer and Fire TV remote input. Leave room for captions when placing controls.
- [ ] **Localstream.** Check episodes, expired credentials, interrupted connections, progress restoration and actual server subtitle URLs. Keep tokens out of diagnostics. Direct playback comes before HLS.
- [x] **[Android media controls](video.md#android-media-controls).** Fire TV Stick: physical Play/Pause, Fast Forward and Rewind, system dispatch, audio focus acquisition/release, Home and paused position restoration.
- [ ] **Remote and lifecycle.** Test held keys, controller absolute seek, Back from fullscreen, sleep, competing audio and output changes. Repeat playback, replay and seek sync on Pixel. Stop playback on pause by default.
- [x] **macOS.** [Cocoa](platform-parity.md#cocoa-progress) passed embedded MP4 playback with software rendering and an authenticated Localstream movie with Metal.
- [x] **Web.** [Safari and Chromium](editor-followups.md#browser-validation) passed embedded playback and source switching. Safari also passed audible Localstream playback and seeking.
- [x] **Windows VM.** [Win32 amd64](win32.md#video) passed the embedded and Localstream visual checks, including minimized return. Media Foundation selected both audio languages. Speaker output remains open.
- [x] **Linux automation.** [Wayland and X11](video.md#linux-checks) ran the fixture with software and GLES. GStreamer fake-sink checks covered audio selection, time progression, suspension and HTTP range access. FFmpeg returned local stills and thumbnails.
- [x] **Linux desktop.** [Live checks](media-release.md#linux-and-windows-ports) passed on Wayland and XWayland, including physical media keys and a Localstream movie on Wayland GLES.
- [ ] **Portability.** Check standalone Xorg, Linux mixed-DPI displays and physical Windows hardware. Check file access and URL restrictions per platform. Compare native playback with a portable decoder where library formats require it.
- [x] **Windows editor preview.** [FrameAt](video.md#frame-extraction) on Win32 amd64 returns local or staged stills and thumbnails with actual presentation timestamps. Fixture tests cover cancellation, EOF and independent playback.
- [ ] **Editor preview.** Add frame stepping, test rapid scrubbing with variable frame rates and extend extraction to other backends.

## Optional background audio

Keep the default: Activity pause stops playback and releases the microphone. Enable each background capability independently at packaging time and for a user-started session.

- [x] **Android playback.** Opt-in `mediaPlayback` service for [clips and PCM streams](sound.md#background-playback) and [video soundtracks](video.md#background-playback). Fire TV: looping clip and Localstream movie through Home, system Pause/Play, return and Stop. Checked APK permissions with and without the flag.
- [ ] **Playback hardware checks.** Exercise continuous PCM, lock-screen and notification controls, headset disconnect, competing audio and Activity recreation on a phone.
- [ ] **Microphone for recording apps.** Start a `microphone` foreground service while the app is visible and microphone access is granted. Continue capture through Home and lock with an ongoing notification and Stop action. Release immediately on stop or permission loss. Never restart capture automatically after process death.
- [ ] Verify each mode separately on hardware, including notification controls with the screen locked. Check that ordinary builds request no extra permissions and still stop on pause.

## Android TV readiness

- [x] [Opt-in TV launcher](android.md#android-tv-and-remote-navigation): `-tv` adds a debug banner and Leanback category and makes touch optional. Android TV API 36 ARM64 emulator: installed and opened TV Checklist from Apps at 1080p.
- [x] [Remote navigation](editor-followups.md#android-prototype): completed the checklist and returned to the launcher with D-pad, Select and Back. Headless checks cover scroll reveal and dialog focus restoration.
- [x] Fire TV Stick AFTSSS, API 28, 1080p, `armeabi-v7a`: physical remote checklist, held slider adjustments, keyboard preview, deletion and return to navigation passed. See [editor checks](editor-followups.md#android-prototype) and [audio checks](audio-followups.md#next-validation).
- [x] Fire TV Stick AFTSSS at 1080p: [Remote Check and Images](android.md#remote-regression-check) passed 40-row scrolling, column navigation, popup cancellation, filtering, dialog focus restoration, image fitting and background changes.
- [ ] Check additional TV remotes, keyboards and 4K hardware. Verify readable text, focus contrast, safe margins and smooth scrolling from across a room.
- [ ] Test Home, sleep, audio focus interruptions and HDMI/Bluetooth output changes. Handle missing touch, camera and microphone gracefully.
- [ ] Repeat on additional TV hardware. Record remote model, Android version, resolution and audio route.

## Other open hardware checks

- [Input and displays](editor-followups.md): pen pressure, tilt, eraser and mouse handoff; mixed-DPI displays and disconnect; clipboard ownership after exit. [Wayland](wayland.md) still lacks touch.
- [Audio](audio-followups.md): Windows devices, browser AudioWorklet capture under load, USB device changes, sleep, dropouts and measured latency.
- [Camera](camera.md): Windows hardware, real Firefox and Chromium inputs, negotiated resolutions, unplug and restart.

## Candidate optional packages

These are proposals, not available imports. Before choosing an API, document platform availability, permission prompts, cancellation, disconnect behavior and a device-free test strategy.

| Candidate | First useful demonstration |
|---|---|
| `goi/gamepad` | Enumerate controllers, display buttons and axes, handle reconnect and optional rumble. Keep ordinary TV remote navigation independent. |
| `goi/midi` | List ports, receive notes and send note-off on shutdown. |
| `goi/bluetooth` | Discover a Bluetooth LE peripheral and subscribe to a characteristic. |
| `goi/serial` | Select a port, exchange data and cancel a pending read on unplug. |
| `goi/sensors` | Display accelerometer, gyroscope and orientation samples; suspend on pause. |
| `goi/screen` | Preview a user-selected window or display and handle revoked access. |
| `goi/location` | Request a foreground position and handle approximate access or denial. |
| `goi/print` | Preview a page and submit or cancel a native print job. |
