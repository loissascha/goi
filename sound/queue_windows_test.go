package sound

import (
	"slices"
	"testing"
	"unsafe"
)

func simulatedWaveQueue(block int) *waveQueue {
	q := &waveQueue{headers: make([]waveHeader, 3), size: block}
	for i := range q.headers {
		q.headers[i].data = &make([]byte, block)[0]
	}
	return q
}

// Connect WinMM's output and input buffer handling in memory. Emulate
// ten-millisecond capture callbacks consuming twenty-millisecond writes.
func TestWinMMBuffers(t *testing.T) {
	const rate = 48000
	const frames = rate / 50
	for _, channels := range []int{1, 2} {
		block := frames * channels
		stream, err := newQueue(StreamOptions{SampleRate: rate, Channels: channels, QueueFrames: 4 * frames})
		if err != nil {
			t.Fatal(err)
		}
		in, err := newInputQueue(InputOptions{SampleRate: rate, Channels: channels, QueueFrames: 2 * frames})
		if err != nil {
			t.Fatal(err)
		}
		q := simulatedWaveQueue(2 * block)
		pcm := make([]int16, block)
		got := make([]int16, block)
		for i := range 3000 {
			for j := range pcm {
				pcm[j] = int16(i*block + j)
			}
			if n, err := stream.Write(t.Context(), pcm); err != nil || n != frames {
				t.Fatal(n, err)
			}
			if i < 2 {
				continue
			}
			err = q.submit(stream.output, func(h *waveHeader) uintptr {
				h.flags = 0
				return 0
			})
			if err != nil || q.pending != 3 {
				t.Fatal(err, q.pending)
			}
			h := &q.headers[q.head]
			for part := range 2 {
				b := waveHeader{data: (*byte)(unsafe.Add(unsafe.Pointer(h.data), part*block)), recorded: uint32(block), length: uint32(block)}
				if err := in.recorded(&b); err != nil {
					t.Fatal(err)
				}
			}
			clear(unsafe.Slice(h.data, h.length))
			h.flags = 1
			if !q.reclaim() || q.pending != 2 {
				t.Fatal("completion")
			}
			if n, err := in.Read(t.Context(), got); err != nil || n != frames {
				t.Fatal(n, err)
			}
			for j, v := range got {
				if v != int16((i-2)*block+j) {
					t.Fatal(i, j, v)
				}
			}
		}
		if stream.SubmittedFrames() != 60*rate || stream.Underruns() != 0 || in.DroppedFrames() != 0 {
			t.Fatal("frame accounting")
		}
		for _, h := range []waveHeader{{recorded: 4, length: 2}, {recorded: 1, length: 2}, {recorded: 4, length: 4}} {
			if in.recorded(&h) == nil {
				t.Fatal("accepted invalid buffer")
			}
		}
	}
}

func TestWinMMShortTail(t *testing.T) {
	s, err := NewPCM([]int16{100, 200, 300, 400, 500}, 8000, 1)
	if err != nil {
		t.Fatal(err)
	}
	s.ramp.reset(s.target.Load())
	q := simulatedWaveQueue(4)
	var submitted []uint32
	if err := q.submit(s, func(h *waveHeader) uintptr { submitted = append(submitted, h.length); return 0 }); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(submitted, []uint32{4, 4, 2}) || s.PositionFrames() != 5 {
		t.Fatal(submitted, s.PositionFrames())
	}
	q.headers[1].flags = 1
	if q.reclaim() {
		t.Fatal("out-of-order completion")
	}
	q.headers[0].flags = 1
	if !q.reclaim() || q.pending != 1 {
		t.Fatal("lost tail")
	}
	q.headers[2].flags = 1
	if !q.reclaim() || q.pending != 0 {
		t.Fatal("drain")
	}
	q.pos = 0
	if err := q.submit(s, func(*waveHeader) uintptr { return 6 }); err == nil || q.pending != 0 {
		t.Fatal("device error ignored")
	}
}
