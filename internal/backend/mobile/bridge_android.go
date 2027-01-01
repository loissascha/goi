//go:build cgo && !sdl3

package mobile

/*
#cgo LDFLAGS: -ljnigraphics
#include <jni.h>
#include <android/bitmap.h>
static void setHandles(JNIEnv *env, jintArray dst, jint *values) {
    (*env)->SetIntArrayRegion(env, dst, 0, 7, values);
}
static jbyteArray videoData(JNIEnv *env, jintArray dst, jint *values, jint count, void *src, jint n) {
    if (count) (*env)->SetIntArrayRegion(env, dst, 0, count, values);
    jbyteArray data = (*env)->NewByteArray(env, n);
    if (data && n) (*env)->SetByteArrayRegion(env, data, 0, n, src);
    return data;
}
static jstring previewText(JNIEnv *env, jintArray selection, jint anchor, jint cursor, jchar *text, jsize length) {
    jint positions[] = {anchor, cursor};
    (*env)->SetIntArrayRegion(env, selection, 0, 2, positions);
    return (*env)->NewString(env, text, length);
}
static int textLength(JNIEnv *env, jbyteArray str) {
    return (*env)->GetArrayLength(env, str);
}
static void textCopy(JNIEnv *env, jbyteArray str, int n, void *dst) {
    (*env)->GetByteArrayRegion(env, str, 0, n, dst);
}
*/
import "C"

import (
	"encoding/json"
	"errors"
	"image"
	"math"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/loissascha/goi/internal/a11y"
	"github.com/loissascha/goi/internal/backend"
)

// Accessed only from the Android UI thread after synchronous frame delivery.
var readerScale C.jfloat
var androidEditor string

//export Java_io_goi_GoiActivity_accessibility
func Java_io_goi_GoiActivity_accessibility(env *C.JNIEnv, cls C.jclass, force C.jboolean) C.jbyteArray {
	data := a11y.MobileSnapshot(force != 0)
	if len(data) == 0 {
		return 0
	}
	return C.videoData(env, 0, nil, 0, unsafe.Pointer(unsafe.SliceData(data)), C.jint(len(data)))
}

//export Java_io_goi_GoiActivity_accessibilityScale
func Java_io_goi_GoiActivity_accessibilityScale(env *C.JNIEnv, cls C.jclass) C.jfloat {
	return readerScale
}

//export Java_io_goi_GoiActivity_accessibilityAction
func Java_io_goi_GoiActivity_accessibilityAction(env *C.JNIEnv, cls C.jclass, key C.jbyteArray, action C.jint) C.jboolean {
	actions := [...]string{"focus", "activate", "increment", "decrement"}
	if key == 0 || action < 0 || int(action) >= len(actions) {
		return 0
	}
	n := C.textLength(env, key)
	buf := make([]byte, n)
	if n > 0 {
		C.textCopy(env, key, n, unsafe.Pointer(&buf[0]))
	}
	if a11y.MobileAction(string(buf), actions[action]) {
		return 1
	}
	return 0
}

//export Java_io_goi_GoiActivity_waitRedraw
func Java_io_goi_GoiActivity_waitRedraw(env *C.JNIEnv, cls C.jclass) { <-redraw }

//export Java_io_goi_GoiBrowser_frames
func Java_io_goi_GoiBrowser_frames(env *C.JNIEnv, cls C.jclass, reset C.jboolean) C.jbyteArray {
	data := browserFrames(reset != 0)
	return C.videoData(env, 0, nil, 0, unsafe.Pointer(unsafe.SliceData(data)), C.jint(len(data)))
}

//export Java_io_goi_GoiBrowser_report
func Java_io_goi_GoiBrowser_report(env *C.JNIEnv, cls C.jclass, data C.jbyteArray) {
	n := C.textLength(env, data)
	buf := make([]byte, n)
	C.textCopy(env, data, n, unsafe.Pointer(unsafe.SliceData(buf)))
	browserReport(buf)
}

