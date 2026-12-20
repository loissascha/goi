package sound

import (
	"errors"
	"fmt"
	"syscall/js"
	"time"
	"unsafe"
)

func mediaDevices() (js.Value, error) {
	n := js.Global().Get("navigator")
	if n.Truthy() && n.Get("mediaDevices").Truthy() {
		return n.Get("mediaDevices"), nil
	}
	return js.Undefined(), errors.New("sound: microphone requires a secure browser context")
}

func awaitMedia(p js.Value) (js.Value, error) {
	type result struct {
		value js.Value
		err   error
	}
	done := make(chan result, 1)
	ok := js.FuncOf(func(_ js.Value, args []js.Value) any { done <- result{value: args[0]}; return nil })
	fail := js.FuncOf(func(_ js.Value, args []js.Value) any {
		done <- result{err: fmt.Errorf("sound: media devices: %s", js.Global().Get("String").Invoke(args[0]).String())}
		return nil
	})
	defer ok.Release()
	defer fail.Release()
	p.Call("then", ok, fail)
	r := <-done
	return r.value, r.err
}

func inputDevices() (devices []InputDevice, err error) {
	defer audioError(&err)
	md, err := mediaDevices()
	if err != nil {
		return nil, err
	}
	list, err := awaitMedia(md.Call("enumerateDevices"))
	if err != nil {
		return nil, err
	}
	for i := 0; i < list.Length(); i++ {
		d := list.Index(i)
		if d.Get("kind").String() == "audioinput" && d.Get("deviceId").String() != "" {
			devices = append(devices, InputDevice{ID: d.Get("deviceId").String(), Name: d.Get("label").String()})
		}
	}
	return devices, nil
}

type webInput struct {
	in                                   *Input
	context, stream, node, source, track js.Value
	process, ended                       js.Func
	closed                               bool
	watchdog                             *time.Timer
}

func stopTracks(stream js.Value) {
	tracks := stream.Call("getTracks")
	for i := 0; i < tracks.Length(); i++ {
		tracks.Index(i).Call("stop")
	}
}

func (w *webInput) close() {
	if w.closed {
		return
	}
	w.closed = true
	if w.watchdog != nil {
		w.watchdog.Stop()
	}
	if w.stream.Truthy() {
		stopTracks(w.stream)
	}
	if w.ended.Value.Truthy() {
		w.track.Call("removeEventListener", "ended", w.ended)
		w.ended.Release()
	}
	if w.source.Truthy() {
		w.source.Call("disconnect")
	}
	if w.node.Truthy() {
		w.node.Set("onaudioprocess", js.Null())
		w.node.Call("disconnect")
		w.process.Release()
	}
	w.context.Call("close").Call("catch", js.Global().Get("console").Get("warn"))
}

func (in *Input) openInput(o InputOptions) (stop func(), err error) {
	defer audioError(&err)
	md, err := mediaDevices()
	if err != nil {
		return nil, err
	}
	ctor := js.Global().Get("AudioContext")
	if !ctor.Truthy() {
		return nil, errors.New("sound: Web Audio unavailable")
	}
	w := &webInput{in: in, context: ctor.New(map[string]any{"sampleRate": o.SampleRate})}
	defer func() {
		if stop == nil {
			w.close()
		}
	}()
	if w.context.Get("sampleRate").Int() != o.SampleRate {
		return nil, errors.New("sound: unsupported browser input rate")
	}
	constraints := map[string]any{"channelCount": o.Channels}
	if o.DeviceID != "" {
		constraints["deviceId"] = map[string]any{"exact": o.DeviceID}
	}
	w.context.Call("resume").Call("catch", js.Global().Get("console").Get("warn"))
	p := md.Call("getUserMedia", map[string]any{"audio": constraints})
	go func() {
		stream, err := awaitMedia(p)
		if w.closed {
			if err == nil {
				stopTracks(stream)
			}
			return
		}
		if err == nil {
			err = w.connect(stream, o.Channels)
		}
		if err != nil {
			in.finish(err)
			w.close()
		}
	}()
	return w.close, nil
}

func (w *webInput) connect(stream js.Value, channels int) (err error) {
	defer audioError(&err)
	w.stream = stream
	w.track = stream.Call("getAudioTracks").Index(0)
	w.ended = js.FuncOf(func(js.Value, []js.Value) any {
		w.in.finish(errors.New("sound: browser microphone disconnected"))
		w.close()
		return nil
	})
	w.track.Call("addEventListener", "ended", w.ended)
	w.source = w.context.Call("createMediaStreamSource", stream)
	// The processor's output stays silent. The destination connection keeps
	// the graph running without monitoring the microphone through speakers.
	const frames = 1024
	w.node = w.context.Call("createScriptProcessor", frames, channels, 1)
	plane := make([]float32, frames)
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&plane[0])), frames*4)
	pcm := make([]int16, frames*channels)
	u8 := js.Global().Get("Uint8Array")
	w.process = js.FuncOf(func(_ js.Value, args []js.Value) any {
		w.watchdog.Reset(5 * time.Second)
		buffer := args[0].Get("inputBuffer")
		for c := 0; c < channels; c++ {
			data := buffer.Call("getChannelData", c)
			js.CopyBytesToGo(raw, u8.New(data.Get("buffer"), data.Get("byteOffset"), len(raw)))
			for i, s := range plane {
				pcm[i*channels+c] = int16(max(-32768, min(32767, s*32768)))
			}
		}
		w.in.push(pcm)
		return nil
	})
	w.watchdog = time.AfterFunc(5*time.Second, func() {
		w.in.finish(errors.New("sound: browser audio stalled; restart from a user action"))
		w.close()
	})
	w.node.Set("onaudioprocess", w.process)
	w.source.Call("connect", w.node)
	w.node.Call("connect", w.context.Get("destination"))
	return nil
}
