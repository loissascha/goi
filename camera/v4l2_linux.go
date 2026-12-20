//go:build !android && (amd64 || arm64 || 386 || arm || riscv64)

package camera

import (
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Single-plane streaming ABI from linux/videodev2.h. The format and buffer
// unions include native pointers, so their alignment depends on GOARCH.
const (
	capture        = 1
	mmapMemory     = 1
	mjpeg          = 0x47504a4d
	jpegFormat     = 0x4745504a
	yuyv           = 0x56595559
	queryCap       = 0x80685600
	enumFormat     = 0xc0405602
	enumSize       = 0xc02c564a
	setFormat      = 0xc0005605 | unsafe.Sizeof(videoFormat{})<<16
	tryFormat      = 0xc0005640 | unsafe.Sizeof(videoFormat{})<<16
	requestBuffers = 0xc0145608
	queryBuffer    = 0xc0005609 | unsafe.Sizeof(videoBuffer{})<<16
	queueBuffer    = 0xc000560f | unsafe.Sizeof(videoBuffer{})<<16
	dequeueBuffer  = 0xc0005611 | unsafe.Sizeof(videoBuffer{})<<16
	streamOn       = 0x40045612
	streamOff      = 0x40045613
)

type videoFormat struct {
	kind                                      uint32
	_                                         [0]uintptr
	width, height, pixel, field, stride, size uint32
	_                                         [176]byte
}

type videoBuffer struct {
	index, kind, used, flags, field uint32
	timestamp                       unix.Timeval
	timecode                        [16]byte
	sequence, memory                uint32
	offset                          uintptr
	length, reserved, request       uint32
}

func ioctl[T any](fd int, op uintptr, arg *T) error {
	for {
		_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), op, uintptr(unsafe.Pointer(arg)))
		if errno == 0 {
			return nil
		}
		if errno != unix.EINTR {
			return errno
		}
	}
}

func probe(fd int, path string) (Device, error) {
	var caps struct {
		driver               [16]byte
		card                 [32]byte
		bus                  [32]byte
		version, all, device uint32
		reserved             [3]uint32
	}
	if err := ioctl(fd, queryCap, &caps); err != nil {
		return Device{}, err
	}
	flags := caps.all
	if flags&0x80000000 != 0 {
		flags = caps.device
	}
	if flags&capture == 0 || flags&0x04000000 == 0 {
		return Device{}, ErrNoDevice
	}
	d := Device{ID: path, Name: unix.ByteSliceToString(caps.card[:])}
	supported := false
	for i := uint32(0); i < 256; i++ {
		// v4l2_fmtdesc: index, type, flags, description[32], fourcc, ...
		desc := [16]uint32{i, capture}
		if err := ioctl(fd, enumFormat, &desc); err != nil {
			if err == unix.EINVAL {
				break
			}
			return Device{}, err
		}
		pixel := desc[11]
		if pixel != mjpeg && pixel != jpegFormat && pixel != yuyv {
			continue
		}
		supported = true
		for j := uint32(0); j < 1024; j++ {
			size := [11]uint32{j, pixel}
			if ioctl(fd, enumSize, &size) != nil || size[2] != 1 {
				break
			}
			p := image.Pt(int(size[3]), int(size[4]))
			if validSize(p.X, p.Y) && !slices.Contains(d.Sizes, p) {
				d.Sizes = append(d.Sizes, p)
			}
		}
	}
	if !supported {
		return Device{}, ErrNoDevice
	}
	return d, nil
}

func devices() ([]Device, error) {
	paths, err := filepath.Glob("/dev/video[0-9]*")
	if err != nil {
		return nil, err
	}
	var list []Device
	var first error
	for _, path := range paths {
		fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
		if err == nil {
			var d Device
			d, err = probe(fd, path)
			unix.Close(fd)
			if err == nil {
				list = append(list, d)
			}
		}
		if err != nil && err != ErrNoDevice && first == nil {
			first = fmt.Errorf("camera: %s: %w", path, err)
		}
	}
	if len(list) == 0 {
		return nil, first
	}
	return list, nil
}

type v4l2 struct {
	fd        int
	format    videoFormat
	buffers   [][]byte
	streaming bool
}

func open(o Options) (source, error) {
	path := o.DeviceID
	if path == "" {
		list, err := devices()
		if err != nil {
			return nil, err
		}
		if len(list) == 0 {
			return nil, ErrNoDevice
		}
		path = list[0].ID
	}
	num, ok := strings.CutPrefix(path, "/dev/video")
	if _, err := strconv.ParseUint(num, 10, 32); !ok || err != nil {
		return nil, errors.New("camera: invalid V4L2 device ID")
	}
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_NONBLOCK|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, fmt.Errorf("camera: %s: %w", path, err)
	}
	v := &v4l2{fd: fd}
	if err := v.start(o); err != nil {
		v.close()
		return nil, fmt.Errorf("camera: %s: %w", path, err)
	}
	return v, nil
}

