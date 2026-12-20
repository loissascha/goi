//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"fmt"
	"image"
	"os"
	"runtime"
	"testing"
)

// Keep the Objective-C resources on one thread and outside the timed loop.
func benchmarkSession(b *testing.B) func() {
	b.Helper()
	if err := loadAppKit(); err != nil {
		b.Fatal(err)
	}
	runtime.LockOSThread()
	drain := pool()
	return func() { drain(); runtime.UnlockOSThread() }
}

// Measures only the copy to AppKit storage, not layout, rasterization or
// the cost of the system compositor updating the display.
func BenchmarkCocoaPixelUpload(b *testing.B) {
	if os.Getenv("GOI_TEST_COCOA") != "1" {
		b.Skip("set GOI_TEST_COCOA=1")
	}
	for _, height := range []int{1080, 2160} {
		for _, partial := range []bool{false, true} {
			width := height * 16 / 9
			dirty := image.Rect(0, 0, width, height)
			mode := "full"
			if partial {
				mode = "small"
				dirty = image.Rect(50, 90, 306, 154)
			}
			b.Run(fmt.Sprintf("%s/%dp", mode, height), func(b *testing.B) {
				defer benchmarkSession(b)()
				src := image.NewRGBA(image.Rect(0, 0, width, height))
				img, rep := bitmap(src, point{float64(width), float64(height)})
				if img == 0 {
					b.Fatal("could not create bitmap")
				}
				defer msg(img, "release")
				b.ReportAllocs()
				b.SetBytes(int64(dirty.Dx() * dirty.Dy() * 4))
				for b.Loop() {
					if !copyPixels(rep, src, dirty) {
						b.Fatal("bitmap data unavailable")
					}
				}
			})
		}
	}
}

// Isolate CPU upload cost with no GPU readers. An empty update replaces
// the whole texture, as on first use or while a prior frame is in flight.
func BenchmarkMetalAtlasUpload(b *testing.B) {
	if os.Getenv("GOI_TEST_METAL") != "1" {
		b.Skip("set GOI_TEST_METAL=1")
	}
	for _, update := range []image.Rectangle{{}, image.Rect(33, 1046, 34, 1047), image.Rect(0, 1024, 480, 1344)} {
		name := "full"
		if !update.Empty() {
			name = fmt.Sprintf("%dx%d", update.Dx(), update.Dy())
		}
		b.Run(name, func(b *testing.B) {
			defer benchmarkSession(b)()
			m, err := newMetal()
			if err != nil {
				b.Fatal(err)
			}
			defer m.Close()
			src := image.NewRGBA(image.Rect(0, 0, 1024, 1536))
			if err := m.uploadAtlas(src, image.Rectangle{}); err != nil {
				b.Fatal(err)
			}
			for b.Loop() {
				drain := pool()
				err := m.uploadAtlas(src, update)
				drain()
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// Measure an offscreen clear and two clipped draws, including the wait for
// completion. Display pacing, shader compilation and GPU readback are excluded.
func BenchmarkMetalPass(b *testing.B) {
	if os.Getenv("GOI_TEST_METAL") != "1" {
		b.Skip("set GOI_TEST_METAL=1")
	}
	for _, height := range []int{1080, 2160} {
		b.Run(fmt.Sprintf("%dp", height), func(b *testing.B) {
			defer benchmarkSession(b)()
			m, err := newMetal()
			if err != nil {
				b.Fatal(err)
			}
			defer m.Close()
			f := metalFixture()
			f.Size = image.Pt(height*16/9, height)
			desc := msg(class("MTLTextureDescriptor"), "texture2DDescriptorWithPixelFormat:width:height:mipmapped:", bgra8, f.Size.X, f.Size.Y, false)
			msg(desc, "setUsage:", 4)
			texture := msg(m.device, "newTextureWithDescriptor:", desc)
			if texture == 0 {
				b.Fatal("cannot allocate render target")
			}
			defer msg(texture, "release")
			if err := m.uploadAtlas(f.Atlas, image.Rectangle{}); err != nil {
				b.Fatal(err)
			}
			f.Atlas = nil
			b.ReportAllocs()
			for b.Loop() {
				drain := pool()
				cmd, err := m.encode(f, texture)
				if err != nil {
					drain()
					b.Fatal(err)
				}
				msg(cmd, "commit")
				msg(cmd, "waitUntilCompleted")
				if failure := msg(cmd, "error"); failure != 0 {
					message := text(msg(failure, "localizedDescription"))
					drain()
					b.Fatal(message)
				}
				drain()
			}
		})
	}
}
