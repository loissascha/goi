# Android support TODOs

[Development guide](android.md) · [Device checks](android.md#device-checks) · [Device and TV roadmap](device-roadmap.md) · [Distribution checklist](android-release.md)

**Baseline: [v1.11.0](releases/v1.11.0.md).** The experimental `goiandroid` backend supports a single window with [software or GLES rendering](android.md#rendering), touch and D-pad input, basic text editing, plain-text clipboard, app-private storage, document pickers, sharing and optional media playback and capture. The builder produces signed debug APKs for ARM64 and x86_64 by default, with 32-bit ARM available through `-abi armeabi-v7a`.

## App development

- [x] **Configurable minimum SDK.** [The emulator check](android.md#minimum-android-version) launched Tasks with the default API 24 minimum on API 24 and 37 x86_64. API 24 rejected the `-min-sdk 30` update with `INSTALL_FAILED_OLDER_SDK`; API 37 installed and launched it. Both builds targeted API 35.
- [x] **Internet permission (after v1.8.0).** Add opt-in [`-internet`](android.md#internet-access) and preserve the permission-free default. On an Android 37.1 x86_64 emulator the network check returned `HTTPS: 200 OK` with verified TLS, including from a separate module pinned to v1.8.0. The control build without the flag failed DNS lookup.
- [ ] **Network reliability on hardware.** Try the [network check](android.md#test-a-connection) on Wi-Fi and mobile data. Disable connectivity, verify a useful error and retry after reconnecting. Check an existing app's API calls after backgrounding and resuming.
- [x] **Documents and sharing.** [Open, Save as and Share](android.md#open-save-and-share-documents) passed on an Android 17 emulator with Downloads, multiple selection, cancellation, an 8 MiB project and a separate receiver. [Test details](editor-followups.md#android-prototype).
- [ ] **Provider coverage.** Test physical devices, cloud providers, offline errors, revoked access, picker recreation and low storage. Explore persistent URI grants for reopening and saving in place, and folder selection.
- [x] **Routing on the emulator.** [Custom links and Back](editor-followups.md#routing) passed on an x86_64 phone emulator with `-tv -scheme goiroutes`. Check physical TV remotes separately.
- [ ] **Lifecycle and navigation.** Handle predictive Back, close requests, activity recreation and process death. Verify recovery of saved work after rotation, backgrounding and low-memory termination.
- [ ] **Text and accessibility.** Support full IME composition, combined emoji sequences and TalkBack semantics. Verify focus traversal, text scaling, hardware keyboards and the [remaining editor checks](editor-followups.md#android-prototype).

## Rendering and audio

- [x] **OpenGL ES 3 with software fallback.** Android API 37 x86_64 emulator: `auto` selected GLES via SwiftShader, displayed bilinear images and kept the button count after rotation. `TestMobileGraphics` and `TestMobileReadback` simulate unavailable devices and readback failure.
- [ ] **GPU hardware validation.** Compare scrolling, large images, text clarity, video overlays, frame pacing, memory and battery use on physical devices. Test surface recreation and graphics context loss.
- [x] **Audio output.** Optional `goi/sound` uses [AudioTrack](sound.md#android-playback) for clips and streams. Android 15 ARM64 emulator: muted playback, overlapping clips, Home and restart passed. [Pixel 9 Pro XL, Android 17](audio-followups.md#next-validation): Bluetooth headphone playback, looping, gain, streaming, Home, screen lock and restart passed.
- [x] **Phone capture.** Pixel 9 Pro XL, Android 17: [microphone](audio-followups.md#microphone-validation) and [front and rear cameras](camera.md#platform-coverage-and-checks) passed permission retry, release and restart checks.
- [x] **Optional background playback.** `-background-playback` plus a per-session opt-in for [clips and streams](sound.md#background-playback) or [video audio](video.md#background-playback). Home, system controls and Stop checked on Fire TV.
- [ ] **[Background hardware and recording](device-roadmap.md#optional-background-audio).** Verify playback on a locked phone. Background microphone capture still needs a separate opt-in and service.
- [ ] **Audio hardware.** Check competing apps, wired/Bluetooth disconnects and route changes. Measure latency and listen for glitches on hardware; keep [device-free and muted tests](audio-followups.md) separate.
- [ ] **Larger screens.** Test split-screen resizing, tablets, foldables, cutouts, stylus and multi-touch. Evaluate multiple activities for applications that currently use desktop tool windows.

## Shipping and automation

- [x] **Launcher icons.** `goi-android -icon` and `goi-ios -icon` accept the same square PNG. Verified a white diamond on pink in the API 35 emulator launcher and the iOS 27.3 simulator Home Screen. The APK includes adaptive and legacy artwork. See [launcher icon](android.md#launcher-icon).

- [x] **Release packaging.** Signed APKs and AABs, version flags and a non-debuggable manifest. On an API 37 x86_64 emulator with 16 KB pages, Tasks retained a saved checkbox across an update from release APK version 1 to bundletool splits version 2 signed with the same disposable key. Verified Back, signing, ELF and split APK alignment.
- [ ] **Google Play.** Verify Play signing, delivery and updates via an internal test track on phone and TV. Follow the [release checklist](android-release.md).
- [ ] **Android CI.** Build both default ABIs and opt-in `armeabi-v7a` from a clean application module. Inspect permissions, signing and alignment. Exercise launch, touch, rotation, text editing, clipboard and persistence on an emulator. Keep live Internet checks opt-in.
