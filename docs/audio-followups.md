# Soundi follow-ups

Soundi reported against v1.1.1 (`4768e1c`), Linux/X11. Work started from `f27710e`. See [playback](sound.md), [numeric editing](widgets/float-field.md) and [the envelope example](../examples/envelope/main.go). The sound package is independent of window backend and renderer.

## Microphone validation

Win32 amd64 after `5dbb623`: `go test ./sound -run TestWinMM` submitted 60 seconds each of mono and stereo 48 kHz PCM in memory, feeding split blocks into the input queue. It checked sample order, wraparound, invalid headers, final short writes and write errors. Physical microphone, speaker, latency, unplug and restart checks remain outstanding.

Manual [meter](sound.md#microphone-input) passes as of 2026-12-21: Linux, macOS, Safari on macOS and Android. The Linux microphone model and audio server were not recorded.

| Platform | Manual microphone test | Other evidence |
|---|---|---|
| Linux | Passed (user report) | Private PipeWire monitor tested |
| Windows | Outstanding | WinMM enumerated zero inputs without error on Windows 10 Pro 19045 QEMU. No microphone available. |
| macOS | Passed (MacBook, Audio Queue/purego) | goffi cross-built |
| Browser | Passed (Safari 27.0.1 on macOS) | Chromium with a simulated microphone |
| Android | Passed (Pixel 9 Pro XL, Android 17) | Android 17 emulator with host audio disabled |
| iOS | Passed (user report) | `011e7eb`, 2026-12-22, iPhone 12 Pro Max, iOS 26.3: Microphone passed. Speaker & streaming was silent. Video audio worked. |

### Capture checks and follow-ups

- [ ] 2026-12-22, `goiios` after `a10a12a`: foreground clips and streams now activate the playback category even in Silent mode. `sh scripts/check-ios-playback.sh` passed on iPhone 18 Pro Simulator: muted clip and stream advanced concurrently, stopping one preserved the category and closing both restored it. Retest both sources audibly on the phone with background playback off, then on. Silent switch position in the original failure is unknown. No Soundi workaround removed.

- [ ] 2026-12-22, `goiios` `011e7eb`, iPhone 12 Pro Max, iOS 26.3. [Goi Hardware](ios-todos.md#physical-iphone-results) → **Speaker & streaming**: user heard no sound. **Video** had audible output and background playback worked. Separate chime and tone results, route, volume and silent switch position were not recorded. No Soundi workaround removed.

- [x] **iOS silent output.** 2026-12-22, after `1ba0d96`, iPhone 18 Pro simulator, iOS 27.3. `sh scripts/check-ios-playback.sh` submitted silent PCM, rejected a second session, paused and resumed the clip through the Go command callback, stopped it, opened a stream, ignored the stale Stop and ended the stream on a synthetic interruption. No Soundi workaround removed.
- [ ] **iOS hardware.** [Meter build](ios.md#files-network-and-media): verify denial, retry, default input, Stop, Home, restart, route changes and release. Check audible playback, Control Center, locked playback, competing sessions, latency and wired/Bluetooth interruptions separately.

- [x] **Capture, development checkout based on `0330230`.** Linux host, `goiweb`: `node scripts/check-web.cjs --microphone` uses full Chromium with a fake device. Verified 48 kHz mono frames, stop, track release, reopen, late grant after closing and simulated rejection. The regular browser suite passed separately. Headless shell rejects `getUserMedia`. `goiandroid`: `go run ./cmd/goi-android -microphone -id io.goi.mictest -name Meter -o /tmp/opencode/goi-mic.apk ./examples/microphone` built both ABIs. Android 17 x86_64 emulator with host audio disabled: denied access, retried, granted, saw 33,024 frames with zero Go queue drops, backgrounded and restarted capture. No physical input or application workaround verified.
- [x] **MacBook microphone**, `f31dc50`, macOS 27.0.1, 2026-12-21. User ran `examples/microphone` in an ad hoc signed `goicocoa` Meter bundle (Audio Queue/purego) and `goiweb` on localhost in Safari 27.0.1. Both prompted, responded to speech at 48 kHz mono, showed rising frame counts with zero reported drops, restarted after stop and released on close. Safari also responded after a five-second tab switch and restarted after refreshing devices. No application workaround removed.
- [x] **Pixel 9 Pro XL microphone**, 2026-12-21, checkout after `7c60145`, Android 17 ARM64, `goiandroid`/AudioRecord. User ran `examples/microphone` with `-microphone`, denied once, retried and granted access. The 48 kHz mono meter followed speech with zero reported drops. Stop, Home and screen lock released capture. Both interruptions required a manual restart, which worked. Actual input route not confirmed. No application workaround removed.
- [ ] **Native and browser capture hardware.** Test WinMM, macOS goffi, Firefox and Chromium with real inputs. Check denial and retry, device changes, stereo, sleep and prolonged tab suspension. Measure latency and dropouts under load. Browser capture still needs an AudioWorklet path for long main-thread stalls.

- [x] **Linux capture software path.** Development checkout based on `0330230`, private PipeWire Pulse server with a null sink and its monitor, no hardware. `GOI_TEST_INPUT=goitest.monitor go test -race -count=1 -run '^TestInputDevice$' ./sound` exercised enumeration, 48 kHz mono and stereo reads, close and reopen. A separate no-cgo check set the virtual monitor as default and received the injected signed stereo pair (1200, -1300). Device-free tests cover queue overflow, wraparound, cancellation and shutdown. No application workaround removed.
- [ ] **Additional Linux coverage.** Run `go run ./examples/microphone` with built-in and USB microphones on PipeWire Pulse and PulseAudio. Check source selection, mute, denial, unplug, refresh, restart, release on window close, latency and dropped frames under load. `GOI_TEST_INPUT` opts into capture from a named source without playback or file output. Keep it unset for normal tests.

## Next validation

- [x] 2026-12-21, openSUSE Tumbleweed amd64, `b1da121` plus cursor changes, Wayland and PipeWire Pulse. The Video stream was muted in the desktop mixer despite full in-app gain. Unmuting just that stream on the Universal Audio Volt 1 restored audible flash sync. The user confirmed English → German while paused and German → English while playing, mute/unmute, physical Play/Pause, Localstream dialogue sync, speed and replay. `examples/sound` passed chime completion, repeat, gain and Stop. `examples/stream` passed frequency and gain changes, mute and restart with zero reported short requests. Capture was not repeated. Device changes, unplug and prolonged sync remain open. No Soundi workaround removed.

- [x] 2026-12-21, Linux after `475e896`, openSUSE Tumbleweed amd64. [Private PipeWire checks](video.md#linux-checks): switching the dual-AAC clip at 1.5 s and 4.5 s left the old language in the output at the next flash despite the reported selection. Flushing queued audio at the running position on seekable sources fixed both directions. `CGO_ENABLED=0 sh scripts/check-linux-audio.sh` measured English 660 Hz 0.0350, German 330 Hz 0.0348/0.0350, half gain 0.0175/0.0174, mute below threshold and English 0.0351 on return. Monitor onset relative to decoded flash ranged from −6 to +3 ms in this run. A separate race-enabled 60 s silent stream submitted 2,647,184 frames with zero short requests. Mono/stereo monitor capture, reopen, clip playback and PCM offset passed. Physical sync, audible output, USB and Bluetooth changes remain open. No Soundi workaround removed.

- [x] 2026-12-21, openSUSE Tumbleweed amd64 after `475e896`, [Linux video checks](video.md#linux-checks). GStreamer with a synchronized fake audio sink reported English and German selections, a paused switch followed by a seek, playback at 1.5×, replay and both suspension policies. Private D-Bus MPRIS transport passed. Xvfb and virtual KWin window tests were muted. Still check actual tone changes, flash sync, gain, media keys, USB devices, unplug and restart on hardware. No Soundi workaround removed.

2026-12-21, Win32 amd64 VM after `3dbd661`. Device-free queue tests passed. `GOI_TEST_SOUND=1 go test -count=1 ./sound` failed at `waveOutOpen` in `TestDevice`, `TestStreamDevice` and `TestPCMDeviceOffset`: zero output devices (WinMM 2). Open errors now report missing devices or the WinMM description. Retest clips, continuous PCM, capture, unplug and restart on a host with endpoints.

For video, `GOI_TEST_WIN32=1 go test -count=1 -v ./video -run TestMediaEngine/file` confirmed exclusive English and German selections. An independent Media Foundation Source Reader matched by language (stream order differs), decoded mono 44.1 kHz PCM and measured English 660 Hz amplitude 0.0350, German 330 Hz amplitudes 0.0353 and 0.0346, with a quiet tail. This verifies the fixture and selection mapping. Playback output, audible switching, gain and flash synchronization remain unverified.

- [x] 2026-12-21, `goiandroid` after `561ea4d`, Fire TV Stick AFTSSS API 28. Build `examples/sound` with `-tv -background-playback`, enable background audio and Repeat, play, then press Home. ADB confirmed `GoiAudio` stayed playing. System Pause released focus and the wake lock, Play restored both and Stop released the session and service. Continuous PCM, Bluetooth, unplug, competing audio and phone lock-screen controls remain open. No Soundi workaround removed.

- [x] 2026-12-21, after `22cb050`, [dual-AAC clip](video.md#embedded-audio-tracks). User heard the single high beep and double low beep on Cocoa Metal, Fire TV Stick AFTSSS and Safari, switching while playing and paused. Muted Cocoa verified AVFoundation selection. Android phone, Bluetooth and a real multi-language stream remain open. No Soundi workaround removed.

- [x] 2026-12-21, `goiandroid` after `ad6e670`: Fire TV Stick AFTSSS [foreground video session](video.md#android-media-controls). `dumpsys audio` showed focus on Play, released on Pause and Home; `dumpsys media_session` confirmed paused restoration. Competing media, headphone unplug, Bluetooth controls and Pixel runtime checks remain open. No Soundi workaround removed.

- [x] 2026-12-21, after `ca951d6`. [Expanded player](video.md#custom-overlays): user checked speed and gain on Cocoa Metal and Fire TV Stick, mute and volume in Safari. Muted Cocoa checked AVPlayer properties; muted Chromium checked browser properties. Phone, audio route changes and long-session sync at different rates remain open. No Soundi workaround removed.

- [x] **Browser video**, 2026-12-21, `goiweb` after `e24fe7d`. Safari on macOS: user confirmed [test clip](video.md#web) beep/flash sync with one Play click, paused return from another tab, and audible Localstream movie playback. Chromium WebGL 2 and Canvas 2D automation was muted. Audible Chromium, Firefox and mobile browser checks remain open. No Soundi workaround removed.

- [x] **Cocoa video**, 2026-12-21, macOS 27.0.1, AVFoundation after `377087f`. User confirmed [embedded clip](video.md#macos) beep/flash sync and paused return from minimization on software, plus synchronized Localstream movie audio and seeking on Metal. Route changes and sustained playback remain unchecked. No Soundi workaround removed.

- [x] **Video A/V sync**, 2026-12-21, `goiandroid`, Fire TV Stick AFTSSS API 28, Android `MediaPlayer` (separate from AudioTrack). [Embedded test pattern](video.md): user confirmed audible beeps aligned with flashes, playback after seeking, replay and immediate silence on Home. Output route and numerical sync offset not measured. Check competing audio, route changes and Pixel playback next. No Soundi workaround removed.

- [x] **Android playback**, 2026-12-21, checkout after `7c60145`, `goiandroid`/AudioTrack. macOS arm64 host, Android 15 API 35 ARM64 emulator with `-no-audio`. [Muted check](sound.md#android-playback) passed: two one-frame mono plays during a 48 kHz stereo stream. `examples/sound` looped and released focus after disabling Repeat. `examples/stream` showed 287,898 frames with zero short requests, released focus on Home, reported interruption on return and reached 453,832 frames with zero short requests after tapping Play again. Verified focus requests and releases with `adb -e shell dumpsys audio`. Both examples built for arm64-v8a and x86_64 without permissions. The microphone demo also captured 1,377,024 simulated frames with zero drops. No application workaround removed.
- [x] **Bluetooth headphones**, 2026-12-21, checkout after `7c60145`, Pixel 9 Pro XL, Android 17 ARM64, `goiandroid`/AudioTrack. User tested `examples/sound`: clean ending, regular repeats, smooth volume changes, completion after disabling Repeat and immediate Stop. In `examples/stream`, frequency and gain changes, Mute and Play sounded clean with zero reported short requests. Home and screen lock both silenced playback; returning stayed silent until Play successfully restarted it. No application workaround removed.
- [ ] **Android hardware.** Check competing media, calls, wired and Bluetooth route changes and unplug. Measure latency and repeat on TV with HDMI.
- [x] **Fire TV Stick**, 2026-12-21, AFTSSS, API 28, 1080p, `goiandroid`/AudioTrack, `-tv -abi armeabi-v7a`, `b9b106d` baseline. User confirmed `examples/sound` finished cleanly, repeated regularly and responded to volume and Stop. In `examples/stream` the tone stayed smooth with zero reported short requests while holding Right on Frequency, adjusting Gain and muting. Exact output route not recorded. [Keyboard retest](editor-followups.md#android-prototype) used playback off. No application workaround removed.
- [ ] **TV stream timing.** `goiandroid` after `0058323`, API 36 ARM64 Android TV emulator, 1080p software rendering with host audio disabled. In `examples/stream` start playback, adjust Frequency and open the keyboard via D-pad. Observed three short requests at 1,579,381 submitted frames. Repeat with the keyboard open during playback on hardware.

- [x] The user reported that the post-v1.6.0 web examples worked in manual testing, including the chime and stream demos. Device and browser details were not recorded. Soundi integration and measured audio timing remain open.
- [x] **Browser submission.** Linux, `goiweb` + Web Audio, development checkout based on v1.6.0 (`e9b8ea2`). Run [the browser suite](web.md#checks). Muted Chromium scheduled the full 22,050-frame chime, repeated it, stopped the context and submitted nonzero stereo buffers. Headless Firefox also reported clip completion and stream progress. `go test -race ./sound` checks the queue and channel conversion without a device. Soundi was not run and no workaround was removed.
- [ ] **Browser output.** Try `examples/sound` and `examples/stream` on physical devices, including Safari and Android. Listen at low volume for clipped tails, gaps at loop boundaries and crackling under UI load. Check permission denial, switching tabs, sleep, interrupted output, gain changes and restart. Muted browser tests cannot establish audible quality or latency.

The [visual inspector](../examples/inspector/main.go) now exercises nonlinear sliders, two handles and numeric dragging without audio. Native X11 and SDL3 on Xvfb were exercised with both integer and decimal grips. Verify Soundi's actual frequency and duration mappings before removing its conversions. Hardware checks below remain open.

- [x] **macOS Audio Queue Services.** 2026-12-20, `d7e8c1b` plus this pass, macOS 27.0.1 arm64, `goicocoa`/purego and `gogpu`/goffi. Muted device tests passed on both bindings. `TestAudioQueueShortClips` checks restart, completion and callback deregistration with a one-frame unsigned 8-bit WAV and 1,765 stereo PCM frames ending in a one-frame tail. The purego `GOI_TEST_SOUND=1 GOI_SOUND_STRESS=1 CGO_ENABLED=0 go test -count=1 -v ./sound` run submitted 2,646,882 frames in 60 seconds, zero short requests, shutdown 6.49 ms. Soundi was not run and no workaround was removed.
- [ ] **Native audio devices.** Repeat muted device tests on Windows WinMM. Check output unplug, sleep and closing during an update on hardware. Verify audible clip tails and loop boundaries separately from queue completion.
- [ ] **Audible timing.** Use recorded loopback with timestamped clicks to compare submitted frames with output. Measure startup and edit-to-sound delay independently of PCM construction. Explore device-reported position and in-place seeking if practical. `PlayFromFrame` currently reopens output.
- [ ] **Soundi integration.** Run its tests and try Ambience → Rain, Rainy Campsite at 30 and 120 seconds, and a 55 Hz drone. Compare two independent clips with one stream and frame-aligned complementary gains. Measure dropouts, producer stalls, allocations, output levels, device opens and stop latency. Confirm the editor no longer needs WAV encoding for previews, full remixes on gain changes or wall-clock loop rotation before claiming any workaround removed. Keep synthesis, phase alignment and mixing in Soundi.
- [ ] **UI parity.** Check actual native pickers, final-extension overwrite prompts and cancellation, Wayland/macOS/Windows focus and keyboard repeat. Verify that typing Space in search, Escape inside a numeric modal and Ctrl/Cmd+Z in a draft leave transport and document history alone. Evaluate configurable slider mappings after further usage of the nonlinear example.

For each follow-up record the Goi revision, OS, window and audio backend, reproducer, result, related issue and application workaround removed or retained.

## Reproducers

- Round 9C: `go run ./examples/editor` includes a decimal gain field. Double-click the numeric text to select the entire draft, then type a replacement. `TestNumericAndPasswordSelection` checks integer and decimal selection without an audio device. Verify in Soundi before removing any application handling. No audio backend changes or hardware checks in this round.

```sh
go test ./sound
go test -bench 'Benchmark(GeneratedPreview|StreamBlocks)' -benchmem ./sound
GOI_TEST_SOUND=1 CGO_ENABLED=0 go test -count=1 -v ./sound
GOI_TEST_SOUND=1 GOI_SOUND_STRESS=1 go test -count=1 -run TestStreamDevice -v ./sound
go run ./examples/stream
go run ./examples/envelope
```

Linux validation used PipeWire's PulseAudio server. A muted 60-second run submitted 2,647,211 stereo frames with zero short queue reads after startup. This only tests the software path. Xvfb with native X11 and SDL3 exercised decimal entry, undo/redo, Escape, dragging and grouped undo; both streaming windows opened muted and closed. Soundi itself has not been run.
