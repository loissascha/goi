# iOS support checklist

[Build and run](ios.md) · [Editor evidence](editor-followups.md#ios-prototype) · [Device roadmap](device-roadmap.md) · [Android baseline](android-todos.md)

## Android comparison

Scope: the Android phone and tablet APIs through `8b1e920`. The iOS column describes implementation. The evidence below distinguishes simulator checks, host tests and outstanding hardware checks.

| Area | Android | iOS |
|---|---|---|
| [Goi Hardware](../examples/hardware/README.md) | Dual-ABI APK built and signature verified | [Physical iPhone results](#physical-iphone-results): 7 passed, 2 failed |
| Packaging | Debug APK, configurable minimum API, ARM64, x86-64 and optional ARMv7, physical installs | Signed simulator bundle, ARM64, iOS 15+; [development device build](ios.md#physical-iphone-or-ipad) with automatic signing and `devicectl` |
| App identity | ID, display name, square PNG, adaptive and legacy launcher images | ID, display name, same PNG, iPhone and iPad asset catalog; both default to the Goi G |
| Window | Single software surface, fullscreen, rotation, on-demand redraw | Single UIKit scene, same software loop, fullscreen, safe areas, keyboard avoidance, rotation and worker redraw |
| Gestures | Tap, hold, drag, scroll, inertia, cancellation and pinch | Shared touch implementation; Reduce Motion and Dynamic Type follow system changes |
| Navigation | Keyboard, D-pad, gamepad, Back and Android TV launcher | Keyboard, controller D-pad with repeat, select and back within the app; no tvOS target or system Back button |
| Editing | Fields, text areas, selection handles, edit actions, plain text, TV preview | Same core controls, UIKit edit menu, marked text and UTF-16 replacement; surrounding text limited to 16 KiB, excluding passwords |
| Fonts and accessibility | Single emoji fallback; TalkBack adapter outstanding | Core Text wide glyph and color emoji fallback, opt-in VoiceOver controls and modal isolation. Neither renderer shapes all joined emoji |
| App data | Private storage, saved tasks, session drafts | Same APIs, saved tasks restored across relaunch, in-memory drafts retained across Home |
| Documents | Android picker, multi-select, export, share by temporary URI | Files import, multi-select, export, share sheet with completion or cancellation; neither provides persistent provider handles |
| Network | Opt-in Internet permission, `-http-host` for development video | HTTPS without a manifest permission, scoped `-http-host` ATS exception, `-local-network` usage description |
| Sound | AudioTrack clips and streams, microphone input | Audio Queue clips, streams and default microphone; permission explanation required for recording |
| Camera | Camera2, front and rear verified on phone | AVFoundation capture adapter; simulator has no compatible camera |
| Video | Native layer, seek, speed, volume, audio tracks, subtitles, remote controls | AVPlayer layer with corresponding controls, captions, HTTP ranges and interruption handling |
| Background audio | Build and session opt-in, foreground service, system transport | Same opt-ins, audio session and Control Center commands; one media owner at a time |
| Beyond phone parity | Production signing, app bundles, GPU and Android CI outstanding | TestFlight, Metal and simulator CI are separate milestones |

## Physical iPhone results

2026-12-22, `011e7eb`, Goi Hardware, `goiios` software, iPhone 12 Pro Max, iOS 26.3. User-reported ratings for all nine screens. A pass records the overall rating; individual steps are listed only where reported.

| Test | Rating | Observations |
|---|---|---|
| Touch & rotation | Pass | “Pinch to resize it” suggested resizing the dot, but pinching zoomed the whole view. The white border around the dot area sometimes flickered, especially during scrolling. |
| Text & clipboard | Pass | No findings reported. |
| Files & sharing | Pass | No findings reported. |
| Network | Pass | No findings reported. |
| Speaker & streaming | Fail | No audible output. Video audio worked on the same phone. |
| Microphone | Pass | No findings reported. |
| Camera | Fail | Preview displayed correctly. Tapping **Stop preview** left the entire app unresponsive for a long delay before it returned to the list. |
| Video | Pass | Audio, subtitles, switching audio languages, seeking, background playback and increased speed worked. |
| Accessibility | Pass | No findings reported. |

### Retest after the first hardware run

Keep the original ratings above until the user verifies the changes. Repeat three screens:

`85ad64b`, iPhone 18 Pro Simulator, iOS 27.3: XCTest pinching outside the box zoomed the page. After scrolling the box to the center, the same gesture enlarged the dot while the displayed scale stayed at 1.00. The muted playback probe verified concurrent foreground playback, category restoration and background commands. Simulator checks cannot confirm audible speaker output or physical camera release.

- **Speaker & streaming:** play the chime and continuous tone separately at low device volume. Both now request the playback category in the foreground. Check Silent mode and background playback separately.
- **Camera:** stop a live preview and immediately start another lens. Check that the UI remains responsive and that the camera indicator clears after the final stop.
- **Touch & rotation:** pinch inside the box to resize the dot, outside to zoom the page. Scroll slowly past the bottom edge of the box and check for flicker.

## What works today

2026-12-22, `goiios` software, Xcode 27.3 (27C47). The physical device check used an iPhone 12 Pro Max running iOS 26.3. Other iPhone checks used the iPhone 18 Pro simulator, iOS 27.3 (24C64), unless otherwise stated.

| Capability | Evidence | Still to check |
|---|---|---|
| Physical device builder | `8284e5b`, Xcode 27.3: a Personal Team signed Checklist for iPhone 12 Pro Max, iOS 26.3. Verified signature, matching application identifiers, device inclusion and installation. After developer trust, the user opened Checklist and checked boxes. `devicectl device process launch` also succeeded. | App updates and data retention |
| [Accessibility](accessibility.md#ios-voiceover) | After `dfc7dca`, XCUITest found named controls, toggled High contrast, confirmed modal isolation and approved the export. Host probe exercised increment, activation and disabled actions. Simulator changed from Large to Extra Extra Large and back. | Spoken VoiceOver output and focus, real adjustable gestures and extreme sizes |
| Launcher icons | After `8f3cc38`, `-icon` with the same square PNG showed a white diamond on pink in the iPhone Home Screen and Android API 35 launcher. Verified signatures, compiled iPad metadata, Android adaptive resources and legacy densities. | iPad Home Screen, alternative Android launcher masks |
| Build, install and launch an existing Go main package | Both starter apps, Showcase and Tasks rendered. An external module with a local `replace` launched video and document probes. Accessibility also rendered on the iPad Pro 11-inch M5 simulator. | Older supported runtimes, iPad multitasking |
| Gestures and redraws | User verified checkboxes and reset. XCUITest scrolled and pinched Showcase. `TestTouchInertiaAndCancellation` exercised coasting, reduced motion, canvas pinch and cancellation. The host probe canceled a tap. | Nested scroll boundaries, UIKit interruptions and Reduce Motion changes |
| Keyboard and controller navigation | Added Tab, Shift-Tab, arrows, Escape, activation, forward delete and modified movement. The host probe checked Shift-Left, Option-Shift-Left and controller focus, enter and back. Remote Check built. | Physical key routing, repeat, external controllers |
| Network | Android's `netcheck` showed `HTTPS: 200 OK` with verified TLS after switching to Showcase and back. The same HTTP client recovered from a refused loopback connection with 204 on retry. Verified a single ATS exception in the signed plist. | Wi-Fi, cellular, LAN permission and real connectivity changes |
| Files and sharing | Documents saved and reopened a UTF-8 draft. Open and Share dismissal preserved the draft. Verified timeout, two-file import, Unicode names, metadata, read limits and an 8 MiB round trip. | Third-party share completion, cloud providers and low storage |
| Video | Embedded clip under Goi controls. A muted external app selected track 2, sought to 13 s, showed WebVTT and advanced from 14.68 to 20.43 s across Home at 1.25× with background playback enabled. Loopback HTTP preserved an encoded query, requested bytes 0–1 and 0–401906 and returned paused at 15 s without background opt-in. | Control Center, LAN streaming, actual interruptions, audible sync and long playback |
| PCM clips, streams and microphone | Sound, Stream and Meter built. Device-free queues and [silent simulator playback](audio-followups.md#next-validation) passed, including pause/resume, Stop, rejecting stale commands and a synthetic interruption. | Microphone permissions and capture, Control Center, route changes, lock and audible playback |
| Camera | AVFoundation adapter built; Webcam showed “no compatible camera found” on the simulator. | Actual frames, camera switching, orientation, permission retry and release |
| Basic editing | User verified typing, double-click word selection and scrolling inside a long text area in Text Counter. The host probe checked Unicode deletion. XCUITest exercised Return in multiline and single-line editors. | Emoji, software keyboard dismissal and switching fields |
| Selection handles | A temporary simulator host sent synthetic drags to both handles. `TestBridge/startertext` checked each fixed endpoint. | Manual dragging, long press, multiline and scrolled selections |
| Native edit menu and plain-text clipboard | User confirmed Copy and Paste. Simulator screenshots confirmed the selection and empty-field menus. A temporary host round-tripped Unicode through a private iOS pasteboard. The bridge probe checked failed Cut and deferred reads. | Exchange with a non-Goi app, permission denial, iOS 15 fallback |
| Safe areas, keyboard layout and scene lifecycle | XCUITest typed in portrait, rotated to landscape, went Home, resumed typing and returned to portrait without refocusing. The host probe checked selection retention and a 130-point viewport. | On-screen keyboard during rotation, lock/unlock, interruptions, iPad |
| Storage and worker redraw | Tasks showed “Tasks saved” and restored a submitted task after termination and relaunch. The unsent draft survived Home and cleared on relaunch. | Low storage, app upgrades, termination while saving |

## Manual editing checks

- [ ] **Clipboard interoperability.** Test `one été three` between Text Counter and a non-Goi app in both directions. Check read-only and password menus, hardware shortcuts and iOS paste permission denial.
- [ ] **Selection and keyboard checks.** Drag either handle across lines, scroll, rotate with the keyboard open, background and return. Verify the selection stays aligned and the caret remains visible. Check insertion-point movement and hardware keyboard shortcuts.
- [x] **Input methods.** UIKit marked text, cancellation, UTF-16 replacement and composed character deletion in the bounded preview. See [editing limits](ios.md#editing-and-clipboard).
- [ ] **Keyboard verification.** Check actual Japanese and Chinese candidate keyboards, autocorrection and hardware repeat.

## Next milestones

1. **Manual simulator review.** Follow up on input, provider, accessibility and media checks above. Record any differences from Android before moving to hardware.
2. **Future automation and performance.** Automate simulator builds and repeatable input checks in CI. Measure software frame pacing and memory before prioritizing Metal.
3. **Physical deployment.** First launch and checkbox taps passed. See the [nine hardware ratings](#physical-iphone-results). App updates and data retention still need separate checks.
4. **Distribution.** Add versions, privacy declarations, release signing and TestFlight validation.
