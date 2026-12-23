package worker

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDefaults(t *testing.T) {
	for _, tc := range []struct {
		os      string
		n, want int
	}{
		{"js", 1, 2}, {"js", 8, 2}, {"linux", 1, 1}, {"linux", 16, 15}, {"windows", 8, 7},
		{"darwin", 6, 5}, {"ios", 2, 2}, {"android", 4, 3}, {"android", 8, 4},
	} {
		o := defaults(tc.os, tc.n)
		if o.MaxWorkers != tc.want || o.QueueSize != 128 || o.IdleTimeout != time.Minute {
			t.Errorf("%s/%d: %+v", tc.os, tc.n, o)
		}
	}
	for _, o := range []Options{{MaxWorkers: -1}, {QueueSize: -1}, {IdleTimeout: -1}, {WebMode: 99}} {
		if Configure(o) == nil {
			t.Fatalf("accepted %+v", o)
		}
	}
}

func waitPool(t *testing.T, running, queued int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		s := Status()
		if s.Running == running && s.Queued == queued {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("pool stuck: %+v, want %d running, %d waiting", s, running, queued)
		}
		runtime.Gosched()
	}
}

func localPool(t *testing.T, n, q int) {
	t.Helper()
	if err := Configure(Options{MaxWorkers: n, QueueSize: q, WebMode: Local}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		waitPool(t, 0, 0)
		if err := Configure(Options{}); err != nil {
			t.Error(err)
		}
	})
}

// Use package-scope registrations so -count and repeated calls exercise
// the same registry. These test-only local inputs contain synchronization.
type gate struct {
	started chan struct{}
	release chan struct{}
}

var blocker = Register("test.block", func(g gate) int {
	close(g.started)
	<-g.release
	return 1
})

type record struct {
	order chan int
	n     int
}

var recorder = Register("test.record", func(r record) int {
	r.order <- r.n
	return r.n
})

func TestPriorityAndBound(t *testing.T) {
	localPool(t, 1, 4)
	ctx := context.Background()
	g := gate{make(chan struct{}), make(chan struct{})}
	defer func() {
		select {
		case <-g.release:
		default:
			close(g.release)
		}
	}()
	done := make(chan error, 5)
	go func() { _, err := blocker.Run(ctx, g); done <- err }()
	<-g.started
	order := make(chan int, 5)
	for n, priority := range []Priority{Low, High, Normal, High} {
		go func() {
			_, err := recorder.RunPriority(ctx, record{order, n}, priority)
			done <- err
		}()
		waitPool(t, 1, n+1)
	}
	if _, err := recorder.Run(ctx, record{order, 4}); !errors.Is(err, ErrQueueFull) {
		t.Fatal(err)
	}
	if !errors.Is(Configure(Options{}), ErrBusy) {
		t.Fatal("configured active pool")
	}
	close(g.release)
	for range 5 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []int{1, 3, 2, 0} {
		if got := <-order; got != want {
			t.Fatalf("got %d, want %d", got, want)
		}
	}
}

func TestCancellation(t *testing.T) {
	localPool(t, 1, 1)
	g := gate{make(chan struct{}), make(chan struct{})}
	defer close(g.release)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	active := make(chan error, 1)
	go func() { _, err := blocker.Run(ctx, g); active <- err }()
	<-g.started
	waiting, cancel := context.WithCancel(context.Background())
	defer cancel()
	queued := make(chan error, 1)
	go func() { _, err := recorder.Run(waiting, record{}); queued <- err }()
	waitPool(t, 1, 1)
	cancel()
	if !errors.Is(<-queued, context.Canceled) {
		t.Fatal("queued task ignored cancellation")
	}
	stop()
	if !errors.Is(<-active, context.Canceled) {
		t.Fatal("active task ignored cancellation")
	}
	waitPool(t, 1, 0)
}

var cooperative = RegisterFunc("test.cooperative", func(ctx context.Context, start chan struct{}) (int, error) {
	close(start)
	<-ctx.Done()
	return 0, ctx.Err()
})

var faulty = Register("test.fault", func(exit bool) int {
	if exit {
		runtime.Goexit()
	}
	panic("boom")
})

func TestRecovery(t *testing.T) {
	localPool(t, 1, 1)
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	start := make(chan struct{})
	go func() { <-start; stop() }()
	if _, err := cooperative.Run(ctx, start); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for exit, want := range map[bool]error{false: ErrPanic, true: ErrFailed} {
		if _, err := faulty.Run(context.Background(), exit); !errors.Is(err, want) {
			t.Fatalf("exit %v: got %v, want %v", exit, err, want)
		}
	}
}

type counters struct {
	active, max atomic.Int32
}

var parallel = Register("test.parallel", func(c *counters) int {
	a := c.active.Add(1)
	for n := c.max.Load(); n < a && !c.max.CompareAndSwap(n, a); n = c.max.Load() {
	}
	runtime.Gosched()
	c.active.Add(-1)
	return 42
})

func TestConcurrentSubmissions(t *testing.T) {
	localPool(t, 3, 500)
	var wg sync.WaitGroup
	var c counters
	for range 500 {
		wg.Go(func() {
			if got, err := parallel.Run(context.Background(), &c); err != nil || got != 42 {
				t.Errorf("got %v, %v", got, err)
			}
		})
	}
	wg.Wait()
	if c.max.Load() > 3 || c.active.Load() != 0 {
		t.Fatal("concurrency bound violated")
	}
}

func TestRegistration(t *testing.T) {
	if _, err := (Task[int, int]{}).Run(context.Background(), 1); !errors.Is(err, ErrUnknownTask) {
		t.Fatal(err)
	}
	for _, name := range []string{"", "test.parallel"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("accepted name %q", name)
				}
			}()
			Register(name, func(int) int { return 1 })
		}()
	}
}
