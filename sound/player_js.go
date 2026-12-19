package sound

import (
	"context"
	"errors"
	"fmt"
	"syscall/js"
	"time"
)

func audioError(err *error) {
	if r := recover(); r != nil {
		if e, ok := r.(js.Error); ok {
			*err = fmt.Errorf("sound: Web Audio: %s", e)
			return
		}
		panic(r)
	}
}

func (s *Sound) open(ctx context.Context) (run func() error, err error) {
	defer audioError(&err)
	ctor := js.Global().Get("AudioContext")
	if !ctor.Truthy() {
		return nil, errors.New("sound: Web Audio unavailable")
	}
	w := s.clip
	if w.rate < 8000 || w.rate > 96000 {
		return nil, errors.New("sound: Web Audio requires 8000–96000 Hz")
	}
	ac := ctor.New()
	defer func() {
		if run == nil {
			ac.Call("close")
		}
	}()
	if ac.Get("state").String() == "suspended" {
		// Browser policy can leave resume pending indefinitely. Check state
		// in the worker; Stop must never wait for a JS promise to settle.
		ac.Call("resume").Call("catch", js.Global().Get("console").Get("warn"))
	}
	return func() (err error) {
		defer audioError(&err)
		defer ac.Call("close")
		return s.schedule(ctx, ac)
	}, nil
}

// Schedule short blocks on the audio clock. JS timers only replenish the
// queue; they do not determine the spacing between successive audio blocks.
func (s *Sound) schedule(ctx context.Context, ac js.Value) error {
	w := s.clip
	block := w.rate / 50
	pcm := make([]byte, block*w.channels*2)
	plane := make([]byte, block*4)
	u8 := js.Global().Get("Uint8Array")
	pos := s.startByte
	var next float64
	var draining bool
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	var suspended time.Time
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		state := ac.Get("state").String()
		if state == "closed" {
			return errors.New("sound: audio context closed")
		}
		if state != "running" {
			if suspended.IsZero() {
				suspended = time.Now()
			}
			if time.Since(suspended) > 2*time.Second {
				return errors.New("sound: audio suspended; start playback from a user gesture")
			}
		} else {
			suspended = time.Time{}
			now := ac.Get("currentTime").Float()
			if draining && now >= next {
				return nil
			}
			if next < now {
				next = now
			}
			for !draining && next < now+.06 {
				n := s.fill(pcm, &pos)
				if n == 0 {
					draining = true
					break
				}
				frames := n / (2 * w.channels)
				buf := ac.Call("createBuffer", w.channels, frames, w.rate)
				for ch := range w.channels {
					floatChannel(plane[:frames*4], pcm[:n], w.channels, ch)
					channel := buf.Call("getChannelData", ch)
					js.CopyBytesToJS(u8.New(channel.Get("buffer"), channel.Get("byteOffset"), frames*4), plane[:frames*4])
				}
				source := ac.Call("createBufferSource")
				source.Set("buffer", buf)
				source.Call("connect", ac.Get("destination"))
				source.Call("start", next)
				next += float64(frames) / float64(w.rate)
				s.submittedBlock(n, pos)
				draining = s.stream == nil && pos == len(w.pcm) && !s.loop.Load()
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}
