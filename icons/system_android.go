//go:build cgo && !sdl3

package icons

/*
#include <jni.h>
static JavaVM *vm;
static jclass activity;
static jmethodID lookup;
static void initIcons(JNIEnv *env,jclass cls) {
    if (activity) return;
    (*env)->GetJavaVM(env,&vm);
    activity=(*env)->NewGlobalRef(env,cls);
    lookup=(*env)->GetStaticMethodID(env,cls,"systemIcon","(ILjava/lang/String;I)[I");
}
static int getIcon(int kind,jchar *value,int len,int size,jint *out) {
    if (!vm || !lookup) return 0;
    JNIEnv *env;
    jint status=(*vm)->GetEnv(vm,(void**)&env,JNI_VERSION_1_6);
    if (status==JNI_EDETACHED) {
        if ((*vm)->AttachCurrentThread(vm,&env,NULL)!=JNI_OK) return 0;
    } else if (status!=JNI_OK) return 0;
    jstring text=(*env)->NewString(env,value,len);
    jintArray result=text ? (*env)->CallStaticObjectMethod(env,activity,lookup,kind,text,size) : NULL;
    int ok=!(*env)->ExceptionCheck(env) && result && (*env)->GetArrayLength(env,result)==size*size;
    if (ok) (*env)->GetIntArrayRegion(env,result,0,size*size,out);
    if ((*env)->ExceptionCheck(env)) { (*env)->ExceptionClear(env); ok=0; }
    if (result) (*env)->DeleteLocalRef(env,result);
    if (text) (*env)->DeleteLocalRef(env,text);
    if (status==JNI_EDETACHED) (*vm)->DetachCurrentThread(vm);
    return ok;
}
*/
import "C"

import (
	"image"
	"strings"
	"unicode/utf16"
	"unsafe"

	"github.com/loissascha/goi"
)

//export Java_io_goi_GoiActivity_initIcons
func Java_io_goi_GoiActivity_initIcons(env *C.JNIEnv, cls C.jclass) { C.initIcons(env, cls) }

func init() {
	native = func(q Request) *goi.Icon {
		switch {
		case q.App != "":
			return androidIcon(1, q.App, q.Size)
		case strings.HasPrefix(q.Path, "content://"):
			return androidIcon(3, q.Path, q.Size)
		case q.MIME != "":
			if i := androidIcon(2, q.MIME, q.Size); i != nil {
				return i
			}
		}
		return androidIcon(0, catalog[q.Name].android, q.Size).Symbolic()
	}
}

func androidIcon(kind int, name string, size int) *goi.Icon {
	if name == "" {
		return nil
	}
	data := utf16.Encode([]rune(name))
	buf := make([]C.jint, size*size)
	if C.getIcon(C.int(kind), (*C.jchar)(unsafe.Pointer(&data[0])), C.int(len(data)), C.int(size), &buf[0]) == 0 {
		return nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for j, p := range buf {
		img.Pix[4*j], img.Pix[4*j+1], img.Pix[4*j+2], img.Pix[4*j+3] = byte(p>>16), byte(p>>8), byte(p), byte(p>>24)
	}
	i, _ := goi.NewImageIcon(img)
	return i
}
