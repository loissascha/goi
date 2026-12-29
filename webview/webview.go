// Package webview embeds interactive websites and self-contained HTML in Goi.
// Use a View from one window's frame callback. Configure it before Run or
// during layout; like other Goi widgets it is not safe for concurrent use.
package webview

import (
	"errors"
	"net/url"
	"strings"
	"sync/atomic"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/webhost"
)

var ErrUnsupported = errors.New("webview: unsupported window backend")
var ErrClosed = errors.New("webview: closed")

// State describes the last observed main frame. Availability of page
// metadata and history depends on the platform and browser origin policy.
type State = webhost.State

type View struct {
	id      int64
	source  webhost.Command
	pending []webhost.Command
	state   State
	host    driver
	closed  bool
	wake    goi.Waker
}

var serial atomic.Int64

func New() *View             { return &View{id: serial.Add(1)} }
func (v *View) State() State { return v.state }

// Navigate accepts absolute HTTP(S) addresses. This validates the initial
// request only; subsequent navigation is handled by the browser.
func (v *View) Navigate(address string) error {
	if v.closed {
		return ErrClosed
	}
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || strings.ContainsRune(address, 0) {
		return errors.New("webview: expected an absolute HTTP(S) URL")
	}
	v.load("url", address)
	return nil
}

// LoadHTML loads a complete document directly from memory. Scripts run in
// the browser. Use inline assets or absolute URLs for portable results.
func (v *View) LoadHTML(html string) {
	if !v.closed {
		v.load("html", strings.ReplaceAll(html, "\x00", "\uFFFD"))
	}
}

func (v *View) load(kind, data string) {
	v.source = webhost.Command{Kind: kind, Data: data}
	v.pending = []webhost.Command{v.source}
	v.state = State{Loading: true}
	if kind == "url" {
		v.state.URL = data
	}
	v.wake.RequestRedraw()
}

func (v *View) queue(kind, data string) {
	if v.closed {
		return
	}
	v.pending = append(v.pending, webhost.Command{Kind: kind, Data: data})
	v.wake.RequestRedraw()
}
func (v *View) Back()    { v.queue("back", "") }
func (v *View) Forward() { v.queue("forward", "") }
func (v *View) Reload() {
	if v.host == nil && v.source.Kind != "" {
		v.load(v.source.Kind, v.source.Data)
		return
	}
	v.queue("reload", "")
}
func (v *View) Stop() { v.queue("stop", "") }

// Eval runs trusted JavaScript in the current document, without returning a
// result. Wait for navigation to finish first. Never pass secrets or build
// scripts by concatenating untrusted text. Unavailable in sandboxed iframes.
func (v *View) Eval(script string) { v.queue("eval", script) }

// Close permanently retires the view. Native resources are released at
// frame end or window shutdown on the owning UI thread.
func (v *View) Close() {
	v.closed = true
	v.source = webhost.Command{}
	v.pending = nil
	v.state = State{Err: ErrClosed}
	v.wake.RequestRedraw()
}

// View reserves height logical units; zero fills the remaining space.
func (v *View) View(u *goi.UI, height float32) {
	if v.closed {
		return
	}
	if height <= 0 {
		height = u.AvailableHeight()
	}
	v.wake = u.Waker()
	v.layout(u, height)
}
