// Package worker runs registered CPU tasks on a shared, bounded pool.
// Native tasks run in goroutines. Apps built with goi-web can run the
// same tasks in dedicated browser workers with independent Go heaps.
//
// Register tasks at package scope. Use pure functions and immutable
// inputs: native calls share data, while browser workers receive copies.
// Call Run from a background goroutine, never from a UI frame or JS callback.
package worker

import (
	"context"
	"errors"
	"fmt"
)

var (
	ErrQueueFull   = errors.New("worker: queue full")
	ErrBusy        = errors.New("worker: pool busy")
	ErrUnavailable = errors.New("worker: web worker unavailable")
	ErrFailed      = errors.New("worker: web worker failed")
	ErrPanic       = errors.New("worker: task panicked")
	ErrUnknownTask = errors.New("worker: task not registered")
)

// Task is a registered operation. Copies share the same pool.
type Task[I, O any] struct {
	name string
	fn   func(context.Context, I) (O, error)
}

// Register declares a named task. Names must be unique and nonempty.
// Registration creates no workers. Invalid registrations panic.
func Register[I, O any](name string, fn func(I) O) Task[I, O] {
	if fn == nil {
		panic("worker: nil function")
	}
	return RegisterFunc(name, func(_ context.Context, in I) (O, error) {
		return fn(in), nil
	})
}

// RegisterFunc is Register with error reporting and cooperative native
// cancellation. Browser workers are terminated on cancellation; context
// values and concrete error types do not cross the browser boundary.
func RegisterFunc[I, O any](name string, fn func(context.Context, I) (O, error)) Task[I, O] {
	if name == "" || fn == nil {
		panic("worker: empty name or nil function")
	}
	t := Task[I, O]{name, fn}
	t.register()
	return t
}

// Priority controls waiting order, not preemption. Larger values run first.
type Priority int

const (
	Low    Priority = -1
	Normal Priority = 0
	High   Priority = 1
)

// Run submits a task at Normal priority and waits for its result.
func (t Task[I, O]) Run(ctx context.Context, in I) (O, error) {
	return t.RunPriority(ctx, in, Normal)
}

// RunPriority submits a task and waits. A full queue returns ErrQueueFull.
// Cancellation stops waiting immediately. A native function that has already
// started retains its slot until it exits. Do not wait on another task from
// inside a task: a saturated pool cannot service nested calls.
func (t Task[I, O]) RunPriority(ctx context.Context, in I, priority Priority) (O, error) {
	var zero O
	if t.fn == nil {
		return zero, ErrUnknownTask
	}
	if InWorker() {
		return zero, errors.New("worker: nested task in browser worker")
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	var result O
	j := &job{ctx: ctx, priority: priority, done: make(chan error, 1)}
	j.run = func(e *executor, mode WebMode) (err error) {
		result, err = t.execute(ctx, in, e, mode)
		return err
	}
	if err := shared.submit(j); err != nil {
		return zero, err
	}
	select {
	case err := <-j.done:
		if err != nil {
			return zero, err
		}
		return result, nil
	case <-ctx.Done():
		shared.remove(j)
		return zero, ctx.Err()
	}
}

func recoverPanic(err *error) {
	if v := recover(); v != nil {
		*err = fmt.Errorf("%w: %v", ErrPanic, v)
	}
}
