//go:build amd64 && !gogpu && !sdl3

package video

import (
	"math"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Independently decode the language selected by Media Engine. This
// checks the fixture and stream mapping even on a VM without an endpoint.
// It cannot test the audio renderer, mixer, speaker or A/V synchronization.
func checkBeeps(t *testing.T, e *engine, path string, id int) {
	t.Helper()
	for j, stream := range e.streams {
		var selected int32
		if err := check("GetStreamSelection", e.media.call(56, uintptr(stream), uintptr(unsafe.Pointer(&selected)))); err != nil {
			t.Fatal(err)
		}
		if (selected != 0) != (j+1 == id) {
			t.Fatalf("stream %d selected=%d, wanted only track %d", stream, selected, id)
		}
	}
	source, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	createReader := windows.NewLazySystemDLL("mfreadwrite.dll").NewProc("MFCreateSourceReaderFromURL")
	var reader, typ *object
	hr, _, _ := createReader.Call(uintptr(unsafe.Pointer(source)), 0, uintptr(unsafe.Pointer(&reader)))
	must := func(op string, hr uintptr) {
		t.Helper()
		if err := check(op, hr); err != nil {
			t.Fatal(err)
		}
	}
	must("MFCreateSourceReaderFromURL", hr)
	defer reader.release()
	// Source Reader and Media Engine enumerate this MP4 in different
	// orders. Match the confirmed option by its unique language.
	language := guid("00af2180-bdc2-423c-abca-f503593bc121")
	index := uintptr(3)
	for i := range uintptr(3) {
		var v variant
		if int32(reader.call(12, i, uintptr(unsafe.Pointer(&language)), uintptr(unsafe.Pointer(&v)))) < 0 {
			continue
		}
		if v.kind == 31 && windows.UTF16PtrToString((*uint16)(v.value)) == e.audio.Options[id-1].Language {
			index = i
		}
		clearVariant.Call(uintptr(unsafe.Pointer(&v)))
	}
	if index == 3 {
		t.Fatal("missing selected language in Source Reader")
	}
	must("disable streams", reader.call(4, 0xfffffffe, 0))
	must("select audio", reader.call(4, index, 1))
	hr, _, _ = mf.NewProc("MFCreateMediaType").Call(uintptr(unsafe.Pointer(&typ)))
	must("MFCreateMediaType", hr)
	defer typ.release()
	major := guid("48eba18e-f8c9-4687-bf11-0a74c9f96a8f")
	audio := guid("73647561-0000-0010-8000-00aa00389b71")
	sub := guid("f7e34c9a-42e8-4714-b74b-cb29d72c35e5")
	pcm := guid("00000001-0000-0010-8000-00aa00389b71")
	must("audio", typ.call(24, uintptr(unsafe.Pointer(&major)), uintptr(unsafe.Pointer(&audio))))
	must("PCM", typ.call(24, uintptr(unsafe.Pointer(&sub)), uintptr(unsafe.Pointer(&pcm))))
	must("SetCurrentMediaType", reader.call(7, index, 0, uintptr(unsafe.Pointer(typ))))
	var current *object
	must("GetCurrentMediaType", reader.call(6, index, uintptr(unsafe.Pointer(&current))))
	defer current.release()
	for key, want := range map[string]uint32{
		"5faeeae7-0290-4c31-9e8a-c534f68d9dba": 44100,
		"37e48bf5-645e-4c5b-89de-ada9e29b696a": 1,
		"f2deb57f-40fa-4764-aa33-ed4f2d1ff669": 16,
	} {
		k := guid(key)
		var got uint32
		must("PCM format", current.call(7, uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&got))))
		if got != want {
			t.Fatalf("PCM format %s: got %d want %d", key, got, want)
		}
	}
	var data []int16
	for i := 0; i < 150 && len(data) < 2*44100; i++ {
		var sample *object
		var flags uint32
		must("ReadSample", reader.call(9, index, 0, 0, uintptr(unsafe.Pointer(&flags)), 0, uintptr(unsafe.Pointer(&sample))))
		if sample == nil {
			if flags&2 != 0 {
				break
			}
			continue
		}
		var buf *object
		hr = sample.call(41, uintptr(unsafe.Pointer(&buf)))
		sample.release()
		must("ConvertToContiguousBuffer", hr)
		var p *int16
		var n uint32
		hr = buf.call(3, uintptr(unsafe.Pointer(&p)), 0, uintptr(unsafe.Pointer(&n)))
		if int32(hr) >= 0 {
			data = append(data, unsafe.Slice(p, n/2)...)
			buf.call(4)
		}
		buf.release()
		must("Lock", hr)
	}
	if len(data) < 2*44100 {
		t.Fatal("short decoded clip")
	}
	// Use a complete second away from AAC priming. Measure peak sinusoidal
	// amplitude in the first beep, the second beep slot and the quiet tail.
	level := func(ms, hz int) float64 {
		var x, y float64
		start := 44100 + ms*44100/1000
		const n = 1764
		for i, s := range data[start : start+n] {
			sin, cos := math.Sincos(2 * math.Pi * float64(i*hz) / 44100)
			x += sin * float64(s)
			y += cos * float64(s)
		}
		return 2 * math.Hypot(x, y) / (n * 32768)
	}
	high, low, second := level(25, 660), level(25, 330), level(185, 330)
	t.Logf("track %d, MF stream %d: 660 Hz %.4f, 330 Hz %.4f, second 330 Hz %.4f", id, index, high, low, second)
	if id == 1 && (high < .01 || low > .003 || second > .003) || id == 2 && (low < .01 || high > .003 || second < .01) || level(500, 330) > .003 || level(500, 660) > .003 {
		t.Fatal("unexpected decoded beep pattern")
	}
}
