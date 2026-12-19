# Soundi follow-ups

Soundi reported against v1.1.1 (`4768e1c`), Linux/X11. Work started from `f27710e`. See [playback](sound.md), [numeric editing](widgets/float-field.md) and [the envelope example](../examples/envelope/main.go). The sound package is independent of window backend and renderer.

## Next validation

- [x] The user reported that the post-v1.6.0 web examples worked in manual testing, including the chime and stream demos. Device and browser details were not recorded. Soundi integration and measured audio timing remain open.
- [x] **Browser submission.** Linux, `goiweb` + Web Audio, development checkout based on v1.6.0 (`e9b8ea2`). Run [the browser suite](web.md#checks). Muted Chromium scheduled the full 22,050-frame chime, repeated it, stopped the context and submitted nonzero stereo buffers. Headless Firefox also reported clip completion and stream progress. `go test -race ./sound` checks the queue and channel conversion without a device. Soundi was not run and no workaround was removed.
- [ ] **Browser output.** Try `examples/sound` and `examples/stream` on physical devices, including Safari and Android. Listen at low volume for clipped tails, gaps at loop boundaries and crackling under UI load. Check permission denial, switching tabs, sleep, interrupted output, gain changes and restart. Muted browser tests cannot establish audible quality or latency.

The [visual inspector](../examples/inspector/main.go) now exercises nonlinear sliders, two handles and numeric dragging without audio. Native X11 and SDL3 on Xvfb were exercised with both integer and decimal grips. Verify Soundi's actual frequency and duration mappings before removing its conversions. Hardware checks below remain open.

- [ ] **Native audio devices.** Run the muted device tests on Windows WinMM and macOS Audio Queue Services, including both Darwin FFI bindings. Only cross-builds have been checked here. Test tiny clips, 8-bit WAV, stereo restart, loop boundaries, queue end, output unplug and closing during an update. Verify that clip tails play fully, canceled writers exit and queues release their resources. Keep existing no-cgo build coverage.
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
