//go:build ((windows && amd64) || (linux && !android)) && !gogpu && !sdl3

package video

import (
	"context"
	"errors"
	"image"
	"io"
	"os"
	"runtime"
	"testing"
	"time"
)

func TestWindowsFrames(t *testing.T) {
	if runtime.GOOS != "windows" || os.Getenv("GOI_TEST_WIN32") != "1" {
		t.Skip("requires Media Foundation")
	}
	checkFrames(t)
}

func TestLinuxFrames(t *testing.T) {
	if runtime.GOOS != "linux" || os.Getenv("GOI_TEST_VIDEO") != "1" {
		t.Skip("requires FFmpeg and ffprobe")
	}
	checkFrames(t)
}

func checkFrames(t *testing.T) {
	p, err := Open("../examples/video/check.mp4")
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	p.Seek(4 * time.Second)
	for _, ms := range []int{0, 1000, 1051, 18742, 5000, 29900} {
		size, want := image.Pt(160, 100), image.Pt(160, 90)
		if ms == 0 {
			size, want = image.Point{}, image.Pt(640, 360)
		}
		at := time.Duration(ms) * time.Millisecond
		f, err := p.FrameAt(t.Context(), at, size)
		if err != nil {
			t.Fatal(at, err)
		}
		pixel := f.Image.NRGBAAt(want.X/20, want.Y/12)
		t.Log(at, f.Position, f.Image.Bounds(), pixel)
		if f.Position < at-time.Microsecond || f.Position-at > 42*time.Millisecond || f.Image.Rect.Size() != want {
			t.Error("incorrect presentation time or bounds")
		}
		if ms%1000 == 0 && min(pixel.R, pixel.G, pixel.B) < 220 || ms%1000 != 0 && max(pixel.R, pixel.G, pixel.B) > 40 {
			t.Error("wrong flash frame")
		}
	}
	if p.State().Position != 4*time.Second {
		t.Fatal("extraction moved playback")
	}
	if _, err := p.FrameAt(t.Context(), 31*time.Second, image.Point{}); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := p.FrameAt(ctx, 0, image.Point{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
