//go:build !ios

package camera

import (
	"bytes"
	"errors"
	"image"
	"runtime"
	"sync"
	"time"
	"unsafe"
)

const framework = "/System/Library/Frameworks/"
const bgra32 = 0x42475241

var loadMac = sync.OnceValue(bindMac)
var delegateClass uintptr
var delegates sync.Map
var presets = []struct {
	name string
	w, h int
}{
	{"AVCaptureSessionPreset320x240", 320, 240},
	{"AVCaptureSessionPreset640x480", 640, 480},
	{"AVCaptureSessionPreset1280x720", 1280, 720},
	{"AVCaptureSessionPreset1920x1080", 1920, 1080},
	{"AVCaptureSessionPreset3840x2160", 3840, 2160},
}

func bindMac() error {
	for _, lib := range []struct {
		path  string
		names []string
	}{
		{"/usr/lib/libobjc.A.dylib", []string{"objc_getClass", "sel_registerName", "objc_msgSend", "objc_allocateClassPair", "objc_registerClassPair", "class_addMethod"}},
		{"/usr/lib/libSystem.B.dylib", []string{"dispatch_queue_create", "dispatch_release"}},
		{framework + "CoreFoundation.framework/CoreFoundation", []string{"CFStringGetCString"}},
		{framework + "CoreMedia.framework/CoreMedia", []string{"CMSampleBufferGetImageBuffer"}},
		{framework + "CoreVideo.framework/CoreVideo", []string{"CVPixelBufferLockBaseAddress", "CVPixelBufferUnlockBaseAddress", "CVPixelBufferGetWidth", "CVPixelBufferGetHeight", "CVPixelBufferGetBytesPerRow", "CVPixelBufferGetBaseAddress", "CVPixelBufferGetPixelFormatType", "kCVPixelBufferPixelFormatTypeKey"}},
	} {
		if err := loadSymbols(lib.path, lib.names...); err != nil {
			return err
		}
	}
	names := []string{"AVMediaTypeVideo"}
	for _, p := range presets {
		names = append(names, p.name)
	}
	if err := loadSymbols(framework+"AVFoundation.framework/AVFoundation", names...); err != nil {
		return err
	}
	delegateClass = native("objc_allocateClassPair", class("NSObject"), cstring("GoiCameraFrameDelegate"), 0)
	if delegateClass == 0 {
		return errors.New("camera: could not allocate video delegate class")
	}
	sel := selector("captureOutput:didOutputSampleBuffer:fromConnection:")
	if native("class_addMethod", delegateClass, sel, frameCallback(), cstring("v@:@@@"))&255 == 0 {
		return errors.New("camera: could not install video delegate")
	}
	native("objc_registerClassPair", delegateClass)
	return nil
}

// Only for addresses supplied by the Objective-C runtime and Core Video.
func nativePointer(address uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&address))
}

var stringsCache sync.Map

func cstring(s string) uintptr {
	p, ok := stringsCache.Load(s)
	if !ok {
		p, _ = stringsCache.LoadOrStore(s, append([]byte(s), 0))
	}
	return uintptr(unsafe.Pointer(&p.([]byte)[0]))
}
func class(name string) uintptr { return native("objc_getClass", cstring(name)) }
func selector(s string) uintptr { return native("sel_registerName", cstring(s)) }
func send(obj uintptr, method string, args ...uintptr) uintptr {
	return native("objc_msgSend", append([]uintptr{obj, selector(method)}, args...)...)
}
func nsString(s string) uintptr { return send(class("NSString"), "stringWithUTF8String:", cstring(s)) }
func goString(obj uintptr) string {
	var buf [4096]byte
	if obj == 0 || native("CFStringGetCString", obj, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0x08000100)&255 == 0 {
		return ""
	}
	return string(buf[:bytes.IndexByte(buf[:], 0)])
}

// AVFoundation returns autoreleased objects. Keep a pool around each complete
// enumeration/session and drain it on the thread that created it.
func macThread(run func() error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := loadMac(); err != nil {
		return err
	}
	pool := send(class("NSAutoreleasePool"), "new")
	defer send(pool, "drain")
	return run()
}

func cameras() uintptr {
	return send(class("AVCaptureDevice"), "devicesWithMediaType:", constant("AVMediaTypeVideo"))
}

func devices() ([]Device, error) {
	var list []Device
	err := macThread(func() error {
		all := cameras()
		for i, n := uintptr(0), send(all, "count"); i < n; i++ {
			dev := send(all, "objectAtIndex:", i)
			d := Device{ID: goString(send(dev, "uniqueID")), Name: goString(send(dev, "localizedName"))}
			if d.ID == "" {
				continue
			}
			for _, p := range presets {
				if send(dev, "supportsAVCaptureSessionPreset:", constant(p.name))&255 != 0 {
					d.Sizes = append(d.Sizes, image.Pt(p.w, p.h))
				}
			}
			list = append(list, d)
		}
		return nil
	})
	return list, err
}

