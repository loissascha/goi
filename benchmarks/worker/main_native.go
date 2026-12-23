//go:build !js

package main

import (
	"context"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/loissascha/goi/worker"
)

func main() {
	fmt.Printf("%s/%s GOMAXPROCS=%d pool=%d\n", runtime.GOOS, runtime.GOARCH, runtime.GOMAXPROCS(0), worker.Status().MaxWorkers)
	for _, c := range workload() {
		want, err := c.run()
		if err != nil {
			panic(err)
		}
		// Batch fast calls to avoid reporting zero on coarse platform clocks.
		reps := 1
		for {
			start := time.Now()
			for range reps {
				if got, err := c.run(); err != nil || got != want {
					panic(c.name)
				}
			}
			if time.Since(start) >= 10*time.Millisecond || reps >= 65536 {
				break
			}
			reps *= 2
		}
		var us []float64
		for range 21 {
			start := time.Now()
			for range reps {
				if got, err := c.run(); err != nil || got != want {
					panic(c.name)
				}
			}
			us = append(us, float64(time.Since(start).Nanoseconds())/1000/float64(reps))
		}
		slices.Sort(us)
		fmt.Printf("%s result=%d median=%.3fus p95=%.3fus\n", c.name, want, us[10], us[19])
	}
	for _, limit := range []int{1, 2, 0, -1} {
		if err := worker.Configure(worker.Options{MaxWorkers: max(0, limit)}); err != nil {
			panic(err)
		}
		var ms []float64
		for pass := range 6 {
			var wg sync.WaitGroup
			start := time.Now()
			for range 8 {
				wg.Go(func() {
					if limit == -1 {
						if sortWork(200000) != 537663565 {
							panic("invalid direct result")
						}
					} else if v, err := sortNumbers.Run(context.Background(), 200000); err != nil || v != 537663565 {
						panic("invalid pooled result")
					}
				})
			}
			wg.Wait()
			if pass > 0 {
				ms = append(ms, float64(time.Since(start).Microseconds())/1000)
			}
		}
		slices.Sort(ms)
		fmt.Printf("8 sorts limit=%d (0 default, -1 direct) median=%.3fms samples=%v\n", limit, ms[2], ms)
	}
}
