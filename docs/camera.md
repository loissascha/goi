# Webcam capture

The optional `github.com/loissascha/goi/camera` package returns video frames as `*image.NRGBA`. It works independently of Goi windows and audio. The [example](../examples/webcam/main.go) displays a local preview without opening a microphone, recording or transmitting frames.

## Try the preview

- **Linux:** `go run ./examples/webcam`. Select a device and resolution, then click **Start preview**. Use **Stop preview** or Escape to release the device. Refresh after connecting or removing a camera.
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

Run blocking operations on a worker. In a browser call `Open` from a user action and move `Read` and the deferred `Close` to the worker. Permission denial can arrive through `Read`. Closing while a permission prompt is pending stops any stream granted later.

- `camera.Devices()` lists compatible inputs without starting capture. Device IDs can change. `Sizes` contains advertised discrete sizes when available.
- Empty `DeviceID` selects the first compatible Linux device or the browser default. Omitting both dimensions requests 640 × 480. Width and height must each be at most 8192, with at most 16,777,216 pixels overall.
- Use one reader. `Read(ctx, previous)` may reuse the previous frame's storage. Only pass frames that are no longer in use. Canceling a read leaves the stream open. `Close` interrupts a pending read and is safe to repeat.
- For live preview, hand off completed frames to the UI goroutine. Update `goi.DynamicImage` before drawing, and recreate it when dimensions change. The example keeps only the latest pending frame.

## Platform coverage and checks

| Platform | Implementation | Validation |
|---|---|---|
| Linux (amd64, arm64, 386, arm, riscv64) | Single-plane V4L2 streaming with mapped buffers; MJPEG, JPEG and YUYV. No cgo required. | User confirmed live preview on Linux on 2026-12-20. Device and format unspecified. Device-free conversion, ABI, cancellation and disconnect checks passed. |
| Browser | `getUserMedia`, `requestVideoFrameCallback` and 2D canvas readback. | Chromium simulated camera: changing preview pixels, stop, reopen, late grant and rejection. Real cameras and other browsers outstanding. |
| Windows, macOS, Android and other targets | `camera.ErrUnsupported` | Native adapters pending. |

Run `go test -race ./camera` without hardware. For the [Playwright checks](web.md#checks), use `node scripts/check-web.cjs --webcam` with full Chromium and its simulated camera. Add `--microphone` to check both inputs separately.

For an **opt-in physical Linux test**, replace the device ID below with one from the preview. It captures ten frames twice, reopening between runs, and saves nothing.

```sh
GOI_TEST_CAMERA=/dev/video0 CGO_ENABLED=0 go test -count=1 -v -run '^TestCameraDevice$' ./camera
```

Check color and orientation at multiple resolutions, stop/restart, unplug during preview and release on window close. YUYV conversion currently assumes limited-range BT.601. Browser background tabs may suspend video delivery. Frame rate control, camera controls, recording and video file playback are outside this first implementation.
