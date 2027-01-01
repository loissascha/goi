# Goi Hardware

Run fourteen manual checks under one app ID. Start with `go run ./examples/hardware` on desktop or use the mobile commands below. **Back** leaves the rating unchanged. **Pass** and **Fail** record your assessment and return to the list. Repeat any check to change its rating. Leave unavailable hardware untested.

After **Results saved**, close and reopen the app to check local persistence. **Share results** or **Export results** prepares a text report with the build revision when available, OS, architecture, active backend, renderer, current scale, estimated logical DPI (96 × scale) and ratings. It excludes drafts, file contents and captured data. No report is sent automatically. Record the build ID separately if VCS stamping is disabled. Saved ratings persist across upgrades; rerun checks before reporting a new build.

See the [physical iPhone results](../../docs/ios-todos.md#physical-iphone-results) for the nine passing checks and the fixes verified on iOS 26.3.

## Install

Run from the repository root. For [iOS development signing](../../docs/ios.md#physical-iphone-or-ipad), set `UDID` and `TEAM_ID` and use your own unique bundle identifier. Omit `-device` and `-team` for Simulator.

```sh
go run ./cmd/goi-ios -run -device "$UDID" -team "$TEAM_ID" \
  -id org.example.mygoihardware -name 'Goi Hardware' -background-playback \
  -camera 'Preview a selected camera without recording.' \
  -microphone 'Measure live microphone levels without saving audio.' ./examples/hardware
```

With the [Android toolchain](../../docs/android.md#setup):

```sh
go run ./cmd/goi-android -id org.example.mygoihardware -name 'Goi Hardware' \
  -camera -microphone -internet -background-playback -o Hardware.apk ./examples/hardware
adb install -r Hardware.apk
```

## Checks

| Screen | What to try |
|---|---|
| Touch & rotation | Drag the dot. Pinch inside the box to resize it and outside to zoom the page. Rotate, toggle fullscreen and scroll to 30 and back. Check that the border stays steady. |
| Text & clipboard | Try word selection, handles, native menus, emoji, keyboard rotation and Home. Use dummy text for the password field. The bottom copy is read-only. |
| Files & sharing | Save the sample, edit it and reopen the exported file. Try Cancel and Share. Open accepts UTF-8 text up to 64 KiB. |
| Network | Tap to request `https://example.com/`. Check verified TLS, an offline error and recovery. |
| Speaker & streaming | Start with low device volume. Test the chime and continuous tone separately. Enable background playback before starting to test Home, lock and system controls. |
| Microphone | Start listening, speak, check frame counts and stop. Try Home and restart. |
| Camera | Start preview. Check orientation and colors. Tap **Stop preview** and check that the app stays responsive. Try another lens or resolution. Check that the camera releases after Home. |
| Video | Load the embedded test clip. Try playback, seeking, volume, speed, captions, audio tracks and background audio. |
| Accessibility | Check VoiceOver on iOS, large text, contrast, slider adjustment, keyboard and controller navigation. |
| Pen & pointer | Compare the pressure dot, tilt flags and eraser with your tablet's capabilities. |
| Multiple displays | Drag the window between monitors of different scales and retest pointer alignment. |
| Storage | Write the probe. Restart or upgrade, then read the same probe. |
| Notifications | Compare the delivery status with what actually appears on the desktop. |
| WebView | Open the offline page, press its button and check for “Activated”. |

Camera and microphone access starts only on request. The app displays live frames and levels without recording. Leaving a test stops its media. To continue testing background audio, stay on the playback screen and go Home.
