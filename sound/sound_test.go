package sound

import (
	"bytes"
	"os"
	"testing"
	"time"
)

const example = "../examples/sound/chime.wav"

func TestWave(t *testing.T) {
	b, err := os.ReadFile(example)
	if err != nil {
		t.Fatal(err)
	}
	for _, end := range []int{0, 8, 12, 35, len(b) - 1} {
		if _, err := LoadBytes(b[:end]); err == nil {
			t.Fatalf("accepted truncated WAV: %d bytes", end)
		}
	}
	s, err := LoadBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	clear(b)
	if s.clip.channels != 1 || s.clip.rate != 22050 || s.clip.bits != 16 || len(s.clip.pcm) != 44100 || bytes.Equal(s.clip.pcm, b[:44100]) {
		t.Fatal("wrong format, length or retained caller's data")
	}
	if s.Playing() {
		t.Fatal("load started playback")
	}
	s.Stop()
	s.Close()
	s.Close()
	if s.Play() == nil {
		t.Fatal("played closed clip")
	}
}

func TestLoopAndGain(t *testing.T) {
	s := &Sound{clip: wave{bits: 8, pcm: []byte{0, 128, 255}}}
	s.SetVolume(0.5)
	s.SetLoop(true)
	pos := 0
	buf := make([]byte, 8)
	if n := s.fill(buf, &pos); n != 8 || !bytes.Equal(buf, []byte{0, 192, 0, 0, 128, 63, 0, 192}) {
		t.Fatalf("loop: %x", buf)
	}
	s.SetLoop(false)
	s.SetVolume(2)
	if n := s.fill(buf, &pos); n != 4 || !bytes.Equal(buf[:n], []byte{0, 0, 0, 127}) {
		t.Fatalf("tail: %x", buf)
	}
	if s.fill(buf, &pos) != 0 {
		t.Fatal("restarted after EOF")
	}
}

func TestStereoPCM(t *testing.T) {
	// A padded metadata chunk before the format and one stereo frame.
	b := []byte("RIFF\x32\x00\x00\x00WAVEJUNK\x01\x00\x00\x00x\x00" +
		"fmt \x10\x00\x00\x00\x01\x00\x02\x00\x44\xac\x00\x00\x10\xb1\x02\x00\x04\x00\x10\x00" +
		"data\x04\x00\x00\x00\x00\x80\xfe\x7f")
	s, err := LoadBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	s.SetVolume(0.5)
	buf := make([]byte, 8)
	pos := 0
	if n := s.fill(buf, &pos); n != 4 || !bytes.Equal(buf[:n], []byte{0, 192, 255, 63}) {
		t.Fatalf("stereo gain: %x", buf)
	}
	b[len(b)-8] = 2
	if _, err := LoadBytes(b); err == nil {
		t.Fatal("accepted incomplete stereo frame")
	}
}

// Exercise the real device without making sound during ordinary test runs.
func TestDevice(t *testing.T) {
	if os.Getenv("GOI_TEST_SOUND") != "1" {
		t.Skip("set GOI_TEST_SOUND=1 to open the audio device")
	}
	s, err := Load(example)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.SetVolume(0)
	s.SetLoop(true)
	if err := s.Play(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1200 * time.Millisecond)
	if !s.Playing() {
		t.Fatalf("loop ended: %v", s.Err())
	}
	if err := s.Play(); err != nil {
		t.Fatal(err)
	}
	s.Stop()
	if s.Playing() || s.Err() != nil {
		t.Fatalf("stop: %v", s.Err())
	}
	s.SetLoop(false)
	start := time.Now()
	if err := s.Play(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.done:
		if s.Err() != nil || time.Since(start) < 800*time.Millisecond {
			t.Fatalf("early end: %v", s.Err())
		}
	case <-time.After(4 * time.Second):
		t.Fatal("playback did not finish")
	}
}
