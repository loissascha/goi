//go:build cgo && !gogpu && !sdl3

package goi

/*
#include <jni.h>
static JavaVM *emojiVM;
static jclass activity;
static jmethodID renderEmoji;
static void initEmoji(JNIEnv *env, jclass cls) {
    (*env)->GetJavaVM(env, &emojiVM);
    activity = (*env)->NewGlobalRef(env, cls);
    renderEmoji = (*env)->GetStaticMethodID(env, cls, "emoji", "(II)[I");
}
static int emojiPixels(jint code, jint size, jint *dst) {
    if (!emojiVM || !renderEmoji) return 0;
    JNIEnv *env;
    jint status = (*emojiVM)->GetEnv(emojiVM, (void **)&env, JNI_VERSION_1_6);
    if (status == JNI_EDETACHED) {
        if ((*emojiVM)->AttachCurrentThread(emojiVM, &env, NULL) != JNI_OK) return 0;
    } else if (status != JNI_OK) return 0;
    jintArray pixels = (*env)->CallStaticObjectMethod(env, activity, renderEmoji, code, size);
    int ok = !(*env)->ExceptionCheck(env) && pixels && (*env)->GetArrayLength(env, pixels) == size*size;
    if (ok) (*env)->GetIntArrayRegion(env, pixels, 0, size*size, dst);
    if ((*env)->ExceptionCheck(env)) {
        (*env)->ExceptionClear(env);
        ok = 0;
    }
    if (pixels) (*env)->DeleteLocalRef(env, pixels);
    if (status == JNI_EDETACHED) (*emojiVM)->DetachCurrentThread(emojiVM);
    return ok;
}
*/
import "C"

import (
	"image"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

//export Java_io_goi_GoiActivity_initEmoji
func Java_io_goi_GoiActivity_initEmoji(env *C.JNIEnv, cls C.jclass) {
	C.initEmoji(env, cls)
}

func init() {
	platformFont = func(f font.Face, size int) font.Face { return &emojiFace{f, size} }
}

// Keep measurement, wrapping and caret placement consistent with the square
// bitmap. This is a per-code-point fallback, not sequence shaping.
type emojiFace struct {
	font.Face
	size int
}

func (f *emojiFace) fallback(r rune) bool {
	if f.size > 256 || r < 0x1f300 || r > 0x1faff {
		return false
	}
	_, ok := f.Face.GlyphAdvance(r)
	return !ok
}

func (f *emojiFace) GlyphAdvance(r rune) (fixed.Int26_6, bool) {
	if f.fallback(r) {
		return fixed.I(f.size), true
	}
	return f.Face.GlyphAdvance(r)
}

func (f *emojiFace) Glyph(dot fixed.Point26_6, r rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	if !f.fallback(r) {
		return f.Face.Glyph(dot, r)
	}
	n := f.size
	argb := make([]C.jint, n*n)
	if C.emojiPixels(C.jint(r), C.jint(n), &argb[0]) == 0 {
		b, m, p, _, _ := f.Face.Glyph(dot, r)
		return b, m, p, fixed.I(n), false
	}
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for i, v := range argb {
		copy(img.Pix[i*4:], []byte{byte(v >> 16), byte(v >> 8), byte(v), byte(v >> 24)})
	}
	top := (f.Metrics().Ascent - f.Metrics().Descent + fixed.I(n)) / 2
	return img.Rect.Add(image.Pt(dot.X.Round(), (dot.Y - top).Round())), img, image.Point{}, fixed.I(n), true
}
