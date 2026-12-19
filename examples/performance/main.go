// Command performance compares idle rendering, worker wakes and timed redraws.
// Leave the window visible and untouched until it closes.
package main

import (
	"flag"
	"fmt"
	"log"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/loissascha/goi"
)

const period = 105 * time.Millisecond

func main() {
	renderer := flag.String("renderer", "", "renderer (backend default if empty)")
	demand := flag.Bool("on-demand", true, "request on-demand drawing on supported backends")
	idle := flag.Duration("idle", 3*time.Second, "static measurement duration")
	n := flag.Int("samples", 15, "observations per latency test")
	flag.Parse()
	if *idle <= 0 || *idle > 24*time.Hour || *n < 1 || *n > 100000 {
		log.Fatal("use 0 < -idle <= 24h and 1 <= -samples <= 100000")
	}
	p := probe{
		idle:      *idle,
		wake:      make([]time.Duration, 0, *n),
		animation: make([]time.Duration, 0, *n),
		stop:      make(chan struct{}),
		ready:     make(chan idleResult, 1),
		arm:       make(chan struct{}, 1),
		published: make(chan time.Time, 1),
	}
	// A broken wake path must fail the probe, even if no more callbacks arrive.
	timeout := time.AfterFunc(15*time.Second+*idle+time.Duration(*n)*time.Second, func() {
		log.Fatal("performance probe timed out waiting for window callbacks or shutdown")
	})
	err := goi.Run(goi.Options{
		Title: "Goi performance", Width: 440, Height: 220, FixedSize: true,
		Renderer: *renderer, OnDemand: *demand,
	}, p.frame)
	close(p.stop)
	p.worker.Wait()
	timeout.Stop()
	if err != nil {
		log.Fatal(err)
	}
	if len(p.animation) != *n {
		log.Fatal("window closed before probe completed")
	}
	fmt.Printf("backend=%s renderer=%s on-demand-requested=%t\n", p.backend, p.renderer, *demand)
	p.result.print()
	report("worker wake", p.wake, p.wakeBytes)
	report("animation lateness", p.animation, p.animationBytes)
	fmt.Printf("animation period=%s skipped=%d\n", period, p.skipped)
}

type probe struct {
	backend, renderer                     string
	warmup                                int
	callbacks                             atomic.Uint64
	idle                                  time.Duration
	result                                idleResult
	worker                                sync.WaitGroup
	stop, arm                             chan struct{}
	ready                                 chan idleResult
	published                             chan time.Time
	wake, animation                       []time.Duration
	startBytes, wakeBytes, animationBytes uint64
	deadline                              time.Time
	skipped                               int64
}

func (p *probe) frame(u *goi.UI) {
	p.callbacks.Add(1)
	label, progress := "1 / 3    Static window", float32(0)
	switch {
	case p.warmup < 4:
		p.backend = u.Window().State().Backend
		if p.renderer == "" {
			u.Canvas(1, func(r *goi.Renderer, _ goi.Rect) error {
				var err error
				p.renderer, err = r.Name()
				return err
			})
		}
		p.warmup++
		if p.warmup < 4 {
			u.RequestRedrawAfter(50 * time.Millisecond)
		} else {
			w := u.Waker()
			p.worker.Go(func() { p.runWorker(w) })
		}
	case p.result.elapsed == 0:
		select {
		case p.result = <-p.ready:
			p.startBytes = allocated()
			p.arm <- struct{}{}
		default:
		}
	case len(p.wake) < cap(p.wake):
		select {
		case sent := <-p.published:
			p.wake = append(p.wake, time.Since(sent))
			if len(p.wake) < cap(p.wake) {
				p.arm <- struct{}{}
			} else {
				b := allocated()
				p.wakeBytes, p.startBytes = b-p.startBytes, b
				p.deadline = time.Now().Add(period)
			}
		default:
		}
	}
	if !p.deadline.IsZero() {
		now := time.Now()
		if !now.Before(p.deadline) {
			p.observe(now)
			if len(p.animation) == cap(p.animation) {
				p.animationBytes = allocated() - p.startBytes
				u.Close()
				return
			}
		}
		u.RequestRedrawAt(p.deadline)
		label, progress = "3 / 3    Scheduled animation", 2+float32(len(p.animation))/float32(cap(p.animation))
	} else if p.result.elapsed != 0 {
		label, progress = "2 / 3    Worker wake", 1+float32(len(p.wake))/float32(cap(p.wake))
	}
	u.Label("Goi performance")
	u.Separator()
	u.Label(label)
	u.Progress(progress / 3)
	u.Label("Leave this window visible and untouched.")
}

// Keep the original time grid. Charge the full delay to the first outstanding
// deadline; count later expired ticks separately, without replaying them.
func (p *probe) observe(now time.Time) {
	late := now.Sub(p.deadline)
	p.animation = append(p.animation, late)
	p.skipped += int64(late / period)
	p.deadline = p.deadline.Add((late/period + 1) * period)
}

func (p *probe) runWorker(w goi.Waker) {
	// Let presentation settle. Neither idle boundary requires a UI callback.
	timer := time.NewTimer(500 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-p.stop:
		return
	case <-timer.C:
	}
	bytes := allocated()
	cpu, ok := processCPU()
	count := p.callbacks.Load()
	start := time.Now()
	timer.Reset(p.idle)
	select {
	case <-p.stop:
		return
	case <-timer.C:
	}
	elapsed := time.Since(start)
	calls := p.callbacks.Load() - count
	end, valid := processCPU()
	p.ready <- idleResult{elapsed, calls, allocated() - bytes, end - cpu, ok && valid}
	w.RequestRedraw()

	// One outstanding publication. Start each delay only after the previous
	// result was consumed, so a slow frame cannot create a burst of wakes.
	for {
		select {
		case <-p.stop:
			return
		case <-p.arm:
		}
		timer.Reset(period)
		select {
		case <-p.stop:
			return
		case <-timer.C:
			p.published <- time.Now()
			w.RequestRedraw()
		}
	}
}

func allocated() uint64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.TotalAlloc
}

type idleResult struct {
	elapsed      time.Duration
	calls, bytes uint64
	cpu          time.Duration
	cpuOK        bool
}

func (r idleResult) print() {
	cpu := "unavailable"
	if r.cpuOK {
		cpu = fmt.Sprintf("%.2f ms/s", 1000*r.cpu.Seconds()/r.elapsed.Seconds())
	}
	fmt.Printf("idle: %.3f s, %d callbacks (%.2f callbacks/s), process CPU %s, Go alloc %d B\n",
		r.elapsed.Seconds(), r.calls, float64(r.calls)/r.elapsed.Seconds(), cpu, r.bytes)
}

func report(name string, samples []time.Duration, bytes uint64) {
	slices.Sort(samples)
	n := len(samples)
	fmt.Printf("%s: n=%d p50=%s p95=%s max=%s, Go alloc %d B\n",
		name, n, samples[(n-1)/2], samples[(95*n-1)/100], samples[n-1], bytes)
}
