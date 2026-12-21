package sound

import (
	"context"
	"fmt"
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winmm         = windows.NewLazySystemDLL("winmm.dll")
	waveOpen      = winmm.NewProc("waveOutOpen")
	outputCount   = winmm.NewProc("waveOutGetNumDevs")
	wavePrepare   = winmm.NewProc("waveOutPrepareHeader")
	waveWrite     = winmm.NewProc("waveOutWrite")
	waveReset     = winmm.NewProc("waveOutReset")
	waveUnprepare = winmm.NewProc("waveOutUnprepareHeader")
	waveClose     = winmm.NewProc("waveOutClose")
)

func waveOpenError(input bool, code uintptr) error {
	op, kind, count, describe := "waveOutOpen", "output", outputCount, "waveOutGetErrorTextW"
	if input {
		op, kind, count, describe = "waveInOpen", "input", inputCount, "waveInGetErrorTextW"
	}
	if n, _, _ := count.Call(); n == 0 {
		return fmt.Errorf("sound: %s: no Windows audio %s devices (WinMM %d)", op, kind, code)
	}
	var text [256]uint16
	if result, _, _ := winmm.NewProc(describe).Call(code, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text))); result == 0 {
		return fmt.Errorf("sound: %s: %s (WinMM %d)", op, windows.UTF16ToString(text[:]), code)
	}
	return fmt.Errorf("sound: %s: WinMM %d", op, code)
}

type waveFormat struct {
	format, channels     uint16
	rate, bytesPerSecond uint32
	align, bits, extra   uint16
}

type waveHeader struct {
	data             *byte
	length, recorded uint32
	user             uintptr
	flags, loops     uint32
	next, reserved   uintptr
}

func (s *Sound) open(ctx context.Context) (func() error, error) {
	if err := winmm.Load(); err != nil {
		return nil, err
	}
	w := s.clip
	frame := 2 * w.channels
	format := waveFormat{1, uint16(w.channels), uint32(w.rate), uint32(w.rate * frame), uint16(frame), 16, 0}
	var out uintptr
	const waveMapper = 0xffffffff
	if code, _, _ := waveOpen.Call(uintptr(unsafe.Pointer(&out)), waveMapper, uintptr(unsafe.Pointer(&format)), 0, 0, 0); code != 0 {
		return nil, waveOpenError(false, code)
	}
	return func() error {
		// WinMM retains the headers and samples until unprepared. Keep three
		// 20 ms buffers queued so volume changes have bounded latency.
		var pin runtime.Pinner
		var headers [3]waveHeader
		pin.Pin(&headers)
		prepared := 0
		defer func() {
			waveReset.Call(out)
			for i := 0; i < prepared; i++ {
				waveUnprepare.Call(out, uintptr(unsafe.Pointer(&headers[i])), unsafe.Sizeof(headers[i]))
			}
			waveClose.Call(out)
			pin.Unpin()
		}()
		size := max(1, w.rate/50) * frame
		for i := range headers {
			h := &headers[i]
			h.data = &make([]byte, size)[0]
			pin.Pin(h.data)
			h.length = uint32(size)
			if code, _, _ := wavePrepare.Call(out, uintptr(unsafe.Pointer(h)), unsafe.Sizeof(*h)); code != 0 {
				return fmt.Errorf("sound: waveOutPrepareHeader: %d", code)
			}
			prepared++
		}
		t := time.NewTicker(5 * time.Millisecond)
		defer t.Stop()
		q := waveQueue{headers: headers[:], size: size, pos: s.startByte}
		lastProgress := time.Now()
		for {
			if ctx.Err() != nil {
				return nil
			}
			if q.reclaim() {
				lastProgress = time.Now()
			}
			if err := q.submit(s, func(h *waveHeader) uintptr {
				code, _, _ := waveWrite.Call(out, uintptr(unsafe.Pointer(h)), unsafe.Sizeof(*h))
				return code
			}); err != nil {
				return err
			}
			if q.pending == 0 {
				return nil
			}
			if time.Since(lastProgress) > 5*time.Second {
				return fmt.Errorf("sound: WinMM playback stalled")
			}
			select {
			case <-ctx.Done():
				return nil
			case <-t.C:
			}
		}
	}, nil
}

// Keep prepared capacity separate from the final short write's length.
type waveQueue struct {
	headers                  []waveHeader
	size, pos, head, pending int
}

func (q *waveQueue) reclaim() bool {
	before := q.pending
	const done = 1
	for q.pending > 0 && atomic.LoadUint32(&q.headers[q.head].flags)&done != 0 {
		q.head = (q.head + 1) % len(q.headers)
		q.pending--
	}
	return q.pending != before
}

func (q *waveQueue) submit(s *Sound, write func(*waveHeader) uintptr) error {
	for q.pending < len(q.headers) {
		h := &q.headers[(q.head+q.pending)%len(q.headers)]
		n := s.fill(unsafe.Slice(h.data, q.size), &q.pos)
		if n == 0 {
			break
		}
		h.length = uint32(n)
		if code := write(h); code != 0 {
			return fmt.Errorf("sound: waveOutWrite: %d", code)
		}
		s.submittedBlock(n, q.pos)
		q.pending++
	}
	return nil
}
