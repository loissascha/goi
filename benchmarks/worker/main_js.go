package main

import (
	"context"
	"errors"
	"fmt"
	"syscall/js"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/worker"
)

var check = worker.RegisterFunc("check", func(ctx context.Context, action string) (string, error) {
	switch action {
	case "panic":
		panic("test panic")
	case "error":
		return "", errors.New("test error")
	case "crash":
		if worker.InWorker() {
			// A panic in a child goroutine kills this runtime, beyond
			// the scope of the registered function's panic recovery.
			go func() { panic("intentional worker crash") }()
			select {}
		}
	case "wait":
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(time.Second):
		}
	}
	if worker.InWorker() {
		return "remote", nil
	}
	return "local", nil
})

func main() {
	g := js.Global()
	g.Set("configure", js.FuncOf(func(_ js.Value, args []js.Value) any {
		mode := map[string]worker.WebMode{"local": worker.Local, "worker": worker.Required}
		err := worker.Configure(worker.Options{
			MaxWorkers: args[0].Int(), WebMode: mode[args[1].String()],
			IdleTimeout: time.Duration(args[2].Int()) * time.Millisecond,
		})
		if err != nil {
			return err.Error()
		}
		return ""
	}))
	g.Set("probe", js.FuncOf(func(_ js.Value, args []js.Value) any {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(args[1].Int())*time.Millisecond)
			defer cancel()
			result, err := check.Run(ctx, args[0].String())
			if err != nil {
				result = err.Error()
			}
			args[2].Invoke(result)
		}()
		return nil
	}))
	g.Set("counts", js.FuncOf(func(js.Value, []js.Value) any {
		s := worker.Status()
		return []any{s.Running, s.Queued, s.Idle, s.MaxWorkers}
	}))
	cases := workload()
	var names []any
	for _, c := range cases {
		names = append(names, c.name)
	}
	g.Set("cases", names)
	g.Set("launch", js.FuncOf(func(_ js.Value, args []js.Value) any {
		c, done := cases[args[0].Int()], args[1]
		go func() {
			val, err := c.run()
			if err != nil {
				done.Invoke(err.Error())
			} else {
				done.Invoke(val)
			}
		}()
		return nil
	}))
	frame := 0
	if err := goi.Run(goi.Options{Title: "Worker experiment"}, func(u *goi.UI) {
		if g.Get("closeBenchmark").Truthy() {
			u.Close()
			return
		}
		if g.Get("recordFrame").Truthy() {
			g.Call("recordFrame")
		}
		frame++
		u.Label(fmt.Sprintf("Frame %d", frame))
		for i := range 12 {
			u.Label(fmt.Sprintf("Line %d", i+frame%40))
		}
	}); err != nil {
		panic(err)
	}
}