//export Java_io_goi_GoiVideo_command
func Java_io_goi_GoiVideo_command(env *C.JNIEnv, cls C.jclass, dst C.jintArray, hidden C.jboolean) C.jbyteArray {
	var v Video
	dispatch(func(w *Window) (bool, error) {
		v = w.video
		if hidden != 0 && w.backgroundCommand != nil {
			v = w.backgroundCommand()
		}
		return false, nil
	})
	values := [17]C.jint{C.jint(v.ID), 0, C.jint(v.Seek), C.jint(v.Serial),
		C.jint(v.Box.Min.X), C.jint(v.Box.Min.Y), C.jint(v.Box.Max.X), C.jint(v.Box.Max.Y),
		C.jint(v.Clip.Min.X), C.jint(v.Clip.Min.Y), C.jint(v.Clip.Max.X), C.jint(v.Clip.Max.Y)}
	if v.Play {
		values[1] = 1
	}
	if v.Subtitles != nil {
		values[12] = 1
	}
	values[13], values[14] = C.jint(v.Volume*1000+.5), C.jint(v.Speed*1000+.5)
	values[15] = C.jint(v.AudioID)
	if v.Background {
		values[16] = 1
	}
	return C.videoData(env, dst, &values[0], C.jint(len(values)), unsafe.Pointer(unsafe.StringData(v.Source)), C.jint(len(v.Source)))
}

//export Java_io_goi_GoiVideo_audioTracks
func Java_io_goi_GoiVideo_audioTracks(env *C.JNIEnv, cls C.jclass, id, selected C.jint, failed C.jboolean, data C.jbyteArray) {
	n := C.textLength(env, data)
	buf := make([]byte, n)
	C.textCopy(env, data, n, unsafe.Pointer(unsafe.SliceData(buf)))
	var languages []string
	if json.Unmarshal(buf, &languages) != nil {
		return
	}
	a := backend.AudioSelection{Selected: int(selected)}
	for _, lang := range languages {
		a.Options = append(a.Options, backend.AudioOption{Language: lang})
	}
	if failed != 0 {
		a.Err = errors.New("video: Android audio track unavailable")
	}
	dispatch(func(w *Window) (bool, error) {
		if w.video.ID == int32(id) && w.reportAudio != nil {
			w.reportAudio(a)
		}
		return false, nil
	})
}

//export Java_io_goi_GoiVideo_subtitle
func Java_io_goi_GoiVideo_subtitle(env *C.JNIEnv, cls C.jclass, id, position C.jint, delay C.jintArray) C.jbyteArray {
	var text string
	var next time.Duration
	dispatch(func(w *Window) (bool, error) {
		if w.video.ID == int32(id) {
			text, next = w.video.Subtitles.At(time.Duration(position) * time.Millisecond)
		}
		return false, nil
	})
	ms := C.jint(min(250, next.Milliseconds()))
	return C.videoData(env, delay, &ms, 1, unsafe.Pointer(unsafe.StringData(text)), C.jint(len(text)))
}

//export Java_io_goi_GoiVideo_transport
func Java_io_goi_GoiVideo_transport(env *C.JNIEnv, cls C.jclass, id, action, position C.jint) {
	dispatch(func(w *Window) (bool, error) {
		if w.video.ID == int32(id) && w.controlVideo != nil {
			w.Input.MediaActivity()
			w.controlVideo(int(action), int(position))
		}
		return false, nil
	})
}

//export Java_io_goi_GoiVideo_status
func Java_io_goi_GoiVideo_status(env *C.JNIEnv, cls C.jclass, id, flags, position, duration, code C.jint) {
	dispatch(func(w *Window) (bool, error) {
		if w.video.ID == int32(id) && w.reportVideo != nil {
			w.reportVideo(int(flags), int(position), int(duration), int(code))
		}
		return false, nil
	})
}

