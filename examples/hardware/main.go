// Command hardware combines mobile device checks under one application ID.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/examples/internal/webcam"
	"github.com/loissascha/goi/storage"
	"github.com/loissascha/goi/webview"
)

const appID = "io.github.loissascha.goi.hardware"

var checks = []struct{ title, hint string }{
	{"Touch & rotation", "Drag the dot. Pinch inside the box to resize the dot, or outside to zoom the page. Rotate and scroll to the last row."},
	{"Text & clipboard", "Type, select, copy and paste. Try emoji, rotate with the keyboard open, go Home and return."},
	{"Files & sharing", "Export this sample, reopen it in Files, then share it. Open replaces the sample."},
	{"Network", "Check HTTPS online, try again offline, then reconnect and retry."},
	{"Speaker & streaming", "Start at low volume. Try both sources, headphones, Home and lock with background audio on and off."},
	{"Microphone", "Speak and watch the level. Stop and restart. Samples are never saved or played."},
	{"Camera", "Try each lens and rotate. Stop before switching. Check release on Home and restart."},
	{"Video", "Load the clip, play, seek, switch audio and captions. Try Home and Control Center."},
	{"Accessibility", "Use VoiceOver, adjust the slider and toggle contrast. Try larger system text and a controller."},
	{"Pen & pointer", "Press and drag. Check pressure, tilt and eraser reporting where supported."},
	{"Multiple displays", "Move the window between monitors. Compare size, scale and cursor tracking."},
	{"Storage", "Write a probe to application storage, restart and read it again."},
	{"Notifications", "Send one notification. Check delivery or a useful permission error."},
	{"WebView", "Open an offline page and press its button. Check that the message changes."},
}

type resultStore interface {
	Get(context.Context, string) ([]byte, error)
	Put(context.Context, string, []byte) error
}

type lab struct {
	revision, renderer, backend    string
	scale                          float32
	browser                        *webview.View
	pen                            goi.PenState
	page                           int // zero is the test list
	results                        map[string]string
	store                          resultStore
	writing                        chan error
	dirty, readOnly                bool
	saveStatus                     string
	cleanup                        func()
	camera                         func(*goi.UI)
	msg                            string
	task                           chan result
	cancel                         context.CancelFunc
	draft, sample, field, password string
	point                          goi.Point
	size, adjustment               float32
	contrast, full                 bool
	media
}

func newLab() *lab {
	a := &lab{results: map[string]string{}, store: storage.Persistent(appID), sample: "Hello from Goi!\nGrüße aus Österreich.", draft: "Select this word: café\n日本語 · 한글 · 🍎", size: 36, adjustment: .5}
	a.volume = .15
	a.revision = "unknown"
	if info, ok := debug.ReadBuildInfo(); ok {
		a.revision = info.Main.Version
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" {
				a.revision = s.Value
			}
		}
	}
	a.backend = goi.Backend
	return a
}

func (a *lab) load() {
	b, err := a.store.Get(context.Background(), "checks")
	if errors.Is(err, storage.ErrNotFound) {
		return
	}
	var saved map[string]string
	if err != nil || json.Unmarshal(b, &saved) != nil || saved == nil {
		a.readOnly = true
		a.saveStatus = "Could not load results. Changes stay in memory."
		return
	}
	a.results = saved
	a.saveStatus = "Restored saved results"
}

// Keep at most one disk write in flight. Snapshot only the manual ratings.
func (a *lab) save() {
	if a.writing != nil {
		select {
		case err := <-a.writing:
			a.writing = nil
			a.saveStatus = "Results saved"
			if err != nil {
				a.saveStatus = "Save failed: " + err.Error()
			}
		default:
			return
		}
	}
	if a.dirty && !a.readOnly {
		a.dirty = false
		data, _ := json.Marshal(a.results)
		done := make(chan error, 1)
		a.writing = done
		a.saveStatus = "Saving…"
		go func() { done <- a.store.Put(context.Background(), "checks", data) }()
	}
}

