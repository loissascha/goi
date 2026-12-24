# Media release checklist

Coverage through 2026-12-22 for [v1.10.0](releases/v1.10.0.md), including [physical iPhone results](ios-todos.md#physical-iphone-results). Windows playback was tested in a VM without audio hardware. Run the same [acceptance checks](#acceptance-checks) on each port. Record the revision, OS, backend, renderer, hardware, source and observed result. A cross-build, muted test or simulated device is not an audible hardware pass.

## What works today

| Target | Video and track selection | Background and system controls | Next check |
|---|---|---|---|
| Linux Wayland and X11 | GStreamer; live software and GLES on Wayland and XWayland. FFmpeg local stills. | Both minimize policies passed. Physical Play/Pause worked on Wayland. | Standalone Xorg, mixed DPI, prolonged playback and audio route changes. |
| Windows Win32 | amd64 Media Foundation; software and D3D11 visuals passed, track selection and decoded tones checked | Opt-in minimized playback passed by clock; Windows system controls tested from another process | Verify audible sync, hardware decode, mixed DPI, WinMM and capture devices. |
| macOS Cocoa | AVFoundation; software and Metal. Embedded audio switching heard on Metal. | Hiding or minimizing releases the video player. No system transport integration. | Check both renderers with track changes, sleep, multiple displays and audio route changes. |
| Web | HTML video; Safari audible. Chromium muted on WebGL 2 and Canvas 2D. Audio choices depend on `audioTracks`. | Hidden tabs release video. No Goi Media Session API integration. | Test Firefox, mobile browsers and audible Chromium. Respect browser gesture and suspension policies. |
| Android TV | Fire TV Stick AFTSSS, API 28: embedded clip, Localstream movie, overlays, subtitles, audio switching and remote keys. | `MediaSession`, optional foreground service; Home, Pause, Play, return and Stop checked. | Test held keys, absolute seeks, sleep, competing apps and disconnects. |
| Android phone/tablet | Same backend; ARM64 build. Phone video runtime still open. | Ordinary sound tested on Pixel. Service and lock-screen behavior unverified on phone. | Run the [Android checks](#android-background-checks), rotate and test split screen, fullscreen and Back. |
| [iOS](video.md#ios) | AVPlayer on iPhone 12 Pro Max: audio, subtitles, language switching, seek and speed passed. | Background playback passed on the phone. Simulator probes exercised system commands. | Check interruptions, route changes and Control Center commands on hardware. |
| SDL3 | Missing, including on macOS | No video session | Decide support per backend; do not infer video support from a working renderer. |

Unsupported video builds return `video.ErrUnsupported`. Native desktop WAV/PCM output runs independently of window frames; it does not require the Android service. On Android and iOS, `sound.BackgroundPlaybackSupported()` and `video.BackgroundPlaybackSupported()` report the packaging opt-in. Video also reports support on native Linux and Win32 amd64. On the Web, embedded video uses Blob URLs; native paths are unavailable. Only offer audio selection when the decoder exposes multiple choices. Chromium's experimental flag is test coverage, not a deployment requirement.

## Linux and Windows ports

- [x] **Linux desktop, 2026-12-21:** `b1da121` plus the fullscreen cursor change, openSUSE Tumbleweed amd64, `CGO_ENABLED=0`. On `goiwayland` software the user confirmed audible flash sync after unmuting the app in PipeWire, both audio switches, paused subtitle seeks including the gap and German text, fullscreen controls and both minimize policies. With GLES the user verified cursor hide/reveal, physical Play/Pause while another app had focus, Localstream mid-movie seek and dialogue sync, return to Test clip, 0.5× and 2× and replay.
- [x] **XWayland, same desktop:** `goix11` software passed resizing, captions, fullscreen pointer hiding and default paused return. GLES passed opt-in background playback, resume, fullscreen, seeking and moving between displays. Display scale differences were not established.

- [x] **Linux automated checks:** after `475e896`, openSUSE Tumbleweed 20261215 amd64. [Reproduction commands](video.md#linux-checks). Muted `TestLinuxVideoWindow` used a private KWin virtual Wayland output, XWayland and Xvfb, software and GLES at 1.25× UI scale. Wayland and XWayland also confirmed fullscreen and restore. All three reattached the paused view. `TestVideoComposition` verified clipped picture, black bars, translucent overlay and incremental damage on software and AMD radeonsi GLES. `TestLinuxSession` used a private D-Bus client. `TestLinuxVideoHTTP` checked an encoded query, range request, seek and sanitized HTTP 401 error. `TestLinuxFrames` checked flash pixels, actual timestamps, cancellation and EOF.
- [x] **Linux output and retry:** [private PipeWire loopback](audio-followups.md#next-validation) verified the selected tones after switching both ways, half gain and mute. The HTTP test also checked truncation followed by a successful seek after reopening the same URL.

- [ ] **Wayland:** repeat with physical fractional-scale and mixed-DPI transitions. The automated 1.25× check uses application scaling.
- [ ] **X11:** check the same behavior on a native X11 session, including stacking, focus and window teardown. Record XWayland separately.
- [x] **Win32 VM:** after `3dbd661`, Windows 10 Pro 19045 amd64, Microsoft Basic Display Adapter, `goiwin32` software. User confirmed smooth embedded playback, interactive inline/expanded overlays, subtitles and fullscreen. Localstream movie: early mid-movie seek, pause/resume, minimize/restore paused by default and advancing with background enabled, then return to the clip. [Test details](win32.md#video).
- [x] **Win32 HTTP:** local server checked the encoded query and observed a byte-range request. A separate HTTP 401 test reported a player error without exposing the source URL or token.
- [x] **Win32 network:** MDN HTTPS playback and seek passed. A truncated loopback response produced a bounded error; reopening the same URL with a healthy response resumed playback.
- [ ] **Win32 hardware and endurance:** check audible gain, sync, track changes and background sound, GPU decode, physical DPI transitions, Windows N, midstream expiry, disconnects and long sessions. The VM has no audio endpoint, microphone or webcam.
- [ ] For each port, document runtime libraries, supported formats and packaging. Keep decoding optional and report missing runtimes without breaking non-media applications. Test both available accelerated and software paths.

Start with [`video/player_surface.go`](../video/player_surface.go), [`video/unsupported.go`](../video/unsupported.go) and the [backend contract](../internal/backend/video.go). Match the backend build constraints. Use [Cocoa](../internal/backend/cocoa/video_darwin.go) as a reference for presenting one native video per window beneath interactive Goi widgets. Keep decoded frames out of the Go layout loop. Preserve the full picture rectangle while clipping the visible region. Report preparation, errors, timing and actual track selection; handle each seek serial once. Release the surface and notify the player on detach. Check [backend selection](backends.md) before adding dependencies.

## Acceptance checks

- [ ] **Display sleep:** play a movie past the device's idle timeout without input, both inline and fullscreen. Seek and let it buffer. Confirm normal idle behavior after pause, completion, failure, Home/minimize (including background audio), and closing the player. On Android TV check `adb shell dumpsys window` for `mHoldScreenWindow` during playback and after pause. Check Windows with `powercfg /requests`. Record physical results separately from [automated checks](editor-followups.md#video-overlays).

Run `go run ./examples/video` on a supported native desktop, or follow the [Web](video.md#web), [Android](video.md#android) or [iOS](ios.md#files-network-and-media) launch instructions. Start with the bundled 30-second clip; no server or credentials are required.

- [ ] **Sources:** test the embedded reader, a local MP4 where supported, and a [seekable HTTP(S) movie](video.md#network-test). Seek before the download completes. Check invalid files, unavailable codecs, expired credentials and interrupted connections. Keep URLs with credentials out of logs, screenshots and media metadata.
- [ ] **Transport:** check paused preview, Play, Pause, rapid forward/backward seeks, end, replay, speed, mute and gain. Compare the white flash with the beep and check long-session drift.
- [ ] **Tracks:** switch from one high beep to two lower beeps while playing and paused. Preserve position, gain, speed and subtitles. Test single-track fallback. Switch English WebVTT, German SRT and Off; seek into a cue and the 10–12 second gap. A bad subtitle must not stop playback.
- [ ] **Presentation:** switch inline/expanded without restarting. Check scaling, letterboxing, clipping, scrolling, captions, controls above video, idle hide/reveal, keyboard and pointer or remote navigation. Test source replacement and repeated close/reopen.
- [ ] **Lifecycle:** hide and return with the default policy, check paused position and resource release. Confirm idle windows do not keep drawing. Verify no sound after closing the player or quitting.
- [ ] **Audio hardware:** use `examples/sound` and `examples/stream` at low volume. Check repeat, gain, stop, device changes, underruns and release. Record [sound and microphone results](audio-followups.md) separately from [camera checks](camera.md#platform-coverage-and-checks).

### Android background checks

Build `examples/sound` and `examples/video` with `-background-playback`; add `-tv -abi armeabi-v7a` for the tested Stick. Use separate application IDs. See [sound setup](sound.md#background-playback) and [video setup](video.md#background-playback).

- [x] Compare ordinary and opted-in APK permissions. Only the opted-in build declares the playback service, two foreground service permissions and wake lock. Neither needs microphone permission for playback.
- [x] Fire TV: with the video checkbox off, Home releases the session; return paused. With it on, play a movie, press Home, pause/resume via system commands and reopen. Check both playing and paused returns. [Recorded positions](editor-followups.md#video-overlays).
- [x] Fire TV: loop the opted-in chime. Use `adb shell dumpsys media_session`, `dumpsys audio`, `dumpsys power` and `dumpsys activity services <app-id>` on the device. Pause releases focus and the `goi:playback` wake lock; Play reacquires them. Stop releases the service. [Results](audio-followups.md#next-validation).
- [ ] Repeat on a locked phone using notification, lock-screen and headset controls. Test a continuous `sound.NewBackgroundStream` producer, queue backpressure during Pause, Close while paused, natural completion, focus denial, unplug, Activity recreation, task removal and process death. Verify no automatic restart or leaked wake lock.

## Before tagging

### v1.10.0

Checks for `563fd3b`, macOS arm64, Go 1.27.5, 2026-12-22:

- [x] `go test ./...`, `go test -tags sdl3 ./...`, `go test -race ./sound ./video`, `go vet ./...` and `sh scripts/check-backends.sh` passed.
- [x] `go mod verify` and `go mod tidy -diff` passed. The [WebAssembly tests](web.md#checks) passed under Node 26.14.0.
- [x] `go run ./examples/canvas -renderer software -frames 4` reported `goicocoa renderer: software` and exited.
- [ ] Repeat live media checks after the backend removal. The iPhone results above cover the earlier fixes in `85ad64b`. Keep native sound tests opt-in and muted.

### v1.9.0

Checks for `8258994` (v1.9.0 code), Linux amd64, Go 1.27.5:

- [x] `go test ./...`, `go test -tags gogpu ./...`, `go test -tags sdl3 ./...`, `go test -race ./sound ./video`, `go vet ./...` and `sh scripts/check-backends.sh` passed. The full suite also passed with `CGO_ENABLED=0` separately for `goiwayland`, `goix11` and `goiwayland,goix11`. Keep native sound tests opt-in and muted.
- [x] `go mod verify`, `go mod tidy -diff` and `sh scripts/check-packaging.sh` passed. Windows amd64 and macOS arm64 test packages cross-compiled with cgo disabled.
- [x] WebAssembly package tests passed under Node. The [extended browser suite](web.md#checks) and both video checks (`--video` and `--audio-tracks`) passed with Playwright 1.61.1 and Chromium 149.0.7827.55. Video ran muted on WebGL 2 and Canvas 2D. An older Chromium 147 build lost its WebGL context when its GPU process crashed.
- [ ] Repeat the [Cocoa regression](platform-parity.md#cocoa-progress) on a logged-in Mac. Earlier live playback checks are recorded there.
- [x] Reviewed the coverage table, [device roadmap](device-roadmap.md), [release notes](releases/v1.9.0.md), [shipping requirements](shipping.md#media-dependencies) and [Android distribution](android-release.md). Android production packaging remains separate from the library release.

## Feature backlog

These are follow-ups to the playback baseline. Decide release scope explicitly before treating them as blockers.

- [ ] **Desktop:** the first open editor priority is [native clipboard interoperability](editor-followups.md#next-priorities), especially cross-application image exchange, large transfers and shutdown. Use a disposable clipboard for live tests.

- [ ] **System integration:** evaluate macOS Now Playing/remote commands and browser Media Session. Test physical media keys on Windows and additional Linux shells. Add picture-in-picture separately from soundtrack-only playback.
- [ ] **Streaming:** verify Localstream episodes, real subtitle URLs and multi-language responses when available. Test reconnect, token refresh and watch-history restoration in the application. Evaluate HLS/adaptive streaming after direct HTTP playback.
- [ ] **Tracks and captions:** embedded subtitle discovery, styling and cue placement, language preferences and accessibility tracks. Separate external audio synchronization from embedded track switching.
- [ ] **Sources:** Android document picker/content URIs, browser file selection and large assets without staging an entire copy.
- [ ] **Editor:** extend local [frame extraction](video.md#frame-extraction) and thumbnails beyond Linux and Win32 amd64. Test rapid scrubbing and add frame stepping.
- [ ] **Recording:** independent Android background microphone opt-in, permission revocation and explicit Stop. See [device roadmap](device-roadmap.md#optional-background-audio) for lifecycle requirements.
