//go:build !ios

package sound

import (
	"os"
	"testing"
	"time"
)

func TestAudioQueueShortClips(t *testing.T) {
	if os.Getenv("GOI_TEST_SOUND") != "1" {
		t.Skip("requires audio output")
	}
	// One unsigned 8-bit mono frame plus RIFF padding. Audio Queue must
	// start even when the entire clip fits in its first buffer.
	tiny, err := LoadBytes([]byte("RIFF\x26\x00\x00\x00WAVE" +
		"fmt \x10\x00\x00\x00\x01\x00\x01\x00\x44\xac\x00\x00\x44\xac\x00\x00\x01\x00\x08\x00" +
		"data\x01\x00\x00\x00\x80\x00"))
	if err != nil {
		t.Fatal(err)
	}
	// Two complete 20 ms buffers and a one-frame tail.
	stereo, err := NewPCM(make([]int16, 2*(2*882+1)), 44100, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []*Sound{tiny, stereo} {
		defer s.Close()
		s.SetVolume(0)
		s.SetLoop(true)
		if err := s.Play(); err != nil {
			t.Fatal(err)
		}
		s.SetLoop(false)
		if err := s.Play(); err != nil {
			t.Fatal(err)
		}
		select {
		case <-s.done:
		case <-time.After(4 * time.Second):
			t.Fatalf("%d-frame clip stalled", s.Frames())
		}
		if s.Err() != nil || s.PositionFrames() != s.Frames() {
			t.Fatalf("submitted %d of %d frames: %v", s.PositionFrames(), s.Frames(), s.Err())
		}
		queues.Range(func(_, _ any) bool {
			t.Error("Audio Queue callback still registered after completion")
			return false
		})
	}
}
