# iOS support checklist

[Build and run](ios.md) · [Editor evidence](editor-followups.md#ios-prototype) · [Device roadmap](device-roadmap.md) · [Android comparison](android-todos.md)

## What works today

2026-12-22, `f9acb9d` plus simulator parity changes, `goiios` software, Xcode 27.3 (27C47), iPhone 18 Pro simulator, iOS 27.3 (24C64). No physical device tested. Record the revision, device, OS, example and result for each new check.

| Capability | Evidence | Still to check |
|---|---|---|
| [Accessibility](accessibility.md#ios-voiceover) | After `dfc7dca`, XCUITest found named controls, toggled High contrast, confirmed modal isolation and approved the export. Host probe exercised increment, activation and disabled actions. Simulator changed from Large to Extra Extra Large and back. | Spoken VoiceOver output and focus, real adjustable gestures and extreme sizes |
| Launcher icons | After `8f3cc38`, `-icon` with the same square PNG showed a white diamond on pink in the iPhone Home Screen and Android API 35 launcher. Verified signatures, compiled iPad metadata, Android adaptive resources and legacy densities. | iPad Home Screen, alternative Android launcher masks |
| Build, install and launch an existing Go main package | Both starter apps, Showcase and Tasks rendered. An external module with a local `replace` launched video and document probes. | Older supported runtimes, iPad |
| Gestures and redraws | User verified checkboxes and reset. XCUITest scrolled and pinched Showcase. `TestTouchInertiaAndCancellation` exercised coasting, reduced motion, canvas pinch and cancellation. The host probe canceled a tap. | Nested scroll boundaries, UIKit interruptions and Reduce Motion changes |
| Keyboard navigation | Added Tab, Shift-Tab, arrows, Escape, activation, forward delete and modified movement. The host probe checked Shift-Left and Option-Shift-Left. | Real key routing, repeat, external controllers |
| HTTPS | Android's `netcheck` showed `HTTPS: 200 OK` with verified TLS after switching to Showcase and back. | Offline failure, recovery and network changes |
| Files and sharing | Documents saved and reopened a UTF-8 draft. Open and Share dismissal preserved the draft. Verified timeout, two-file import, Unicode names, metadata, read limits and an 8 MiB round trip. | Third-party share completion, cloud providers and low storage |
| Video | Embedded clip under Goi controls. A muted external app selected track 2, sought to 13 s, showed WebVTT and advanced from 14.55 to 19.93 s across Home at 1.25× with background playback enabled. | Remote commands, streaming, interruptions, audible sync and long playback |
| PCM clips, streams and microphone | Audio Queue implementations; Sound, Stream and Meter built for the simulator. Device-free queue tests passed. | Opt-in silent native playback, microphone permissions and capture, route changes and background policy |
| Camera | AVFoundation adapter built; Webcam showed “no compatible camera found” on the simulator. | Actual frames, camera switching, orientation, permission retry and release |
| Basic editing | User verified typing, double-click word selection and scrolling inside a long text area in Text Counter. The host probe checked Unicode deletion. XCUITest exercised Return in multiline and single-line editors. | Emoji, software keyboard dismissal and switching fields |
| Selection handles | A temporary simulator host sent synthetic drags to both handles. `TestBridge/startertext` checked each fixed endpoint. | Manual dragging, long press, multiline and scrolled selections |
| Native edit menu and plain-text clipboard | User confirmed Copy and Paste. Simulator screenshots confirmed the selection and empty-field menus. A temporary host round-tripped Unicode through a private iOS pasteboard. The bridge probe checked failed Cut and deferred reads. | Exchange with a non-Goi app, permission denial, iOS 15 fallback |
| Safe areas, keyboard layout and scene lifecycle | XCUITest typed in portrait, rotated to landscape, went Home, resumed typing and returned to portrait without refocusing. The host probe checked selection retention and a 130-point viewport. | On-screen keyboard during rotation, lock/unlock, interruptions, iPad |
| Storage and worker redraw | Tasks showed “Tasks saved” and restored a submitted task after termination and relaunch. The unsent draft survived Home and cleared on relaunch. | Low storage, app upgrades, termination while saving |

## Next: finish everyday text editing

- [ ] **Clipboard interoperability.** Test `one été three` between Text Counter and a non-Goi app in both directions. Check read-only and password menus, hardware shortcuts and iOS paste permission denial.
- [ ] **Selection and keyboard checks.** Drag either handle across lines, scroll, rotate with the keyboard open, background and return. Verify the selection stays aligned and the caret remains visible. Check insertion-point movement and hardware keyboard shortcuts.
- [x] **Input methods.** UIKit marked text, cancellation, UTF-16 replacement and composed character deletion in the bounded preview. See [editing limits](ios.md#editing-and-clipboard).
- [ ] **Keyboard verification.** Check actual Japanese and Chinese candidate keyboards, autocorrection and hardware repeat.

## Next milestones

1. **Finish simulator parity with Android.** Follow up on the input, provider and media checks above. Check per-session background controls and app interruptions. Document simulator limitations separately from missing functionality.
2. **Simulator coverage.** Check iPad layouts and multitasking. Automate simulator builds and repeatable input checks in CI. Measure software frame pacing and memory before prioritizing Metal.
3. **Physical deployment deferred until parity.** Then add a device build, development signing and provisioning. Repeat editing, persistence, lifecycle and media checks on hardware.
4. **Distribution.** Add versions, privacy declarations, release signing and TestFlight validation.
