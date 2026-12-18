package sound

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"testing"
	"time"
)

func TestGeneratedPCM(t *testing.T) {
	w, err := Load(example)
	if err != nil {
		t.Fatal(err)
	}
	src := make([]int16, w.Frames())
	for j := range src {
		src[j] = int16(binary.LittleEndian.Uint16(w.clip.pcm[2*j:]))
	}
	s, err := NewPCM(src, 22050, 1)
	if err != nil {
		t.Fatal(err)
	}
	clear(src)
	if !bytes.Equal(s.clip.pcm, w.clip.pcm) || s.Duration() != time.Second || s.SampleRate() != 22050 || s.Channels() != 1 {
		t.Fatal("PCM mismatch")
	}
	s.SetLoop(true)
	s.submittedBlock(66150, 22050)
	if s.Position() != 500*time.Millisecond {
		t.Fatal(s.Position())
	}
	s.submittedBlock(22050, len(s.clip.pcm))
	s.SetLoop(false)
	if s.PositionFrames() != 0 || s.PlayFromFrame(s.Frames()) == nil {
		t.Fatal("loop boundary or invalid start")
	}
	for _, o := range []StreamOptions{{}, {44100, 2, 0}, {44100, 3, 0}, {384001, 1, 0}} {
		if _, err := NewPCM([]int16{1}, o.SampleRate, o.Channels); err == nil {
			t.Fatal(o)
		}
	}
}

func TestStreamQueue(t *testing.T) {
	q, err := newQueue(StreamOptions{1000, 2, 4})
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 16)
	q.read(buf)
	if q.Underruns() != 0 {
		t.Fatal("startup")
	}
	data := []int16{100, 100, 100, 100, 100, 100, 100, 100}
	if n, err := q.Write(t.Context(), data); n != 4 || err != nil {
		t.Fatal(n, err)
	}
	clear(data)
	ctx, cancel := context.WithTimeout(t.Context(), time.Millisecond)
	defer cancel()
	if n, err := q.Write(ctx, data); n != 0 || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(n, err)
	}
	q.FadeTo(0, 4*time.Millisecond)
	pos := 0
	q.output.fill(buf[:8], &pos)
	q.output.fill(buf[8:], &pos)
	for i, v := range []byte{75, 75, 50, 50, 25, 25, 0, 0} {
		if buf[2*i] != v {
			t.Fatal(buf)
		}
	}
	q.SetVolume(1)
	if n, err := q.Write(t.Context(), []int16{1, 2}); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	q.output.fill(buf, &pos)
	if q.Underruns() != 1 || q.QueuedFrames() != 0 || buf[0] != 1 || buf[2] != 2 || !bytes.Equal(buf[4:], make([]byte, 12)) {
		t.Fatal(buf)
	}
}

func TestStreamDevice(t *testing.T) {
	if os.Getenv("GOI_TEST_SOUND") != "1" {
		t.Skip("requires audio output")
	}
	q, err := NewStream(StreamOptions{SampleRate: 44100, Channels: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	d := 300 * time.Millisecond
	if os.Getenv("GOI_SOUND_STRESS") == "1" {
		d = time.Minute
	}
	ctx, cancel := context.WithTimeout(t.Context(), d+5*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		silence := make([]int16, 1024)
		for {
			if _, err := q.Write(ctx, silence); err != nil {
				result <- err
				return
			}
		}
	}()
	start := time.Now()
	for time.Since(start) < d {
		q.FadeTo(float32(q.SubmittedFrames()%100)/100, 10*time.Millisecond)
		time.Sleep(15 * time.Millisecond)
	}
	stop := time.Now()
	if err := q.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-result:
	case <-time.After(time.Second):
		t.Fatal("blocked producer")
	}
	t.Logf("submitted %d, short requests %d, shutdown %v", q.SubmittedFrames(), q.Underruns(), time.Since(stop))
	if q.SubmittedFrames() == 0 {
		t.Fatal("empty stream")
	}
	if _, err := q.Write(ctx, []int16{0, 0}); !errors.Is(err, io.ErrClosedPipe) || q.QueuedFrames() != 0 {
		t.Fatal(err)
	}
}

func TestPCMDeviceOffset(t *testing.T) {
	if os.Getenv("GOI_TEST_SOUND") != "1" {
		t.Skip("requires audio output")
	}
	s, err := NewPCM(make([]int16, 44100*2), 44100, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.PlayFromFrame(33075); err != nil {
		t.Fatal(err)
	}
	if s.PositionFrames() < 33075 {
		t.Fatal("stereo offset")
	}
	select {
	case <-s.done:
	case <-time.After(4 * time.Second):
		t.Fatal("offset playback stalled")
	}
	if s.Err() != nil || s.PositionFrames() != s.Frames() {
		t.Fatal(s.PositionFrames(), s.Err())
	}
}

func BenchmarkStreamBlocks(b *testing.B) {
	q, _ := newQueue(StreamOptions{SampleRate: 44100, Channels: 2})
	block := make([]int16, 1024)
	dst := make([]byte, 2048)
	pos := 0
	ctx := b.Context()
	b.ReportAllocs()
	for b.Loop() {
		if _, err := q.Write(ctx, block); err != nil {
			b.Fatal(err)
		}
		q.output.fill(dst, &pos)
	}
}

func BenchmarkGeneratedPreview(b *testing.B) {
	src := make([]int16, 44100*4/10)
	b.Run("PCM", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_, _ = NewPCM(src, 44100, 1)
		}
	})
	b.Run("encode-WAV-and-load", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			buf := make([]byte, 44+2*len(src))
			copy(buf, "RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x44\xac\x00\x00\x88\x58\x01\x00\x02\x00\x10\x00data")
			binary.LittleEndian.PutUint32(buf[4:], uint32(len(buf)-8))
			binary.LittleEndian.PutUint32(buf[40:], uint32(len(buf)-44))
			for j, v := range src {
				binary.LittleEndian.PutUint16(buf[44+2*j:], uint16(v))
			}
			if _, err := LoadBytes(buf); err != nil {
				b.Fatal(err)
			}
		}
	})
}
