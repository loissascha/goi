// Two views of one editable buffer. Input is resolved before either view
// draws, even when the stroke starts in the second view.
package main

import (
	"flag"
	"image"
	"image/color"
	"image/draw"
	"log"
	"math"

	"github.com/loissascha/goi"
)

const size = 256

type view struct{ x, y, zoom float32 }

func (v view) point(x, y float32) (float32, float32) {
	return v.x + x/v.zoom, v.y + y/v.zoom
}

func (v *view) zoomAt(x, y, wheel float32) {
	ax, ay := v.point(x, y)
	v.zoom = min(8, max(1, v.zoom*float32(math.Exp(float64(-wheel)/220))))
	v.x, v.y = ax-x/v.zoom, ay-y/v.zoom
}

func main() {
	frames := flag.Int("frames", 0, "close after this many frames")
	flag.Parse()
	pixels := image.NewNRGBA(image.Rect(0, 0, size, size))
	background := image.NewUniform(color.NRGBA{R: 32, G: 42, B: 54, A: 255})
	draw.Draw(pixels, pixels.Bounds(), background, image.Point{}, draw.Src)
	texture := goi.NewDynamicImage(pixels)
	views := [2]view{{zoom: 1}, {zoom: 2, x: 64, y: 64}}
	owner, pan := -1, -1
	changed, confirm := false, false
	opts := goi.Options{Title: "Linked views", Width: 820, Height: 510, MinWidth: 500, MinHeight: 400,
		OnCloseRequest: func() bool { confirm = changed; return !changed }}
	err := goi.Run(opts, func(u *goi.UI) {
		u.Label("Paint in either view. Wheel to zoom, middle-drag to pan. R resets both views.")
		if u.LocalShortcut("views", 0, 'R') {
			views = [2]view{{zoom: 1}, {zoom: 2, x: 64, y: 64}}
		}
		u.InteractiveCanvas("views", min((u.Width-2*u.Theme.Padding)/2, u.Height-130), func(uRenderer *goi.Renderer, b goi.Rect, p goi.Pointer) error {
			side := min(b.W/2, b.H)
			if side <= 0 {
				return nil
			}
			// Pointer coordinates are local; keep the starting pane until release.
			pane := func(x float32) int {
				if x >= b.W/2 {
					return 1
				}
				return 0
			}
			local := func(j int, x, y float32) (float32, float32) {
				return (x - float32(j)*b.W/2) * size / side, y * size / side
			}
			if p.Cancelled {
				owner, pan = -1, -1
			}
			j := pane(p.X)
			if p.JustPressed(goi.MiddleButton) {
				pan = j
			}
			if pan >= 0 && p.Down(goi.MiddleButton) {
				v := &views[pan]
				v.x -= p.DeltaX * size / (side * v.zoom)
				v.y -= p.DeltaY * size / (side * v.zoom)
			} else {
				pan = -1
			}
			for _, s := range p.Samples() {
				if s.Kind == goi.PointerWheel {
					j := pane(s.X)
					x, y := local(j, s.X, s.Y)
					views[j].zoomAt(x, y, s.WheelY)
					continue
				}
				if s.Buttons&goi.LeftButton == 0 {
					owner = -1
					continue
				}
				if owner < 0 {
					owner = pane(s.X)
				}
				x, y := local(owner, s.X, s.Y)
				if x < 0 || y < 0 || x >= size || y >= size {
					continue
				}
				x, y = views[owner].point(x, y)
				radius := 3
				if s.Pen.HasPressure {
					radius = 1 + int(6*s.Pen.Pressure)
				}
				brush := image.Rect(int(x)-radius, int(y)-radius, int(x)+radius, int(y)+radius).Intersect(pixels.Bounds())
				if brush.Empty() {
					continue
				}
				ink := image.NewUniform(color.NRGBA{R: 65, G: 220, B: 180, A: 255})
				if s.Pen.Eraser {
					ink = background
				}
				draw.Draw(pixels, brush, ink, image.Point{}, draw.Src)
				texture.MarkDirtyRect(brush)
				changed = true
			}
			if !p.Held {
				owner = -1
			}
			// Subimages here would require new cache entries. Instead use the
			// same texture twice, selecting each visible region with UVs.
			tex, err := u.ImageTexture(texture)
			if err != nil {
				return err
			}
			for j := range views {
				v := &views[j]
				v.x = min(size-size/v.zoom, max(0, v.x))
				v.y = min(size-size/v.zoom, max(0, v.y))
				vertex := func(x, y float32) goi.Vertex {
					sx, sy := v.point(x*size, y*size)
					return goi.Vertex{Position: goi.Point{X: b.X + float32(j)*b.W/2 + x*side, Y: b.Y + y*side},
						Color: goi.FloatColor{R: 1, G: 1, B: 1, A: 1}, TexCoord: goi.Point{X: sx / size, Y: sy / size}}
				}
				if err := uRenderer.RenderGeometry(tex, []goi.Vertex{vertex(0, 0), vertex(1, 0), vertex(1, 1), vertex(0, 1)}, []int32{0, 1, 2, 0, 2, 3}); err != nil {
					return err
				}
			}
			return nil
		}, goi.CanvasOptions{CaptureWheel: true, Samples: true, Pen: true, Cursor: goi.CursorCrosshair})
		u.Modal("confirm", &confirm, goi.ModalOptions{KeepOnEscape: true}, func(m *goi.UI) {
			switch m.Dialog("discard", "Discard drawing?", "Closing will clear both views.", "Discard", "Cancel") {
			case goi.DialogAccepted:
				m.ConfirmClose()
			case goi.DialogCanceled:
				confirm = false
				m.CancelClose()
			}
		})
		if *frames > 0 {
			*frames--
			if *frames == 0 {
				u.Close()
			}
		}
	})
	if err != nil {
		log.Fatal(err)
	}
}
