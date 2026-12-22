# Webcam capture

On Win32 the reader refreshes RGB32 geometry when Media Foundation reports a format change and crops to the visible aperture. With `GOI_TEST_WIN32=1`, `go test -count=1 ./camera` exercised the asynchronous callback on a local MP4, including orientation and a 640×360 picture in 640×368 storage. The Windows 10 VM had no webcam. Device negotiation, permission denial and unplug still need hardware checks.

The optional `github.com/loissascha/goi/camera` package returns video frames as `*image.NRGBA`. It works independently of Goi windows and audio. The [example](../examples/webcam/main.go) displays a local preview without opening a microphone, recording or transmitting frames.

## Try the preview

- **iOS:** follow the [physical device setup](ios.md#physical-iphone-or-ipad) with `./examples/webcam` and add `-camera "Show a live camera preview."` before the package path. Test capture on a real device.
- **Linux:** `go run ./examples/webcam`. Select a device and resolution, then click **Start preview**. Use **Stop preview** or Escape to release the device. Refresh after connecting or removing a camera.
- **Windows:** `go run ./examples/webcam`. Enable camera access for desktop apps in Windows privacy settings. Windows N editions may need the Media Feature Pack. The example offers common sizes and the reader selects the closest native resolution when opening the device.
- **macOS:** `go run ./cmd/goi-bundle -name CameraPreview -id io.goi.preview -camera "Show a live camera preview." ./examples/webcam`, then `open dist/CameraPreview.app`. The [bundler](macos-packaging.md) sets `NSCameraUsageDescription` and `com.apple.security.device.camera`. Use a bundle with a usage description for capture.
- **Android:** `go run ./cmd/goi-android -camera -id io.goi.preview -name CameraPreview -o dist/preview.apk ./examples/webcam`. [Install the debug APK](android.md) and tap **Start preview** to request permission. The optional flag enables the Camera2 bridge and declares `CAMERA` without microphone access. One camera can be active. Pausing releases it; tap **Start preview** again after returning. Frames rotate with the display, so width and height may swap.
- **Browser:** `go run ./cmd/goi-web -serve ./examples/webcam`. Open the localhost URL or use HTTPS. Choose **Browser default** if device names are hidden. Allow camera access, then stop and refresh to see any newly exposed devices.

The displayed frame size is the negotiated size. The fps counter measures frames displayed by the app. A slow UI can skip frames.

## Capture one frame

```go
func snapshot(ctx context.Context, id string) (*image.NRGBA, error) {
    stream, err := camera.Open(camera.Options{DeviceID: id, Width: 1280, Height: 720})
    if err != nil { return nil, err }
    defer stream.Close()
    return stream.Read(ctx, nil)
}
```

Run blocking operations on a worker. In a browser call `Open` from a user action and move `Read` and the deferred `Close` to the worker. Check both setup and read errors. Windows, macOS and Android use a single pending frame and report setup failures through `Read`. A read on those platforms times out after 30 seconds without a frame, including time spent waiting for permission.

- `camera.Devices()` lists compatible inputs without starting capture. Device IDs can change. `Sizes` contains advertised discrete sizes when available.
- Empty `DeviceID` selects the first compatible Linux device or the browser default. Omitting both dimensions requests 640 × 480. Width and height must each be at most 8192, with at most 16,777,216 pixels overall.
- Use one reader. `Read(ctx, previous)` transfers the previous frame back to the stream for reuse. After the call use only the returned frame. Canceling a read leaves the stream open. `Close` interrupts a pending read and is safe to repeat.
- For live preview, hand off completed frames to the UI goroutine. Update `goi.DynamicImage` before drawing, and recreate it when dimensions change. The example keeps only the latest pending frame.

## Platform coverage and checks

| Platform | Implementation | Validation |
|---|---|---|
| Linux (amd64, arm64, 386, arm, riscv64) | Single-plane V4L2 streaming with mapped buffers; MJPEG, JPEG and YUYV. No cgo required. | User confirmed live preview on Linux on 2026-12-20. Device and format unspecified. Device-free conversion, ABI, cancellation and disconnect checks passed. |
| Browser | `getUserMedia`, `requestVideoFrameCallback` and 2D canvas readback. | Safari 27.0.1 on MacBook passed live preview. Chromium simulated camera: changing preview pixels, stop, reopen, late grant and rejection. |
| Windows | Media Foundation asynchronous source reader with RGB32 conversion. | Windows 10 Pro 19045 amd64 VM after `3dbd661`: synthetic COM callback and conversion passed; `camera.Devices()` returned zero cameras without error. Physical capture, negotiation, unplug and restart outstanding. |
| macOS | AVFoundation video output with Core Video BGRA buffers. | Signed purego bundle passed on MacBook. |
| Android | Camera2 with `YUV_420_888`, using the Goi Activity and cgo. | Both APK ABIs built. Front and rear previews passed on a Pixel 9 Pro XL and an Android 17 x86_64 emulator. |
| iOS | AVFoundation with cgo and a [camera usage description](ios.md#files-network-and-media). The UIKit host forwards orientation changes. Backgrounding stops the session. Close detaches the Go feed immediately; native teardown runs on a serial queue before subsequent starts. | [Goi Hardware](ios-todos.md#physical-iphone-results), iPhone 12 Pro Max, iOS 26.3: live preview passed. The user confirmed that `85ad64b` resolved the freeze on **Stop preview**. Per-lens orientation and permission recovery need separate coverage. |
| Other targets, including Android without cgo | `camera.ErrUnsupported` | No capture adapter. |

**MacBook manual pass**, `f31dc50`, macOS 27.0.1, 2026-12-21. The user ran the preview above in an ad hoc signed Cocoa bundle and Safari 27.0.1 on localhost. Both prompted for access, showed upright live motion with normal colors, restarted at a second resolution setting and released the camera on stop and close. Safari resumed after a five-second tab switch and restarted after refreshing cameras. Requested settings included 640×480 and 1280×720; negotiated sizes and fps were not recorded.

**Pixel 9 Pro XL manual pass**, checkout after `7c60145`, Android 17 ARM64, 2026-12-21. User ran `examples/webcam` with `-camera`, denied once, retried and granted access. Rear and front previews showed live motion, normal colors and correct orientation at different resolution settings. Preview stayed upright and live through landscape and portrait rotation. Stop, Home and screen lock released the camera; manual restart worked after both interruptions. Negotiated sizes and fps were not recorded.

Run `go test -race ./camera` without hardware. For the [Playwright checks](web.md#checks), use `node scripts/check-web.cjs --webcam` with full Chromium and its simulated camera. Add `--microphone` to check both inputs separately.

For an **opt-in physical Linux test**, replace the device ID below with one from the preview. It captures ten frames twice, reopening between runs, and saves nothing.

```sh
GOI_TEST_CAMERA=/dev/video0 CGO_ENABLED=0 go test -count=1 -v -run '^TestCameraDevice$' ./camera
```

Check color and orientation at multiple resolutions, stop/restart, unplug during preview and release on window close. YUYV and Android YUV conversion currently assume limited-range BT.601. Browser background tabs may suspend video delivery. Frame rate control, camera controls, recording and video file playback are outside this first implementation.
