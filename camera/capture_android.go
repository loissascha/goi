//go:build cgo

package camera

/*
#include <jni.h>
#include <stdlib.h>
static JavaVM *vm;
static jclass camera;
static jmethodID command;
static void initCamera(JNIEnv *e, jclass cls) {
    (*e)->GetJavaVM(e,&vm);
    camera = (*e)->NewGlobalRef(e,cls);
    command = (*e)->GetStaticMethodID(e,cls,"command","(IJLjava/lang/String;IILjava/nio/ByteBuffer;)I");
}
static int invoke(int op, jlong token, const char *id, int w, int h, void *data, int size) {
    if (!vm || !command) return -10;
    JNIEnv *e;
    int status = (*vm)->GetEnv(vm,(void **)&e,JNI_VERSION_1_6);
    if (status == JNI_EDETACHED) {
        if ((*vm)->AttachCurrentThread(vm,&e,NULL) != JNI_OK) return -1;
    } else if (status != JNI_OK) return -1;
    int result = -1;
    jstring name = (*e)->NewStringUTF(e,id);
    jobject buf = name && data ? (*e)->NewDirectByteBuffer(e,data,size) : NULL;
    if (name && (!data || buf))
        result = (*e)->CallStaticIntMethod(e,camera,command,op,token,name,w,h,buf);
    if ((*e)->ExceptionCheck(e)) {
        (*e)->ExceptionClear(e);
        result = -1;
    }
    if (buf) (*e)->DeleteLocalRef(e,buf);
    if (name) (*e)->DeleteLocalRef(e,name);
    if (status == JNI_EDETACHED) (*vm)->DetachCurrentThread(vm);
    return result;
}
static void *plane(JNIEnv *e,jobject buf,jlong *size) {
    *size = (*e)->GetDirectBufferCapacity(e,buf);
    return (*e)->GetDirectBufferAddress(e,buf);
}
*/
import "C"

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"
)

var androidFeeds sync.Map
var nextToken atomic.Int64

//export Java_io_goi_GoiCamera_init
func Java_io_goi_GoiCamera_init(env *C.JNIEnv, cls C.jclass) { C.initCamera(env, cls) }

func cameraError(code int) error {
	switch code {
	case -2:
		return errors.New("camera: stopped on pause; start again to resume")
	case -3:
		return errors.New("camera: permission denied")
	case -4:
		return errors.New("camera: another capture is active")
	case -5:
		return ErrNoDevice
	case -8:
		return errors.New("camera: disconnected or unavailable")
	case -10:
		return errors.New("camera: build with goi-android -camera")
	}
	return fmt.Errorf("camera: Camera2 error %d", code)
}

//export Java_io_goi_GoiCamera_failure
func Java_io_goi_GoiCamera_failure(env *C.JNIEnv, cls C.jclass, token C.jlong, code C.jint) {
	if v, ok := androidFeeds.Load(int64(token)); ok {
		v.(*feed).fail(cameraError(int(code)))
	}
}

//export Java_io_goi_GoiCamera_frame
func Java_io_goi_GoiCamera_frame(env *C.JNIEnv, _ C.jclass, token C.jlong, w, h, rotation C.jint, y C.jobject, ys C.jint, u, v C.jobject, cs, step C.jint) {
	value, ok := androidFeeds.Load(int64(token))
	if !ok {
		return
	}
	bytes := func(buf C.jobject) []byte {
		var n C.jlong
		p := C.plane(env, buf, &n)
		if p == nil || n <= 0 || n > 128<<20 {
			return nil
		}
		return unsafe.Slice((*byte)(p), int(n))
	}
	value.(*feed).yuv420(int(w), int(h), int(rotation), bytes(y), bytes(u), bytes(v), int(ys), int(cs), int(step))
}

func invoke(op int, token int64, o Options, out []byte) int {
	id := C.CString(o.DeviceID)
	defer C.free(unsafe.Pointer(id))
	return int(C.invoke(C.int(op), C.jlong(token), id, C.int(o.Width), C.int(o.Height), unsafe.Pointer(unsafe.SliceData(out)), C.int(len(out))))
}

func devices() ([]Device, error) {
	buf := make([]byte, 256<<10)
	n := invoke(0, 0, Options{}, buf)
	if n < 0 {
		return nil, cameraError(n)
	}
	var list []Device
	err := json.Unmarshal(buf[:n], &list)
	return list, err
}

func open(o Options) (source, error) {
	if strings.ContainsRune(o.DeviceID, 0) {
		return nil, ErrNoDevice
	}
	token := nextToken.Add(1)
	f := newFeed()
	androidFeeds.Store(token, f)
	if n := invoke(1, token, o, nil); n < 0 {
		androidFeeds.Delete(token)
		return nil, cameraError(n)
	}
	f.stop = func() { androidFeeds.Delete(token); invoke(2, token, Options{}, nil) }
	return f, nil
}