//export Java_io_goi_GoiActivity_event
func Java_io_goi_GoiActivity_event(env *C.JNIEnv, cls C.jclass, kind, id C.jint, x, y C.jfloat, bytes C.jbyteArray) C.jboolean {
	var text string
	if bytes != 0 {
		n := C.textLength(env, bytes)
		if n > 0 {
			b := make([]byte, n)
			C.textCopy(env, bytes, n, unsafe.Pointer(&b[0]))
			text = string(b)
		}
	}
	if kind == 15 {
		receiveURL(text)
		return 0
	}
	var fling C.jboolean
	dispatch(func(w *Window) (bool, error) {
		switch kind {
		case 13: // Android release: taps, pinch and direct controls still need pointerup.
			if w.touch.ReleaseScroll(&w.Config, int(id), float32(x), float32(y)) {
				fling = 1
				return false, nil
			}
			kind = 1
		case 14:
			w.touch.ScrollBy(&w.Config, float32(x), float32(y))
			return false, nil
		}
		return w.event(int(kind), int(id), float32(x), float32(y), text)
	})
	return fling
}

//export Java_io_goi_GoiActivity_deleteSurrounding
func Java_io_goi_GoiActivity_deleteSurrounding(env *C.JNIEnv, cls C.jclass, before, after C.jint, codePoints C.jboolean) {
	dispatch(func(w *Window) (bool, error) {
		w.Input.DeleteSurrounding(int(before), int(after), codePoints != 0)
		return false, nil
	})
}

//export Java_io_goi_GoiActivity_editorText
func Java_io_goi_GoiActivity_editorText(env *C.JNIEnv, cls C.jclass, selection C.jintArray) C.jstring {
	var p backend.EditorText
	dispatch(func(w *Window) (bool, error) {
		p = w.preview
		return false, nil
	})
	units := make([]uint16, 0, len(p.Text)+1)
	var anchor, cursor C.jint
	for i, r := range p.Text {
		units = utf16.AppendRune(units, r)
		if i < p.Anchor {
			anchor = C.jint(len(units))
		}
		if i < p.Cursor {
			cursor = C.jint(len(units))
		}
	}
	return C.previewText(env, selection, anchor, cursor, (*C.jchar)(unsafe.Pointer(unsafe.SliceData(units))), C.jsize(len(units)))
}

//export Java_io_goi_GoiActivity_draw
func Java_io_goi_GoiActivity_draw(env *C.JNIEnv, cls C.jclass, bitmap C.jobject, density C.jfloat, fresh, focused C.jboolean, handles C.jintArray) C.jint {
	var info C.AndroidBitmapInfo
	var pixels unsafe.Pointer
	if C.AndroidBitmap_getInfo(env, bitmap, &info) != 0 || info.format != C.ANDROID_BITMAP_FORMAT_RGBA_8888 || density <= 0 || uint64(info.height)*uint64(info.stride) > 256<<20 {
		return -1
	}
	if C.AndroidBitmap_lockPixels(env, bitmap, &pixels) != 0 {
		return -1
	}
	defer C.AndroidBitmap_unlockPixels(env, bitmap)
	dst := &image.RGBA{Rect: image.Rect(0, 0, int(info.width), int(info.height)), Stride: int(info.stride), Pix: unsafe.Slice((*byte)(pixels), int(info.height)*int(info.stride))}
	var flags int
	var coords [7]C.jint
	dispatch(func(w *Window) (bool, error) {
		var closed bool
		var err error
		flags, closed, err = w.frame(dst, float32(density), fresh != 0, focused != 0, time.Now())
		readerScale = C.jfloat(w.Scale) * density
		if w.Input.EditorID != nil {
			// Two adjacent fields can have identical keyboard options.
			// Invalidate the previous InputConnection and its draft anyway.
			id, _ := w.Input.EditorID()
			if androidEditor != id {
				flags |= 1 << 16
				androidEditor = id
			}
		}
		h := w.Input.TextHandles()
		if h.Selected {
			coords[0] |= 1
		}
		if h.HasText {
			coords[0] |= 2
		}
		if h.Password {
			coords[0] |= 4
		}
		if h.ReadOnly {
			coords[0] |= 8
		}
		for i, p := range [2][3]float32{h.Start, h.End} {
			for j, v := range p {
				coords[1+i*3+j] = C.jint(math.Round(float64(v * w.Scale * float32(density))))
			}
		}
		return closed, err
	})
	C.setHandles(env, handles, &coords[0])
	return C.jint(flags &^ pixelsChanged)
}
