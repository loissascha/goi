//go:build !android && !sdl3

package webview

import (
	"encoding/base64"
	"image"
	"strconv"
	"unicode"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/chromium"
	"github.com/loissascha/goi/internal/webhost"
)

const interactive = true

type chrome struct {
	*chromium.Browser
	id   string
	size image.Point
	x, y float32
}

func open(_ *goi.Renderer, id int64, w goi.Waker) (driver, error) {
	b, err := chromium.Start(w.RequestRedraw)
	return &chrome{Browser: b, id: "webview:" + strconv.FormatInt(id, 10)}, err
}
func (b *chrome) hide()  {}
func (b *chrome) close() { b.Close() }

type params = chromium.Params

func (b *chrome) update(u *goi.UI, _ *goi.Renderer, f webhost.Frame, r goi.Rect, p goi.Pointer) State {
	var calls []chromium.Call
	send := func(method string, args params) { calls = append(calls, chromium.Call{Method: method, Params: args}) }
	size := image.Pt(max(1, int(r.W+.5)), max(1, int(r.H+.5)))
	if b.size != size {
		send("Emulation.setDeviceMetricsOverride", params{"width": size.X, "height": size.Y, "mobile": false, "deviceScaleFactor": 1})
		b.size = size
	}
	for _, cmd := range f.Commands {
		switch cmd.Kind {
		case "url":
			send("Page.navigate", params{"url": cmd.Data})
		case "html":
			send("Page.navigate", params{"url": "data:text/html;charset=utf-8;base64," + base64.StdEncoding.EncodeToString([]byte(cmd.Data))})
		case "eval":
			send("Runtime.evaluate", params{"expression": cmd.Data})
		case "back", "forward":
			send(cmd.Kind, nil)
		case "stop":
			send("Page.stopLoading", nil)
		case "reload":
			send("Page.reload", nil)
		}
	}
	if (p.Hovered || p.Held) && (p.X != b.x || p.Y != b.y) {
		send("Input.dispatchMouseEvent", params{"type": "mouseMoved", "x": p.X, "y": p.Y, "buttons": int(p.Buttons & goi.LeftButton)})
		b.x, b.y = p.X, p.Y
	}
	if p.Pressed&goi.LeftButton != 0 {
		send("Input.dispatchMouseEvent", params{"type": "mousePressed", "button": "left", "buttons": 1, "clickCount": 1, "x": p.X, "y": p.Y})
	}
	if p.Released&goi.LeftButton != 0 || p.Cancelled {
		send("Input.dispatchMouseEvent", params{"type": "mouseReleased", "button": "left", "buttons": 0, "clickCount": 1, "x": p.X, "y": p.Y})
	}
	if p.WheelY != 0 || p.WheelX != 0 {
		send("Input.dispatchMouseEvent", params{"type": "mouseWheel", "x": p.WheelAt.X, "y": p.WheelAt.Y, "deltaX": p.WheelX, "deltaY": p.WheelY})
	}
	if u.Focused(b.id) {
		for _, k := range u.KeyEvents() {
			if k.Key > 0 {
				if k.Down && k.Modifiers&(goi.ModCtrl|goi.ModSuper|goi.ModAlt) == 0 {
					ch := k.Key
					if !k.Modifiers.Shift() {
						ch = unicode.ToLower(ch)
					}
					send("Input.insertText", params{"text": string(ch)})
				}
			} else if key, ok := keys[k.Key]; ok {
				kind := "keyUp"
				if k.Down {
					kind = "rawKeyDown"
				}
				send("Input.dispatchKeyEvent", params{"type": kind, "key": key.name, "windowsVirtualKeyCode": key.code})
			}
		}
	}
	b.Submit(calls...)
	state, img := b.Snapshot()
	if img != nil {
		if err := u.DrawImage(img, r, goi.ImageStretch); err != nil {
			state.Err = err
		}
	}
	return state
}

var keys = map[rune]struct {
	name string
	code int
}{
	goi.KeyEnter: {"Enter", 13}, goi.KeyEscape: {"Escape", 27}, goi.KeyDelete: {"Delete", 46},
	goi.KeyBackspace: {"Backspace", 8}, goi.KeyHome: {"Home", 36}, goi.KeyEnd: {"End", 35},
	goi.KeyLeft: {"ArrowLeft", 37}, goi.KeyUp: {"ArrowUp", 38}, goi.KeyRight: {"ArrowRight", 39}, goi.KeyDown: {"ArrowDown", 40},
}
