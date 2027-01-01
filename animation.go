package goi

import "time"

// Animation holds one scalar transition. Keep it alongside the model,
// one per animated value. Its zero value starts at zero.
type Animation struct {
	from, target float32
	start        time.Time
	duration     time.Duration
	curve        Easing
}

type Easing uint8

const (
	EaseOut Easing = iota
	Linear
	EaseInOut
)

// Reset jumps to value and stops any transition.
func (a *Animation) Reset(value float32) { *a = Animation{from: value, target: value} }

// At samples the transition without scheduling a frame.
func (a Animation) At(now time.Time) float32 {
	elapsed := now.Sub(a.start)
	if a.duration <= 0 || elapsed >= a.duration {
		return a.target
	}
	if elapsed <= 0 {
		return a.from
	}
	t := float32(elapsed) / float32(a.duration)
	switch a.curve {
	case Linear:
	case EaseInOut:
		t = t * t * (3 - 2*t)
	default:
		t = 1 - (1-t)*(1-t)*(1-t)
	}
	return a.from + (a.target-a.from)*t
}

// Animate approaches target, starting from the current sample if redirected.
// Call each frame. Zero duration and reduced motion jump to the target.
func (u *UI) Animate(a *Animation, target float32, duration time.Duration, curve ...Easing) float32 {
	if duration <= 0 || u.accessibility.ReducedMotion {
		a.Reset(target)
		return target
	}
	now := u.Now()
	if a.target != target {
		*a = Animation{from: a.At(now), target: target, start: now, duration: duration, curve: option(curve)}
	}
	if a.from == target || now.Sub(a.start) >= a.duration {
		return target
	}
	u.RequestRedraw()
	return a.At(now)
}

// Hovered reports whether the pointer is over a previously declared widget.
func (u *UI) Hovered(id string) bool {
	if !u.valid() {
		return false
	}
	// Use this frame's geometry even if a panel moved since input delivery.
	id = u.widgetID(id)
	for i := len(u.targets) - 1; i >= 0; i-- {
		t := &u.targets[i]
		if contains(t.box, u.input.x, u.input.y) {
			return t.id == id
		}
		if t.id == id {
			return false
		}
	}
	return false
}