func open(o Options) (source, error) {
	f := newFeed()
	stop, done := make(chan struct{}), make(chan struct{})
	f.stop = func() { close(stop); <-done }
	go func() {
		defer close(done)
		err := macThread(func() error { return captureMac(f, o, stop) })
		if err != nil {
			f.fail(err)
		}
	}()
	return f, nil
}

func captureMac(f *feed, o Options, stop <-chan struct{}) error {
	bundle := send(class("NSBundle"), "mainBundle")
	if send(bundle, "objectForInfoDictionaryKey:", nsString("NSCameraUsageDescription")) == 0 {
		return errors.New("camera: include NSCameraUsageDescription using goi-bundle -camera")
	}
	video := constant("AVMediaTypeVideo")
	deviceClass := class("AVCaptureDevice")
	status := send(deviceClass, "authorizationStatusForMediaType:", video)
	if status == 1 || status == 2 {
		return errors.New("camera: access denied in macOS privacy settings")
	}
	var device uintptr
	if o.DeviceID == "" {
		device = send(deviceClass, "defaultDeviceWithMediaType:", video)
	} else {
		all := cameras()
		for i, n := uintptr(0), send(all, "count"); i < n; i++ {
			d := send(all, "objectAtIndex:", i)
			if goString(send(d, "uniqueID")) == o.DeviceID {
				device = d
				break
			}
		}
	}
	if device == 0 {
		return ErrNoDevice
	}
	select {
	case <-stop:
		return nil
	default:
	}
	input := send(class("AVCaptureDeviceInput"), "deviceInputWithDevice:error:", device, 0)
	session := send(class("AVCaptureSession"), "new")
	defer send(session, "release")
	if input == 0 || send(session, "canAddInput:", input)&255 == 0 {
		return errors.New("camera: cannot open AVFoundation device input")
	}
	send(session, "addInput:", input)
	output := send(class("AVCaptureVideoDataOutput"), "new")
	defer send(output, "release")
	format := send(class("NSNumber"), "numberWithUnsignedInt:", bgra32)
	settings := send(class("NSDictionary"), "dictionaryWithObject:forKey:", format, constant("kCVPixelBufferPixelFormatTypeKey"))
	send(output, "setVideoSettings:", settings)
	send(output, "setAlwaysDiscardsLateVideoFrames:", 1)
	if output == 0 || send(session, "canAddOutput:", output)&255 == 0 {
		return errors.New("camera: cannot add AVFoundation video output")
	}
	send(session, "addOutput:", output)
	var preset uintptr
	best := int64(1 << 62)
	for _, p := range presets {
		key := constant(p.name)
		dx, dy := int64(o.Width-p.w), int64(o.Height-p.h)
		if d := dx*dx + dy*dy; d < best && send(session, "canSetSessionPreset:", key)&255 != 0 {
			best, preset = d, key
		}
	}
	if preset != 0 {
		send(session, "setSessionPreset:", preset)
	}
	delegate := send(delegateClass, "new")
	defer send(delegate, "release")
	queue := native("dispatch_queue_create", cstring("io.goi.camera"), 0)
	if queue == 0 || delegate == 0 {
		return errors.New("camera: cannot create video delivery queue")
	}
	defer native("dispatch_release", queue)
	send(output, "setSampleBufferDelegate:queue:", delegate, queue)
	defer send(output, "setSampleBufferDelegate:queue:", 0, 0)
	send(session, "startRunning")
	defer send(session, "stopRunning")
	// Creating the device input requests permission on first use. Some
	// systems deliver black frames until the prompt has been answered.
	for status == 0 {
		select {
		case <-stop:
			return nil
		case <-time.After(100 * time.Millisecond):
			status = send(deviceClass, "authorizationStatusForMediaType:", video)
		}
	}
	if status != 3 {
		return errors.New("camera: access denied in macOS privacy settings")
	}
	if send(session, "isRunning")&255 == 0 {
		return errors.New("camera: AVFoundation session failed to start")
	}
	delegates.Store(delegate, f)
	defer delegates.Delete(delegate)
	<-stop
	return nil
}

func macFrame(self, _, _, sample, _ uintptr) {
	entry, ok := delegates.Load(self)
	if !ok {
		return
	}
	f := entry.(*feed)
	buf := native("CMSampleBufferGetImageBuffer", sample)
	if buf == 0 {
		return
	}
	if uint32(native("CVPixelBufferGetPixelFormatType", buf)) != bgra32 {
		f.fail(errors.New("camera: unexpected AVFoundation pixel format"))
		return
	}
	if int32(native("CVPixelBufferLockBaseAddress", buf, 1)) != 0 {
		return
	}
	defer native("CVPixelBufferUnlockBaseAddress", buf, 1)
	w, h := int(native("CVPixelBufferGetWidth", buf)), int(native("CVPixelBufferGetHeight", buf))
	stride := int(native("CVPixelBufferGetBytesPerRow", buf))
	base := nativePointer(native("CVPixelBufferGetBaseAddress", buf))
	if base == nil || !validSize(w, h) || stride < w*4 || stride > 1<<20 {
		f.fail(errors.New("camera: invalid Core Video buffer"))
		return
	}
	f.bgra(unsafe.Slice((*byte)(base), h*stride), w, h, stride)
}
