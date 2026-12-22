//go:build cgo

package camera

/*
#cgo LDFLAGS: -framework AVFoundation -framework CoreVideo -framework CoreMedia -framework Foundation -framework UIKit
#include <stdlib.h>
char *goiCameras(void);
void *goiOpenCamera(unsigned long long token, const char *id, int width, int height);
void goiCloseCamera(void *camera);
*/
import "C"

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"
)

var iosFeeds sync.Map
var iosToken atomic.Uint64

func devices() ([]Device, error) {
	data := C.goiCameras()
	if data == nil {
		return nil, errors.New("camera: build with goi-ios -camera and a usage description")
	}
	defer C.free(unsafe.Pointer(data))
	var list []Device
	if err := json.Unmarshal([]byte(C.GoString(data)), &list); err != nil {
		return nil, err
	}
	return list, nil
}

func open(o Options) (source, error) {
	list, err := devices()
	if err != nil {
		return nil, err
	}
	if len(list) == 0 || strings.IndexByte(o.DeviceID, 0) >= 0 {
		return nil, ErrNoDevice
	}
	id := C.CString(o.DeviceID)
	defer C.free(unsafe.Pointer(id))
	token := iosToken.Add(1)
	f := newFeed()
	iosFeeds.Store(token, f)
	cam := C.goiOpenCamera(C.ulonglong(token), id, C.int(o.Width), C.int(o.Height))
	if cam == nil {
		iosFeeds.Delete(token)
		return nil, ErrNoDevice
	}
	f.stop = func() { iosFeeds.Delete(token); C.goiCloseCamera(cam) }
	return f, nil
}

//export goiCameraFrame
func goiCameraFrame(token C.ulonglong, data unsafe.Pointer, length C.size_t, w, h, stride C.int) {
	v, ok := iosFeeds.Load(uint64(token))
	if !ok {
		return
	}
	f := v.(*feed)
	if data == nil && length == 1 {
		f.fail(errors.New("camera: stopped in background; start preview again"))
		return
	}
	if data == nil || length > 256<<20 {
		f.fail(errors.New("camera: permission denied or capture unavailable"))
		return
	}
	f.bgra(unsafe.Slice((*byte)(data), int(length)), int(w), int(h), int(stride))
}
