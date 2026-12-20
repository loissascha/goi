//go:build !android && (amd64 || arm64 || 386 || arm || riscv64)

package camera

import (
	"context"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Check Linux UAPI sizes and union offsets independently of the ioctl builder.
func TestVideoABI(t *testing.T) {
	var f videoFormat
	var b videoBuffer
	want := [4]uintptr{208, 8, 88, 64}
	if unsafe.Sizeof(uintptr(0)) == 4 {
		want = [4]uintptr{204, 4, 68, 52}
	}
	got := [4]uintptr{unsafe.Sizeof(f), unsafe.Offsetof(f.width), unsafe.Sizeof(b), unsafe.Offsetof(b.offset)}
	if got != want {
		t.Fatalf("V4L2 ABI: got %v want %v", got, want)
	}
}

func TestPollCancellationAndDisconnect(t *testing.T) {
	var fds [2]int
	if err := unix.Pipe(fds[:]); err != nil {
		t.Fatal(err)
	}
	v := &v4l2{fd: fds[0]}
	defer v.close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	_, err := v.read(ctx, nil, nil)
	unix.Close(fds[1])
	if err != context.DeadlineExceeded {
		t.Fatal(err)
	}
	if _, err := v.read(t.Context(), nil, nil); err == nil {
		t.Fatal("ignored poll hangup")
	}
}
