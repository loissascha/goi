package sound

import (
	"encoding/binary"
	"errors"
	"sync/atomic"
	"time"
)

func validFormat(rate, channels int) bool {
	return rate > 0 && rate <= 384000 && (channels == 1 || channels == 2)
}

// NewPCM copies signed 16-bit samples without opening a device. Stereo
// samples are interleaved left, right. The caller may immediately reuse samples.
func NewPCM(samples []int16, sampleRate, channels int) (*Sound, error) {
	if !validFormat(sampleRate, channels) || len(samples) == 0 || len(samples)%channels != 0 || len(samples) > int(^uint(0)>>1)/2 {
		return nil, errors.New("sound: expected complete mono or stereo frames and a rate of 1–384000 Hz")
	}
	b := make([]byte, len(samples)*2)
	for j, v := range samples {
		binary.LittleEndian.PutUint16(b[2*j:], uint16(v))
	}
	s := &Sound{clip: wave{pcm: b, rate: sampleRate, channels: channels, bits: 16}}
	s.SetVolume(1)
	return s, nil
}

func (w wave) frames() int64 {
	if w.channels == 0 {
		return 0
	}
	return int64(len(w.pcm) / (w.channels * w.bits / 8))
}

func frameTime(frames int64, rate int) time.Duration {
	if rate == 0 {
		return 0
	}
	r := int64(rate)
	return time.Duration(frames/r)*time.Second + time.Duration(frames%r)*time.Second/time.Duration(rate)
}

type gainTarget struct {
	value    float32
	duration time.Duration
}
type gainControl struct {
	target atomic.Pointer[gainTarget]
	ramp   gainRamp // owned by the playback worker
}

// SetVolume sets linear gain in [0,1] and cancels any fade. Default: 1.
func (g *gainControl) SetVolume(v float32) { g.FadeTo(v, 0) }

// FadeTo changes gain over upcoming audio frames. A new target interrupts
// the previous fade. Before playback, the target becomes the starting gain.
func (g *gainControl) FadeTo(v float32, d time.Duration) {
	if !(v > 0) {
		v = 0
	}
	g.target.Store(&gainTarget{min(v, 1), d})
}

type gainRamp struct {
	target      *gainTarget
	value, step float64
	left        int64
}

func (r *gainRamp) reset(t *gainTarget) {
	*r = gainRamp{target: t}
	if t != nil {
		r.value = float64(t.value)
	}
}
func (g *gainControl) beginBlock(rate int) {
	t := g.target.Load()
	r := &g.ramp
	if t == r.target {
		return
	}
	if t == nil || t.duration <= 0 || rate == 0 {
		r.reset(t)
		return
	}
	r.target = t
	r.left = max(1, int64(t.duration/time.Second)*int64(rate)+int64(t.duration%time.Second)*int64(rate)/int64(time.Second))
	r.step = (float64(t.value) - r.value) / float64(r.left)
}
func (r *gainRamp) next() float32 {
	if r.left > 0 {
		r.left--
		r.value += r.step
		if r.left == 0 {
			r.value = float64(r.target.value)
		}
	}
	return float32(r.value)
}
