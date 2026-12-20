// Command webcam previews a selected camera without recording or using audio.
package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"slices"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/camera"
)

type preview struct {
	stream  *camera.Stream
	frames  chan *image.NRGBA
	recycle chan *image.NRGBA
	done    chan error
	display image.NRGBA
	texture *goi.DynamicImage
	count   int
	start   time.Time
}

func start(o camera.Options) (*preview, error) {
	s, err := camera.Open(o)
	if err != nil {
		return nil, err
	}
	p := &preview{stream: s, frames: make(chan *image.NRGBA, 1), recycle: make(chan *image.NRGBA, 1), done: make(chan error, 1)}
	go p.capture()
	return p, nil
}

func (p *preview) capture() {
	defer p.stream.Close()
	var reuse *image.NRGBA
	for {
		if reuse == nil {
			select {
			case reuse = <-p.recycle:
			default:
			}
		}
		frame, err := p.stream.Read(context.Background(), reuse)
		if err != nil {
			p.done <- err
			return
		}
		// If rendering falls behind, replace the pending frame with the latest.
		select {
		case reuse = <-p.frames:
		default:
			reuse = nil
		}
		p.frames <- frame
	}
}

func (p *preview) draw(u *goi.UI) {
	select {
	case frame := <-p.frames:
		// The renderer borrows display. Only the UI goroutine may swap its
		// pixels, before drawing. The worker gets the previous storage back.
		old := p.display
		p.display = *frame
		if old.Rect != frame.Rect {
			p.texture = goi.NewDynamicImage(&p.display)
		} else {
			p.texture.MarkDirty()
			select {
			case p.recycle <- &old:
			default:
			}
		}
		if p.count == 0 {
			p.start = time.Now()
		}
		p.count++
	default:
	}
	if p.texture == nil {
		u.Label("Opening camera…")
		return
	}
	size := p.display.Rect.Size()
	fps := float64(p.count-1) / max(0.001, time.Since(p.start).Seconds())
	u.Label(fmt.Sprintf("%d × %d   ·   %.1f fps   ·   %d frames displayed", size.X, size.Y, fps, p.count))
	u.Image(p.texture, u.AvailableHeight())
}

type discovery struct {
	list []camera.Device
	err  error
}

func run() error {
	var p *preview
	stop := func() {
		if p != nil {
			p.stream.Close()
			p = nil
		}
	}
	defer stop()
	found := make(chan discovery, 1)
	var loading bool
	refresh := func() {
		loading = true
		go func() {
			d, err := camera.Devices()
			found <- discovery{d, err}
		}()
	}
	refresh()
	var devices []camera.Device
	var names, labels []string
	var sizes []image.Point
	var status error
	var device, size int
	var deviceOpen, sizeOpen bool
	updateSizes := func() {
		sizes = devices[device].Sizes
		if len(sizes) == 0 {
			sizes = []image.Point{{640, 480}, {1280, 720}, {1920, 1080}}
		}
		size = max(0, slices.Index(sizes, image.Pt(640, 480)))
		labels = nil
		for _, s := range sizes {
			labels = append(labels, fmt.Sprintf("%d × %d", s.X, s.Y))
		}
	}
	return goi.Run(goi.Options{Title: "Webcam preview", Width: 820, Height: 640, ScreenReader: goi.Backend == "goiweb"}, func(u *goi.UI) {
		if p != nil {
			select {
			case status = <-p.done:
				stop()
				return
			default:
			}
			if u.Button("stop", "Stop preview") || u.Shortcut(goi.ModNone, goi.KeyEscape) {
				stop()
				return
			}
			p.draw(u)
			return
		}
		u.Label("Live preview only. No audio or recording.")
		if loading {
			select {
			case result := <-found:
				loading = false
				status = result.err
				devices = result.list
				if goi.Backend == "goiweb" && status == nil {
					devices = append([]camera.Device{{Name: "Browser default"}}, devices...)
				}
				device, deviceOpen, sizeOpen = 0, false, false
				names = nil
				for _, d := range devices {
					name := d.Name
					if name == "" {
						name = fmt.Sprintf("Camera %d", len(names)+1)
					}
					if len(d.ID) > 0 && len(d.ID) < 32 && goi.Backend != "goiweb" {
						name += "  " + d.ID
					}
					names = append(names, name)
				}
				if len(devices) > 0 {
					updateSizes()
				} else if status == nil {
					status = camera.ErrNoDevice
				}
			default:
				u.Label("Finding cameras…")
				return
			}
		}
		if len(devices) > 0 {
			if u.Select("device", "Camera", names, &device, &deviceOpen, goi.SelectOptions{Mode: goi.SelectPopup}) {
				updateSizes()
			}
			u.Select("resolution", "Resolution", labels, &size, &sizeOpen, goi.SelectOptions{Mode: goi.SelectPopup})
			if u.Button("start", "Start preview") {
				s := sizes[size]
				p, status = start(camera.Options{DeviceID: devices[device].ID, Width: s.X, Height: s.Y})
			}
		}
		if u.Button("refresh", "Refresh cameras") {
			refresh()
		}
		if errors.Is(status, camera.ErrUnsupported) {
			u.Label("This build does not support camera capture.")
		} else if status != nil {
			u.Label(status.Error())
		}
	})
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
