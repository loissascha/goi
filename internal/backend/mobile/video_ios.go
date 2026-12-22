//go:build cgo && !gogpu && !sdl3

package mobile

import "C"
import (
	"encoding/json"
	"errors"
	"time"
	"unsafe"

	"github.com/loissascha/goi/internal/backend"
)

// UIKit owns the returned strings and frees them after copying.
//
//export GoiVideoCommand
func GoiVideoCommand(out *C.int) *C.char {
	var v Video
	dispatch(func(w *Window) (bool, error) {
		v = w.video
		if w.backgroundCommand != nil {
			latest := w.backgroundCommand()
			latest.Source, latest.Box, latest.Clip = v.Source, v.Box, v.Clip
			v = latest
		}
		return false, nil
	})
	if v.ID == 0 {
		return nil
	}
	values := unsafe.Slice(out, 16)
	for i, n := range [...]int{int(v.ID), int(v.Serial), int(v.Seek), 0, int(v.Volume*1000 + .5), int(v.Speed*1000 + .5), v.AudioID,
		v.Box.Min.X, v.Box.Min.Y, v.Box.Dx(), v.Box.Dy(), v.Clip.Min.X, v.Clip.Min.Y, v.Clip.Dx(), v.Clip.Dy()} {
		values[i] = C.int(n)
	}
	if v.Play {
		values[3] = 1
	}
	if v.Background {
		values[15] = 1
	}
	return C.CString(v.Source)
}

// Keep background commands independent of drawing. The app can pause,
// close or seek the player while the display link is suspended.
//
//export GoiVideoBackground
func GoiVideoBackground(id, action, position C.int, out *C.int) C.int {
	var v Video
	dispatch(func(w *Window) (bool, error) {
		if w.video.ID == int32(id) && w.backgroundCommand != nil {
			if action != 0 && w.controlVideo != nil {
				w.Input.MediaActivity()
				w.controlVideo(int(action), int(position))
			}
			v = w.backgroundCommand()
			if v.ID == w.video.ID {
				w.video.Serial = v.Serial
			}
		}
		return false, nil
	})
	if v.ID == 0 || !v.Background && action == 0 {
		return 0
	}
	values := unsafe.Slice(out, 5)
	values[0], values[1] = C.int(v.Serial), C.int(v.Seek)
	values[2], values[3] = C.int(v.Volume*1000+.5), C.int(v.Speed*1000+.5)
	if v.Play {
		values[4] = 1
	}
	return 1
}

//export GoiVideoStatus
func GoiVideoStatus(id, serial, flags, position, duration, code C.int) *C.char {
	var caption string
	dispatch(func(w *Window) (bool, error) {
		if w.video.ID == int32(id) && w.video.Serial == int32(serial) && w.reportVideo != nil {
			w.reportVideo(int(flags), int(position), int(duration), int(code))
			if w.video.Subtitles != nil {
				caption, _ = w.video.Subtitles.At(time.Duration(position) * time.Millisecond)
			}
		}
		return false, nil
	})
	if caption == "" {
		return nil
	}
	return C.CString(caption)
}

//export GoiVideoAudio
func GoiVideoAudio(id, selected C.int, data unsafe.Pointer, length C.int) {
	var options []backend.AudioOption
	if length <= 0 || length > 1<<20 || json.Unmarshal(C.GoBytes(data, length), &options) != nil {
		return
	}
	a := backend.AudioSelection{Options: options, Selected: int(selected)}
	if selected < 0 {
		a.Selected = 0
		a.Err = errors.New("video: iOS audio track unavailable")
	}
	dispatch(func(w *Window) (bool, error) {
		if w.video.ID == int32(id) && w.reportAudio != nil {
			w.reportAudio(a)
		}
		return false, nil
	})
}
