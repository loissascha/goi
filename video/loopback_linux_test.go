//go:build !android && !sdl3 && !gogpu

package video

import (
	"context"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/loissascha/goi/internal/backend"
	"github.com/loissascha/goi/sound"
)

// Test the selected output of the actual player. The script starts a private
// PipeWire graph with only a null sink. Never capture from a default input.
func TestLinuxVideoLoopback(t *testing.T) {
	if os.Getenv("GOI_TEST_VIDEO_PULSE") != "1" {
		t.Skip("run sh scripts/check-linux-audio.sh")
	}
	dir := os.Getenv("XDG_RUNTIME_DIR")
	server := os.Getenv("PULSE_SERVER")
	if !strings.HasPrefix(filepath.Base(dir), "goi-audio.") || server != "unix:"+dir+"/pulse/native" {
		t.Fatal("expected a disposable Pulse server")
	}
	const rate = 48000
	in, err := sound.NewInput(sound.InputOptions{DeviceID: "goitest.monitor", Channels: 1, SampleRate: rate, QueueFrames: rate})
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	var d decoder
	defer d.close()
	if err := d.prepare(); err != nil {
		t.Fatal(err)
	}
	audio := gst.makeElement("pulsesink", 0)
	if audio == 0 {
		t.Fatal("GStreamer pulsesink required")
	}
	gst.refSink(audio)
	gst.set(audio, "server", server)
	gst.set(audio, "device", "goitest")
	d.setSink("audio-sink", audio)
	gst.unref(audio)
	source, err := filepath.Abs("../examples/video/check.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.start(source); err != nil {
		t.Fatal(err)
	}

	// Record the sample index nearest each flash, as observed by the video
	// consumer. This includes monitor buffering, but excludes display latency.
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	var samples []int16
	var flashes [6]int
	var pic *image.RGBA
	var white bool
	c := backend.Video{Play: true, Speed: 1, Volume: 1}
	buf := make([]int16, rate/100)
	for d.state.Position < 5500*time.Millisecond {
		if err := d.update(c); err != nil {
			t.Fatal(err)
		}
		frame, err := d.picture(pic)
		if err != nil {
			t.Fatal(err)
		}
		if frame != nil {
			pic = frame
			px := pic.RGBAAt(32, 32)
			on := min(px.R, px.G, px.B) > 220
			sec := int(d.state.Position.Round(time.Second) / time.Second)
			if on && !white && sec > 0 && sec < len(flashes) {
				flashes[sec] = len(samples)
			}
			white = on
		}
		switch pos := d.state.Position; {
		case pos >= 4500*time.Millisecond:
			c.AudioID, c.Volume = 1, 1
		case pos >= 3500*time.Millisecond:
			c.Volume = 0
		case pos >= 2500*time.Millisecond:
			c.Volume = .5
		case pos >= 1500*time.Millisecond:
			c.AudioID = 2
		}
		if ctx.Err() != nil {
			t.Fatal("playback stalled", d.state)
		}
		if !d.state.Playing {
			time.Sleep(4 * time.Millisecond)
			continue
		}
		n, err := in.Read(ctx, buf)
		if err != nil {
			t.Fatal(err)
		}
		samples = append(samples, buf[:n]...)
	}
	if in.DroppedFrames() != 0 {
		t.Fatal("monitor dropped frames", in.DroppedFrames())
	}
	// Locate the first sample above the noise floor near each flash, then measure
	// the sinusoid in the middle of the first beep and the second beep slot.
	level := func(start, hz int) float64 {
		const n = rate * 40 / 1000
		var x, y float64
		for i, s := range samples[start : start+n] {
			sin, cos := math.Sincos(2 * math.Pi * float64(i*hz) / rate)
			x += sin * float64(s)
			y += cos * float64(s)
		}
		return 2 * math.Hypot(x, y) / (n * 32768)
	}
	var full float64
	for sec, flash := range flashes {
		if sec == 0 {
			continue
		}
		const ms = rate / 1000
		if flash < 150*ms || flash+400*ms > len(samples) {
			t.Fatalf("no flash at %ds: %v", sec, flashes)
		}
		onset := -1
		end := flash + 120*ms
		if sec == 4 {
			end = flash + 320*ms // include both German beep slots during mute
		}
		for j := flash - 120*ms; j < end; j++ {
			if samples[j] > 180 || samples[j] < -180 {
				onset = j
				break
			}
		}
		if sec == 4 {
			if onset != -1 {
				t.Error("mute leaked audio")
			}
			continue
		}
		if onset < 0 {
			t.Errorf("no beep near flash %d", sec)
			continue
		}
		high, low, second := level(onset+12*ms, 660), level(onset+12*ms, 330), level(onset+172*ms, 330)
		t.Logf("%ds: monitor onset relative to picture %+d ms, 660 Hz %.4f, 330 Hz %.4f / %.4f", sec, (onset-flash)/ms, high, low, second)
		switch sec {
		case 1, 5:
			if high < .01 || low > .003 || second > .003 {
				t.Error("expected single English beep")
			}
		case 2, 3:
			if low < .005 || high > .003 || second < .005 {
				t.Error("expected double German beep")
			}
			if sec == 2 {
				full = low
			} else if ratio := low / full; ratio < .4 || ratio > .6 {
				t.Errorf("half gain ratio %.3f", ratio)
			}
		}
	}
}
