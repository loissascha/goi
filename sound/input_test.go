package sound

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"testing"
	"time"
)

func TestInputQueue(t *testing.T) {
	for _, o := range []InputOptions{
		{}, {SampleRate: 48000, Channels: 3}, {SampleRate: 1, Channels: 1, QueueFrames: 11},
		{SampleRate: 48000, Channels: 1, DeviceID: "bad\x00id"},
	} {
		if _, err := NewInput(o); err == nil {
			t.Fatal("accepted invalid options")
		}
	}
	in, err := newInputQueue(InputOptions{SampleRate: 48000, Channels: 2, QueueFrames: 3})
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	dst := make([]int16, 6)
	if _, err := in.Read(t.Context(), dst[:1]); err == nil {
		t.Fatal("accepted half frame")
	}
	check := func(want ...int16) {
		t.Helper()
		n, err := in.Read(t.Context(), dst[:len(want)])
		if err != nil || n*2 != len(want) || !slices.Equal(dst[:2*n], want) {
			t.Fatalf("got %v, %v; want %v", dst[:2*n], err, want)
		}
	}
	in.push([]int16{1, -1, 2, -2})
	check(1, -1)
	in.push([]int16{3, -3, 4, -4, 5, -5})
	check(3, -3, 4, -4, 5, -5)
	in.push([]int16{6, -6})
	in.push([]int16{7, -7, 8, -8, 9, -9, 10, -10})
	check(8, -8, 9, -9, 10, -10)
	if n := in.DroppedFrames(); n != 3 {
		t.Fatalf("dropped %d", n)
	}
}

func TestInputShutdown(t *testing.T) {
	in, err := newInputQueue(InputOptions{SampleRate: 8000, Channels: 1})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := in.Read(ctx, make([]int16, 1)); err != context.Canceled {
		t.Fatal(err)
	}
	in.push([]int16{42})
	var dst [2]int16
	if n, err := in.Read(t.Context(), dst[:]); n != 1 || err != nil || dst[0] != 42 {
		t.Fatal(n, err, dst)
	}
	done := make(chan error, 1)
	go func() { _, err := in.Read(t.Context(), dst[:]); done <- err }()
	in.Close()
	in.Close()
	in.push([]int16{1})
	select {
	case err := <-done:
		if err != io.ErrClosedPipe {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("blocked reader")
	}
}

func TestInputFailure(t *testing.T) {
	in, err := newInputQueue(InputOptions{SampleRate: 48000, Channels: 1})
	if err != nil {
		t.Fatal(err)
	}
	lost := errors.New("disconnected")
	in.finish(lost)
	in.Close()
	if _, err := in.Read(t.Context(), make([]int16, 1)); err != lost {
		t.Fatal(err)
	}
}

func TestInputDevice(t *testing.T) {
	id := os.Getenv("GOI_TEST_INPUT")
	if id == "" {
		t.Skip("set GOI_TEST_INPUT to a source ID to capture without playback")
	}
	devices, err := InputDevices()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(devices, func(d InputDevice) bool { return d.ID == id }) {
		t.Fatalf("missing source %q", id)
	}
	for _, channels := range []int{1, 2} {
		in, err := NewInput(InputOptions{DeviceID: id, SampleRate: 48000, Channels: channels})
		if err != nil {
			t.Fatal(err)
		}
		defer in.Close()
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		dst := make([]int16, 480*channels)
		for frames := 0; frames < 4800; {
			n, err := in.Read(ctx, dst)
			if err != nil || n <= 0 || n > 480 {
				t.Fatal(n, err)
			}
			frames += n
		}
		in.Close()
	}
}
