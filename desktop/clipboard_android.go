//go:build cgo && !sdl3 && !gogpu

package desktop

/*
#include <jni.h>
#include <stdlib.h>

static JavaVM *vm;
static jclass activity;
static jmethodID exchange, documents;
static void initClipboard(JNIEnv *env, jclass cls) {
    (*env)->GetJavaVM(env, &vm);
    activity = (*env)->NewGlobalRef(env, cls);
    exchange = (*env)->GetStaticMethodID(env, cls, "clipboard", "([B)[B");
    documents = (*env)->GetStaticMethodID(env, cls, "documents", "([B)[B");
    if ((*env)->ExceptionCheck(env)) (*env)->ExceptionClear(env); // older builder
}

// A worker may run on a different thread from the Activity. Attach for
// this call only and never share a JNIEnv or a local reference across calls.
static int exchangeData(int doc, void *src, int len, void **out, int limit) {
    jmethodID method = doc ? documents : exchange;
    if (!vm || !method) return -1;
    JNIEnv *env;
    int status = (*vm)->GetEnv(vm, (void **)&env, JNI_VERSION_1_6);
    if (status == JNI_EDETACHED) {
        if ((*vm)->AttachCurrentThread(vm, &env, NULL) != JNI_OK) return -1;
    } else if (status != JNI_OK) return -1;
    int result = -1;
    jbyteArray input = NULL, data = NULL;
    if (len >= 0) {
        input = (*env)->NewByteArray(env, len);
        if (!input) goto done;
        if (len) (*env)->SetByteArrayRegion(env, input, 0, len, src);
        if ((*env)->ExceptionCheck(env)) goto done;
    }
    data = (*env)->CallStaticObjectMethod(env, activity, method, input);
    if ((*env)->ExceptionCheck(env)) goto done;
    if (!data) {
        if (len < 0) result = -2;
        goto done;
    }
    int n = (*env)->GetArrayLength(env, data);
    if (n > limit) goto done;
    if (n) {
        *out = malloc(n);
        if (!*out) goto done;
        (*env)->GetByteArrayRegion(env, data, 0, n, *out);
    }
    result = n;
done:
    if ((*env)->ExceptionCheck(env)) {
        (*env)->ExceptionClear(env);
        result = -1;
    }
    if (input) (*env)->DeleteLocalRef(env, input);
    if (data) (*env)->DeleteLocalRef(env, data);
    if (status == JNI_EDETACHED) (*vm)->DetachCurrentThread(vm);
    return result;
}
*/
import "C"

import (
	"context"
	"unsafe"
)

//export Java_io_goi_GoiActivity_initClipboard
func Java_io_goi_GoiActivity_initClipboard(env *C.JNIEnv, cls C.jclass) {
	C.initClipboard(env, cls)
}

func init() { nativeClipboard = androidClipboard }

func androidClipboard(_ context.Context, mime string, write bool, data []byte) ([]byte, error) {
	if mime != "text/plain;charset=utf-8" {
		return nil, ErrUnsupported
	}
	size := C.int(-1)
	if write {
		size = C.int(len(data))
	}
	return androidExchange(0, data, size, clipboardLimit)
}

func documentExchange(data []byte) ([]byte, error) {
	return androidExchange(1, data, C.int(len(data)), 1<<20)
}

func androidExchange(doc C.int, data []byte, size, limit C.int) ([]byte, error) {
	var out unsafe.Pointer
	n := C.exchangeData(doc, unsafe.Pointer(unsafe.SliceData(data)), size, &out, limit)
	defer C.free(out)
	if n == -2 {
		return nil, ErrClipboardFormat
	}
	if n < 0 {
		return nil, ErrUnavailable
	}
	return C.GoBytes(out, n), nil
}
