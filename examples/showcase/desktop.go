package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"sync"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/desktop"
)

type result struct {
	status string
	paths  []string
	err    error
}

type desktopDemo struct {
	app                 *goi.App
	showBackend         bool
	visible             bool
	status, dialog      string
	parent              string
	paths               []string
	cancel, removeTray  context.CancelFunc
	results, trayEvents chan result
	workers             sync.WaitGroup
}

func newDesktopDemo() *desktopDemo {
	return &desktopDemo{results: make(chan result, 1), trayEvents: make(chan result, 1), status: "Ready"}
}

func (d *desktopDemo) close() {
	if d.cancel != nil {
		d.cancel()
	}
	if d.removeTray != nil {
		d.removeTray()
	}
	d.workers.Wait()
}

func (d *desktopDemo) dropped(paths []string) {
	d.visible = true
	d.paths = paths
	d.status = fmt.Sprintf("Dropped %d item(s)", len(paths))
}

// Only the frame goroutine touches UI state. A portal can stay open across
// many frames, and cancellation must also work during application shutdown.
func (d *desktopDemo) start(work func(context.Context) result) {
	if d.cancel != nil {
		return
	} // multiple clicks can arrive between frames
	ctx, cancel := context.WithCancel(desktop.WithParent(context.Background(), d.parent))
	d.cancel = cancel
	d.status = "Waiting for desktop…"
	d.workers.Go(func() { d.results <- work(ctx) })
}

func (d *desktopDemo) poll() {
	var r result
	select {
	case r = <-d.results:
		d.cancel()
		d.cancel = nil
	case r = <-d.trayEvents:
		if r.err != nil {
			d.removeTray()
			d.removeTray = nil
		}
		d.visible = true
	default:
		return
	}
	switch {
	case errors.Is(r.err, context.Canceled), errors.Is(r.err, desktop.ErrCanceled):
		d.status = "Canceled"
	case r.err != nil:
		d.status = r.err.Error()
	default:
		d.status = r.status
		if len(r.paths) > 0 {
			d.paths = r.paths
		}
	}
}

func trayImage() image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			if (x-16)*(x-16)+(y-16)*(y-16) < 225 {
				c := color.NRGBA(accents[0])
				if x >= 10 && x < 22 && y >= 10 && y < 22 {
					c = color.NRGBA{22, 25, 32, 255}
				}
				img.SetNRGBA(x, y, c)
			}
		}
	}
	return img
}

func (d *desktopDemo) toggleTray() {
	if d.removeTray != nil {
		d.removeTray()
		d.removeTray = nil
		d.trayEvents = make(chan result, 1)
		d.status = "Tray removed"
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.removeTray = cancel
	d.status = "Registering tray…"
	events := d.trayEvents
	d.workers.Go(func() {
		send := func(r result) {
			select {
			case events <- r:
			case <-ctx.Done():
			}
		}
		tray, err := desktop.NewTray(ctx, desktop.TrayIcon{ID: "goi-showcase", Title: "Goi showcase", Image: trayImage()})
		if err != nil {
			send(result{err: err})
			return
		}
		defer tray.Close()
		send(result{status: "Tray registered. Click the mint icon."})
		for {
			select {
			case <-ctx.Done():
				return
			case <-tray.Done:
				send(result{err: errors.New("Tray disconnected")})
				return
			case <-tray.Activated:
				send(result{status: "Tray activated at " + time.Now().Format("15:04:05")})
			}
		}
	})
}

func (d *desktopDemo) frame(ui *goi.UI) {
	if d.dialog != "" {
		message, cancel := "This message uses Goi widgets.", ""
		if d.dialog == "Confirmation" {
			message, cancel = "Clear the list of selected paths?", "Cancel"
		}
		switch ui.Dialog("demo", d.dialog, message, "OK", cancel) {
		case goi.DialogAccepted:
			if cancel != "" {
				d.paths = nil
			}
			d.dialog, d.status = "", "Accepted"
		case goi.DialogCanceled:
			d.dialog, d.status = "", "Canceled"
		}
		return
	}
	header := ui.Split(goi.Flex(1), goi.Fixed(150))
	heading(header[0], "Goi  /  Desktop  /  "+goi.Backend)
	if header[1].Button("back", "Widgets") {
		d.visible = false
	}
	ui.Separator()
	ui.Label(d.status)
	if d.cancel != nil {
		if ui.Button("cancelRequest", "Cancel request") {
			d.cancel()
		}
	} else {
		d.actions(ui)
	}
	if d.app != nil {
		buttons := ui.Columns(2)
		if buttons[0].Button("hide", "Close to tray") {
			ui.Close()
		}
		if buttons[1].Button("quit", "Quit application") {
			d.app.Quit()
		}
	} else {
		tray := "Show tray icon"
		if d.removeTray != nil {
			tray = "Remove tray icon"
		}
		if ui.Button("tray", tray) {
			d.toggleTray()
		}
		ui.Label("Start with -tray or -tray-only to test menus and reopening.")
	}
	ui.Separator()
	if goi.Backend == "goiwayland" || goi.Backend == "goicocoa" {
		heading(ui, "Selected paths  /  Drop local files anywhere in this window")
	} else {
		heading(ui, "Selected paths  /  Drops require goiwayland or goicocoa")
	}
	for _, path := range d.paths {
		ui.Label(path)
	}
}

func (d *desktopDemo) actions(ui *goi.UI) {
	d.parent = ui.Window().State().DesktopParent
	cols := []*goi.UI{ui, ui, ui}
	if ui.Width >= 740 {
		cols = ui.Columns(3)
	}
	files, launch, prompts := cols[0], cols[1], cols[2]
	heading(files, "Native pickers")
	for _, o := range []desktop.FileDialog{{Title: "Pick a file"}, {Title: "Pick multiple files", Multiple: true}, {Title: "Pick a folder", Directory: true}} {
		if files.Button(o.Title, o.Title) {
			d.start(func(ctx context.Context) result {
				paths, err := desktop.OpenFiles(ctx, o)
				return result{status: fmt.Sprintf("Selected %d item(s)", len(paths)), paths: paths, err: err}
			})
		}
	}
	if files.Button("save", "Save as… (path only)") {
		d.start(func(ctx context.Context) result {
			path, err := desktop.SaveFile(ctx, "Save as", "example.txt")
			return result{status: "Save path selected. No file was written.", paths: []string{path}, err: err}
		})
	}
	heading(launch, "Desktop services")
	if launch.Button("url", "Open go.dev") {
		d.start(func(ctx context.Context) result {
			return result{status: "Requested browser", err: desktop.OpenURL(ctx, "https://go.dev/")}
		})
	}
	if launch.Button("open", "Open first selected file") {
		if len(d.paths) == 0 {
			d.status = "Pick or drop a file first"
		} else {
			path := d.paths[0]
			d.start(func(ctx context.Context) result {
				return result{status: "Requested file handler", err: desktop.OpenFile(ctx, path)}
			})
		}
	}
	if launch.Button("notify", "Send notification") {
		d.start(func(ctx context.Context) result {
			return result{status: "Notification sent", err: desktop.Notify(ctx, "Goi", "Widget gallery", "Hello from Goi!")}
		})
	}
	heading(prompts, "In-app dialogs")
	if prompts.Button("message", "Message") {
		d.dialog = "Message"
	}
	if prompts.Button("confirm", "Confirmation") {
		d.dialog = "Confirmation"
	}
}
