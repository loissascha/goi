# Goi Hardware

Run nine manual checks under one app ID. The same Go package runs on iOS and Android. Choose a test and follow the instructions at the top. **Back** leaves the rating unchanged. **Pass** and **Fail** record your assessment and return to the list. Repeat any check to change its rating.

After **Results saved**, close and reopen the app to check local persistence. **Share results** prepares a text report with the backend, OS, architecture and ratings. It excludes drafts, file contents and captured data. No report is sent automatically.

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
| Touch & rotation | Drag and pinch the dot, rotate, toggle fullscreen, scroll to 30 and back. |
| Text & clipboard | Try word selection, handles, native menus, emoji, keyboard rotation and Home. Use dummy text for the password field. The bottom copy is read-only. |
| Files & sharing | Save the sample, edit it and reopen the exported file. Try Cancel and Share. Open accepts UTF-8 text up to 64 KiB. |
| Network | Tap to request `https://example.com/`. Check verified TLS, an offline error and recovery. |
| Speaker & streaming | Start with low device volume. Test the chime and continuous tone separately. Enable background playback before starting to test Home, lock and system controls. |
| Microphone | Start listening, speak, check frame counts and stop. Try Home and restart. |
| Camera | Start preview. Check orientation and colors. Stop and change lens or resolution. Check that the camera releases after Home. |
| Video | Load the embedded test clip. Try playback, seeking, volume, speed, captions, audio tracks and background audio. |
| Accessibility | Check VoiceOver on iOS, large text, contrast, slider adjustment, keyboard and controller navigation. |

Camera and microphone access starts only on request. The app displays live frames and levels without recording. Leaving a test stops its media. To continue testing background audio, stay on the playback screen and go Home.
