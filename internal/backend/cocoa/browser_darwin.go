//go:build !ios && !sdl3

package cocoa

import (
	"errors"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/loissascha/goi/internal/webhost"
)

type Browser struct {
	window               *Window
	mask, view, delegate id
	clip, box            rect
	err                  error
}

func (w *Window) browserFocused() bool {
	responder := msg(w.obj, "firstResponder")
	if !objc.Send[bool](responder, sel("isKindOfClass:"), class("NSView")) {
		return false
	}
	for _, b := range w.browsers {
		if objc.Send[bool](responder, sel("isDescendantOf:"), b.mask) {
			return true
		}
	}
	return false
}

func navigationFailed(_ id, _ objc.SEL, view, navigation, err id) {
	if w := windows[msg(view, "window")]; w != nil {
		if b := w.browsers[view]; b != nil && int(msg(err, "code")) != -999 {
			b.err = errors.New(text(msg(err, "localizedDescription")))
		}
	}
}

var loadWebKit = sync.OnceValues(func() (id, error) {
	if _, err := purego.Dlopen("/System/Library/Frameworks/WebKit.framework/WebKit", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		return 0, err
	}
	c, err := objc.RegisterClass("GoiWebDelegate", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("webView:didFailProvisionalNavigation:withError:"), Fn: navigationFailed},
		{Cmd: sel("webView:didFailNavigation:withError:"), Fn: navigationFailed},
		{Cmd: sel("webView:didStartProvisionalNavigation:"), Fn: func(_ id, _ objc.SEL, view, nav id) {
			if w := windows[msg(view, "window")]; w != nil {
				if b := w.browsers[view]; b != nil {
					b.err = nil
				}
			}
		}},
	})
	return id(c), err
})

func (w *Window) NewBrowser() (*Browser, error) {
	c, err := loadWebKit()
	if err != nil {
		return nil, err
	}
	config := msg(class("WKWebViewConfiguration"), "new")
	view := msg(msg(class("WKWebView"), "alloc"), "initWithFrame:configuration:", rect{}, config)
	msg(config, "release")
	if view == 0 {
		return nil, errors.New("webview: WKWebView unavailable")
	}
	b := &Browser{window: w, view: view, mask: msg(class("NSView"), "new"), delegate: msg(c, "new")}
	msg(view, "setNavigationDelegate:", b.delegate)
	msg(b.mask, "setWantsLayer:", true)
	msg(msg(b.mask, "layer"), "setMasksToBounds:", true)
	msg(b.mask, "addSubview:", view)
	msg(w.view, "addSubview:", b.mask)
	if w.browsers == nil {
		w.browsers = make(map[id]*Browser)
	}
	w.browsers[view] = b
	return b, nil
}

func (b *Browser) Hide() {
	if b.clip == (rect{}) {
		return
	}
	b.clip = rect{}
	msg(b.mask, "setHidden:", true)
}

func (b *Browser) Close() {
	delete(b.window.browsers, b.view)
	msg(b.view, "setNavigationDelegate:", 0)
	msg(b.view, "stopLoading")
	msg(b.mask, "removeFromSuperview")
	msg(b.view, "release")
	msg(b.mask, "release")
	msg(b.delegate, "release")
}

func (b *Browser) Update(f webhost.Frame) webhost.State {
	v := b.view
	frame := &b.window.video
	s := frame.scale
	c, r := f.Clip, f.Box
	clip := rect{float64(c.Min.X) / s, frame.height - float64(frame.top+c.Max.Y)/s, float64(c.Dx()) / s, float64(c.Dy()) / s}
	box := rect{float64(r.Min.X-c.Min.X) / s, float64(c.Max.Y-r.Max.Y) / s, float64(r.Dx()) / s, float64(r.Dy()) / s}
	if clip != b.clip || box != b.box {
		b.clip, b.box = clip, box
		msg(b.mask, "setFrame:", clip)
		msg(v, "setFrame:", box)
		msg(b.mask, "setHidden:", false)
	}
	for _, cmd := range f.Commands {
		switch cmd.Kind {
		case "url":
			u := msg(class("NSURL"), "URLWithString:", str(cmd.Data))
			if u == 0 {
				b.err = errors.New("webview: invalid URL")
				continue
			}
			msg(v, "loadRequest:", msg(class("NSURLRequest"), "requestWithURL:", u))
		case "html":
			msg(v, "loadHTMLString:baseURL:", str(cmd.Data), 0)
		case "back":
			msg(v, "goBack")
		case "forward":
			msg(v, "goForward")
		case "reload":
			msg(v, "reload")
		case "stop":
			msg(v, "stopLoading")
		case "eval":
			msg(v, "evaluateJavaScript:completionHandler:", str(cmd.Data), 0)
		}
	}
	return webhost.State{Title: text(msg(v, "title")), URL: text(msg(msg(v, "URL"), "absoluteString")), Loading: flag(v, "isLoading"), CanGoBack: flag(v, "canGoBack"), CanGoForward: flag(v, "canGoForward"), Err: b.err}
}
