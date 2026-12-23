package worker

import (
	"container/heap"
	"context"
	"errors"
	"runtime"
	"sync"
	"time"
)

// WebMode selects the browser execution policy. Other platforms always
// use goroutines.
type WebMode int

const (
	Auto     WebMode = iota // Fall back to a goroutine if startup fails.
	Required                // Report startup failure instead of running locally.
	Local                   // Only use goroutines.
)

// Options configures the process-wide pool. Zero fields use defaults.
type Options struct {
	MaxWorkers  int           // Concurrent jobs, including those starting a worker.
	QueueSize   int           // Waiting jobs, excluding running jobs. Default 128.
	IdleTimeout time.Duration // Browser worker lifetime while idle. Default one minute.
	WebMode     WebMode
}

func defaults(platform string, cpus int) Options {
	n := max(1, cpus-1)
	switch platform {
	case "js":
		n = 2
	case "android", "ios":
		n = min(4, max(2, n))
	}
	return Options{MaxWorkers: n, QueueSize: 128, IdleTimeout: time.Minute}
}

var shared = pool{options: defaults(runtime.GOOS, runtime.GOMAXPROCS(0))}

// Configure replaces pool settings and releases idle browser workers.
// It returns ErrBusy if there are running or queued tasks. Configure
// once at startup, or pass Options{} to restore the defaults.
func Configure(o Options) error {
	if o.MaxWorkers < 0 || o.QueueSize < 0 || o.IdleTimeout < 0 || o.WebMode < Auto || o.WebMode > Local {
		return errors.New("worker: invalid options")
	}
	d := defaults(runtime.GOOS, runtime.GOMAXPROCS(0))
	if o.MaxWorkers == 0 {
		o.MaxWorkers = d.MaxWorkers
	}
	if o.QueueSize == 0 {
		o.QueueSize = d.QueueSize
	}
	if o.IdleTimeout == 0 {
		o.IdleTimeout = d.IdleTimeout
	}
	shared.mu.Lock()
	defer shared.mu.Unlock()
	if shared.active != 0 {
		return ErrBusy
	}
	for _, s := range shared.idle {
		s.timer.Stop()
		s.exec.close()
	}
	shared.idle = nil
	shared.options = o
	resetFallback()
	return nil
}

// Stats is a snapshot of pool limits and utilization.
type Stats struct {
	Options
	Running, Queued, Idle int
}

// Status reports the effective configuration and current job counts.
// Idle counts live browser workers waiting for another task.
func Status() Stats {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	return Stats{shared.options, shared.active, len(shared.queue), len(shared.idle)}
}

type job struct {
	ctx      context.Context
	priority Priority
	order    uint64
	index    int
	done     chan error
	run      func(*executor, WebMode) error
}

type queue []*job

func (q queue) Len() int { return len(q) }
func (q queue) Less(i, j int) bool {
	if q[i].priority != q[j].priority {
		return q[i].priority > q[j].priority
	}
	return q[i].order < q[j].order
}
func (q queue) Swap(i, j int) {
	q[i], q[j] = q[j], q[i]
	q[i].index, q[j].index = i, j
}
func (q *queue) Push(v any) {
	j := v.(*job)
	j.index = len(*q)
	*q = append(*q, j)
}
func (q *queue) Pop() any {
	i := len(*q) - 1
	j := (*q)[i]
	(*q)[i] = nil
	*q = (*q)[:i]
	j.index = -1
	return j
}

type idleSlot struct {
	exec  *executor
	timer *time.Timer
}

type pool struct {
	mu      sync.Mutex
	options Options
	active  int
	order   uint64
	queue   queue
	idle    []*idleSlot
}

func (p *pool) submit(j *job) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.active >= p.options.MaxWorkers {
		if len(p.queue) >= p.options.QueueSize {
			return ErrQueueFull
		}
		p.order++
		j.order = p.order
		heap.Push(&p.queue, j)
		return nil
	}
	j.index = -1
	p.active++
	var e *executor
	if n := len(p.idle); n > 0 {
		s := p.idle[n-1]
		p.idle[n-1] = nil
		p.idle = p.idle[:n-1]
		s.timer.Stop()
		e = s.exec
	} else {
		e = new(executor)
	}
	go p.execute(j, e, p.options.WebMode)
	return nil
}

func (p *pool) remove(j *job) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if j.index >= 0 {
		heap.Remove(&p.queue, j.index)
	}
}

func (p *pool) execute(j *job, e *executor, mode WebMode) {
	// Always release the slot, including panic and runtime.Goexit.
	err := ErrFailed
	defer func() {
		p.finish(e)
		j.done <- err
	}()
	defer recoverPanic(&err)
	if j.ctx.Err() == nil {
		err = j.run(e, mode)
	}
	if j.ctx.Err() != nil {
		err = j.ctx.Err()
	}
}

func (p *pool) finish(e *executor) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.queue) > 0 {
		go p.execute(heap.Pop(&p.queue).(*job), e, p.options.WebMode)
		return
	}
	p.active--
	if e.live() {
		s := &idleSlot{exec: e}
		p.idle = append(p.idle, s)
		// Compare slot identities: a stopped timer may already be waiting
		// for the lock while its worker has since been reused.
		s.timer = time.AfterFunc(p.options.IdleTimeout, func() {
			p.mu.Lock()
			defer p.mu.Unlock()
			for i, item := range p.idle {
				if item == s {
					last := len(p.idle) - 1
					p.idle[i], p.idle[last] = p.idle[last], nil
					p.idle = p.idle[:last]
					e.close()
					return
				}
			}
		})
	}
}