func (v *v4l2) start(o Options) error {
	// Prefer compressed USB transport at equal resolution. TRY_FMT may
	// silently substitute an unsupported format or a different resolution.
	best := int64(1 << 62)
	for _, pixel := range []uint32{mjpeg, jpegFormat, yuyv} {
		f := videoFormat{kind: capture, width: uint32(o.Width), height: uint32(o.Height), pixel: pixel}
		if ioctl(v.fd, tryFormat, &f) != nil || f.pixel != pixel || !validSize(int(f.width), int(f.height)) {
			continue
		}
		dx, dy := int64(f.width)-int64(o.Width), int64(f.height)-int64(o.Height)
		if score := dx*dx + dy*dy; score < best {
			best, v.format = score, f
		}
	}
	f := &v.format
	if f.pixel == 0 {
		return errors.New("expected a streaming MJPEG, JPEG or YUYV camera")
	}
	if err := ioctl(v.fd, setFormat, f); err != nil {
		return err
	}
	if !validSize(int(f.width), int(f.height)) || (f.pixel != mjpeg && f.pixel != jpegFormat && f.pixel != yuyv) {
		return errors.New("unsupported negotiated video format")
	}
	req := [5]uint32{4, capture, mmapMemory}
	if err := ioctl(v.fd, requestBuffers, &req); err != nil {
		return err
	}
	if req[0] == 0 || req[0] > 32 {
		return errors.New("invalid capture buffer count")
	}
	for i := uint32(0); i < req[0]; i++ {
		b := videoBuffer{index: i, kind: capture, memory: mmapMemory}
		if err := ioctl(v.fd, queryBuffer, &b); err != nil {
			return err
		}
		if b.length == 0 || b.length > 128<<20 {
			return errors.New("invalid capture buffer size")
		}
		data, err := unix.Mmap(v.fd, int64(b.offset), int(b.length), unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
		if err != nil {
			return err
		}
		v.buffers = append(v.buffers, data)
		if err := ioctl(v.fd, queueBuffer, &b); err != nil {
			return err
		}
	}
	kind := uint32(capture)
	if err := ioctl(v.fd, streamOn, &kind); err != nil {
		return err
	}
	v.streaming = true
	return nil
}

func (v *v4l2) close() {
	if v.streaming {
		kind := uint32(capture)
		ioctl(v.fd, streamOff, &kind)
	}
	for _, data := range v.buffers {
		unix.Munmap(data)
	}
	unix.Close(v.fd)
}

func (v *v4l2) read(ctx context.Context, done <-chan struct{}, dst *image.NRGBA) (*image.NRGBA, error) {
	poll := []unix.PollFd{{Fd: int32(v.fd), Events: unix.POLLIN}}
	deadline := time.Now().Add(5 * time.Second)
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-done:
			return nil, io.ErrClosedPipe
		default:
		}
		if time.Now().After(deadline) {
			return nil, errors.New("camera: capture stalled")
		}
		n, err := unix.Poll(poll, 25)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return nil, err
		}
		if n == 0 {
			continue
		}
		if poll[0].Revents&unix.POLLIN == 0 {
			return nil, errors.New("camera: device disconnected")
		}
		b := videoBuffer{kind: capture, memory: mmapMemory}
		if err := ioctl(v.fd, dequeueBuffer, &b); err != nil {
			if err == unix.EAGAIN {
				continue
			}
			return nil, err
		}
		if b.index >= uint32(len(v.buffers)) || b.used > uint32(len(v.buffers[b.index])) {
			return nil, errors.New("camera: invalid driver buffer")
		}
		var frame *image.NRGBA
		if b.flags&0x40 == 0 && b.used > 0 { // V4L2_BUF_FLAG_ERROR
			data := v.buffers[b.index][:b.used]
			f := v.format
			if f.pixel == yuyv {
				frame, err = decodeYUYV(dst, data, int(f.width), int(f.height), int(max(f.width*2, f.stride)))
			} else {
				frame, err = decodeJPEG(dst, data, int(f.width), int(f.height))
			}
		}
		if queueErr := ioctl(v.fd, queueBuffer, &b); queueErr != nil {
			return nil, queueErr
		}
		if frame != nil || err != nil {
			return frame, err
		}
	}
}
