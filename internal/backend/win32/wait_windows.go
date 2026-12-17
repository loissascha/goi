//go:build goiwin32 && !gogpu && !sdl3

package win32

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winmm       = windows.NewLazySystemDLL("winmm.dll")
	beginPeriod = winmm.NewProc("timeBeginPeriod")
	endPeriod   = winmm.NewProc("timeEndPeriod")
	counter     = kernel.NewProc("QueryPerformanceCounter")
	frequency   = func() int64 {
		var hz int64
		kernel.NewProc("QueryPerformanceFrequency").Call(uintptr(unsafe.Pointer(&hz)))
		return hz
	}()
	perProcessPeriod = windows.RtlGetVersion().BuildNumber >= 19041
)

// time.Now can advance in 15.625 ms steps on Windows 10. Measuring a
// 16.67 ms interval against that clock can accidentally wait two ticks.
func frameTime() time.Duration {
	var ticks int64
	counter.Call(uintptr(unsafe.Pointer(&ticks)))
	// Split before multiplying so long system uptimes cannot overflow.
	return time.Duration(ticks/frequency)*time.Second + time.Duration(ticks%frequency)*time.Second/time.Duration(frequency)
}

type frameClock struct{ fine bool }

// On Windows 10 2004 and later the request is scoped to the process.
// Avoid changing the global timer period on older systems.
func (c *frameClock) active(enable bool) {
	if !perProcessPeriod || enable == c.fine {
		return
	}
	if enable {
		r, _, _ := beginPeriod.Call(1)
		c.fine = r == 0
	} else {
		endPeriod.Call(1)
		c.fine = false
	}
}

func wait(left time.Duration) error {
	timeout := uintptr(0xffffffff)
	if left > 0 {
		timeout = uintptr(min((left-1)/time.Millisecond+1, 0xfffffffe))
	}
	// QS_ALLINPUT | MWMO_INPUTAVAILABLE: also wake for already peeked work.
	if r, _, err := waitMessages.Call(0, 0, timeout, 0x4ff, 4); uint32(r) == 0xffffffff {
		return err
	}
	return nil
}
