//go:build !js

package worker

import (
	"context"
	"sync"
)

var names sync.Map

func resetFallback() {}

// InWorker reports whether this Go runtime is a dedicated browser worker.
// It is always false on native platforms.
func InWorker() bool { return false }

func (t Task[I, O]) register() {
	if _, loaded := names.LoadOrStore(t.name, struct{}{}); loaded {
		panic("worker: duplicate task " + t.name)
	}
}

type executor struct{}

func (*executor) live() bool { return false }
func (*executor) close()     {}

func (t Task[I, O]) execute(ctx context.Context, in I, _ *executor, _ WebMode) (O, error) {
	return t.fn(ctx, in)
}