func (a *lab) report() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Goi Hardware · %s · %s/%s\nRevision: %s\nRenderer: %s\nScale: %.2f (%.0f effective DPI at 96 baseline)\n", a.backend, runtime.GOOS, runtime.GOARCH, a.revision, a.renderer, a.scale, 96*a.scale)
	for _, c := range checks {
		value := a.results[c.title]
		if value == "" {
			value = "Untested"
		}
		fmt.Fprintf(&b, "%s: %s\n", c.title, value)
	}
	return b.String()
}

func (a *lab) stop() {
	if a.browser != nil {
		a.browser.Close()
		a.browser = nil
	}
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
		a.task = nil
	}
	if a.cleanup != nil {
		a.cleanup()
		a.cleanup = nil
		a.camera = nil
	}
	a.stopMedia()
	a.background = false
	a.password = ""
	a.msg = ""
}

func note(u *goi.UI, text string) {
	if text != "" {
		u.Label(text, goi.LabelStyle{Wrap: true})
	}
}

func (a *lab) home(u *goi.UI) {
	u.Label("Goi Hardware", u.HeadingStyle())
	passed, failed := 0, 0
	for _, c := range checks {
		switch a.results[c.title] {
		case "Pass":
			passed++
		case "Fail":
			failed++
		}
	}
	u.Label(fmt.Sprintf("%d passed   ·   %d failed   ·   %d untested", passed, failed, len(checks)-passed-failed))
	u.Progress(float32(passed+failed) / float32(len(checks)))
	for i, c := range checks {
		label := c.title
		if r := a.results[c.title]; r != "" {
			label += "   ·   " + r
		}
		if u.Button(c.title, label) {
			a.page = i + 1
			a.msg = ""
			u.RequestRedraw()
		}
	}
	note(u, a.saveStatus)
	if u.Button("report", "Share results") {
		a.transfer("Report", a.report())
	}
	if u.Button("export", "Export results") {
		a.transfer("Export", a.report())
	}
	note(u, a.msg)
}

