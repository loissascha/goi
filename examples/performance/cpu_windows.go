package main

import (
	"syscall"
	"time"
)

func processCPU() (time.Duration, bool) {
	h, err := syscall.GetCurrentProcess()
	if err != nil {
		return 0, false
	}
	var created, exited, kernel, user syscall.Filetime
	if syscall.GetProcessTimes(h, &created, &exited, &kernel, &user) != nil {
		return 0, false
	}
	// CPU times are durations in 100 ns units, not calendar timestamps.
	ticks := func(t syscall.Filetime) uint64 {
		return uint64(t.HighDateTime)<<32 | uint64(t.LowDateTime)
	}
	return time.Duration(ticks(kernel)+ticks(user)) * 100, true
}
