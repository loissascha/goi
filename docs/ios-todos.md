# iOS support checklist

[Build and run](ios.md) · [Editor evidence](editor-followups.md#ios-prototype) · [Device roadmap](device-roadmap.md) · [Android comparison](android-todos.md)

## What works today

2026-12-22, `3f5f59c` plus focus and caret fixes, `goiios` software, Xcode 27.3 (27C47), iPhone 18 Pro simulator, iOS 27.3 (24C64). No physical device tested. Record the revision, device, OS, example and result for each new check.

| Capability | Evidence | Still to check |
|---|---|---|
| Build, install and launch an existing Go main package | Both starter apps, Showcase and Tasks rendered in simulator screenshots. `simctl appinfo` confirmed the Tasks display name. | External Go module, older supported runtimes, iPad |
| Taps and redraws | User verified checkboxes and reset in Checklist. The host probe checked progress pixels and an unchanged frame. | Scrolling, inertia, pinch, cancellation and worker wakes on iOS |
| Basic editing | User verified typing, double-click word selection and scrolling inside a long text area in Text Counter. The host probe checked Unicode deletion. XCUITest exercised Return in multiline and single-line editors. | Emoji, software keyboard dismissal and switching fields |
| Selection handles | A temporary simulator host sent synthetic drags to both handles. `TestBridge/startertext` checked each fixed endpoint. | Manual dragging, long press, multiline and scrolled selections |
| Native edit menu and plain-text clipboard | User confirmed Copy and Paste. Simulator screenshots confirmed the selection and empty-field menus. A temporary host round-tripped Unicode through a private iOS pasteboard. The bridge probe checked failed Cut and deferred reads. | Exchange with a non-Goi app, permission denial, iOS 15 fallback |
| Safe areas, keyboard layout and scene lifecycle | XCUITest typed in portrait, rotated to landscape, went Home, resumed typing and returned to portrait without refocusing. The host probe checked selection retention and a 130-point viewport. | On-screen keyboard during rotation, lock/unlock, interruptions, iPad |
| Storage and worker redraw | Tasks showed “Tasks saved” and restored a submitted task after termination and relaunch. The unsent draft survived Home and cleared on relaunch. | Low storage, app upgrades, termination while saving |

## Next: finish everyday text editing

- [ ] **Clipboard interoperability.** Test `one été three` between Text Counter and a non-Goi app in both directions. Check read-only and password menus, hardware shortcuts and iOS paste permission denial.
- [ ] **Selection and keyboard checks.** Drag either handle across lines, scroll, rotate with the keyboard open, background and return. Verify the selection stays aligned and the caret remains visible. Check insertion-point movement and hardware keyboard shortcuts.
- [ ] **Input methods.** Add marked text and composition. Test Japanese or Chinese input, autocorrection, compound emoji and deletion.

## Next milestones

1. **Verify app behavior.** Exercise pinch, inertia, cancellation and nested scrolling in Canvas and Showcase. Check HTTPS, offline errors and reconnects.
2. **Run on an iPhone.** Add a device build, development signing and provisioning. Repeat editing, persistence and lifecycle checks on hardware. Check iPad layouts and multitasking separately.
3. **Platform services and accessibility.** Add Files open/save, sharing, VoiceOver semantics and system text sizing. Check cancellation, permission denial and cloud providers.
4. **Media and rendering.** Add optional audio output, microphone, camera and video. Test real audio routes, interruptions, camera permissions and playback recovery on hardware. Measure software frame pacing, memory and battery use before prioritizing Metal.
5. **Distribution and automation.** Add icons, versions, privacy declarations, release signing and TestFlight validation. Automate simulator builds and repeatable input checks in CI.