func (a *lab) frame(u *goi.UI) {
	a.scale = u.Scale()
	if backend := u.Window().State().Backend; backend != "" {
		a.backend = backend
	}
	if a.renderer == "" {
		u.BackgroundCanvas(func(r *goi.Renderer, _ goi.Rect) error {
			a.renderer, _ = r.Name()
			if a.renderer == "" {
				a.renderer = "unreported"
			}
			return nil
		})
	}
	a.save()
	a.receive()
	if a.task != nil {
		u.Label("Waiting for " + a.msg + "…")
		if u.Button("cancel", "Cancel") {
			a.cancel()
		}
		return
	}
	if a.page == 0 {
		a.home(u)
		return
	}
	c := checks[a.page-1]
	row := u.Columns(3)
	for i, label := range []string{"Back", "Pass", "Fail"} {
		if row[i].Button(label, label) {
			if i != 0 {
				a.results[c.title] = label
				a.dirty = true
				a.save()
			}
			if a.full {
				u.Window().SetFullscreen(false)
				a.full = false
			}
			a.stop()
			a.page = 0
			u.RequestRedraw()
			return
		}
	}
	u.Label(c.title, u.HeadingStyle())
	note(u, c.hint)
	u.Scope(c.title, func(u *goi.UI) {
		switch a.page {
		case 1:
			a.touch(u)
		case 2:
			u.TextField("field", "Single line", &a.field)
			u.TextArea("draft", "Multiline draft", &a.draft, 190)
			u.Label(fmt.Sprintf("%d characters", len([]rune(a.draft))))
			u.TextField("secret", "Password test · use dummy text", &a.password, goi.TextFieldOptions{Password: true})
			u.TextArea("readonly", "", &a.draft, 80, goi.TextAreaOptions{ReadOnly: true})
		case 3:
			r := u.Columns(3)
			for i, name := range []string{"Open", "Save as", "Share"} {
				if r[i].Button(name, name) {
					a.transfer(name, a.sample)
				}
			}
			u.TextArea("sample", "Text file", &a.sample, 200)
		case 4:
			if u.Button("https", "Check https://example.com") {
				a.transfer("HTTPS", "")
			}
		case 5:
			a.audio(u)
		case 6:
			a.meter(u)
		case 7:
			if a.camera == nil {
				a.camera, a.cleanup = webcam.New()
			}
			a.camera(u)
		case 8:
			a.movie(u)
		case 9:
			if a.contrast {
				u.Theme = goi.HighContrast()
			}
			u.Checkbox("contrast", "High contrast", &a.contrast)
			u.Slider("level", &a.adjustment, 0, 1, goi.SliderOptions{ShowValue: true, Step: .1})
			u.Describe("level", goi.Accessible{Name: "Test level"})
			if u.Button("speak", "Activate button") {
				a.msg = "Button activated"
			}
		case 10:
			u.InteractiveCanvas("pen", 190, func(_ *goi.Renderer, b goi.Rect, p goi.Pointer) error {
				if p.Held || p.Pen.InRange {
					a.pen = p.Pen
				}
				if err := u.DrawBorder(b, u.Theme.Text, 1); err != nil {
					return err
				}
				if p.Held {
					return u.DrawCircle(goi.Point{X: b.X + p.X, Y: b.Y + p.Y}, 5+24*p.Pen.Pressure, u.Theme.Accent)
				}
				return nil
			}, goi.CanvasOptions{Pen: true})
			note(u, fmt.Sprintf("Pressure %.2f (reported: %t) · tilt %.1f / %.1f (reported: %t) · eraser %t", a.pen.Pressure, a.pen.HasPressure, a.pen.TiltX, a.pen.TiltY, a.pen.HasTilt, a.pen.Eraser))
		case 11:
			note(u, a.backend+" · "+a.renderer)
			a.touch(u)
		case 12:
			for _, op := range []string{"Write probe", "Read probe"} {
				if u.Button(op, op) {
					a.transfer(op, "")
				}
			}
		case 13:
			if u.Button("notify", "Send notification") {
				a.transfer("Notify", "")
			}
		case 14:
			if a.browser == nil {
				if u.Button("open", "Open offline page") {
					a.browser = webview.New()
					a.browser.LoadHTML(`<button onclick="this.textContent='Activated'">Press me</button>`)
				}
			} else {
				if err := a.browser.State().Err; err != nil {
					note(u, err.Error())
				}
				a.browser.View(u, 240)
			}
		}
	})
	note(u, a.msg)
}

func (a *lab) touch(u *goi.UI) {
	u.Label(fmt.Sprintf("%.0f × %.0f   ·   scale %.2f", u.Width, u.Height, u.Scale()))
	if u.Checkbox("full", "Fullscreen", &a.full) {
		u.Window().SetFullscreen(a.full)
	}
	u.InteractiveCanvas("dot", 185, func(_ *goi.Renderer, b goi.Rect, p goi.Pointer) error {
		if p.Held || p.Clicked {
			a.point = goi.Point{X: p.X - b.W/2, Y: p.Y - b.H/2}
		}
		a.size = max(16, min(120, a.size*float32(math.Exp2(-float64(p.WheelY)/180))))
		if err := u.DrawBorder(b, u.Theme.Text, 1); err != nil {
			return err
		}
		r := min(a.size, b.W, b.H) / 2
		x := max(r, min(b.W-r, b.W/2+a.point.X))
		y := max(r, min(b.H-r, b.H/2+a.point.Y))
		return u.DrawRect(goi.Rect{X: b.X + x - r, Y: b.Y + y - r, W: 2 * r, H: 2 * r}, u.Theme.Accent, r)
	}, goi.CanvasOptions{CaptureWheel: true})
	for i := 1; i <= 30; i++ {
		u.Label(fmt.Sprintf("Scroll check   %02d / 30", i))
	}
}

func (a *lab) flush() {
	for a.writing != nil {
		if err := <-a.writing; err != nil {
			log.Print(err)
		}
		a.writing = nil
		a.save()
	}
}

func main() {
	a := newLab()
	a.load()
	err := goi.Run(goi.Options{Title: "Goi Hardware", AppID: appID, Width: 420, Height: 810, ScreenReader: true, PinchZoom: true}, a.frame)
	a.stop()
	a.flush()
	if err != nil {
		log.Print(err)
	}
}
