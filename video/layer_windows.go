//go:build amd64 && !sdl3

package video

import (
	"fmt"
	"image"
	"math"
	"unsafe"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/backend"
	"golang.org/x/sys/windows"
)

var (
	user32            = windows.NewLazySystemDLL("user32.dll")
	child             = user32.NewProc("CreateWindowExW")
	destroy           = user32.NewProc("DestroyWindow")
	move              = user32.NewProc("SetWindowPos")
	createD3D         = windows.NewLazySystemDLL("d3d11.dll").NewProc("D3D11CreateDevice")
	createComposition = windows.NewLazySystemDLL("dcomp.dll").NewProc("DCompositionCreateDevice")
	kernelPower       = windows.NewLazySystemDLL("kernel32.dll")
	createRequest     = kernelPower.NewProc("PowerCreateRequest")
	setRequest        = kernelPower.NewProc("PowerSetRequest")
	clearRequest      = kernelPower.NewProc("PowerClearRequest")
)

// A disabled child clips the full playback HWND without taking input.
// DirectComposition places the transparent part of Goi's bitmap above
// both children. Media Foundation owns all video frames and presentation.
type layer struct {
	engine
	transportSession
	player                                   *Player
	id                                       int32
	mask, video                              uintptr
	box, clip                                image.Rectangle
	device, context, target, visual, surface *object
	uploaded                                 image.Rectangle
	err                                      error
	awake                                    bool
	power                                    windows.Handle
}

// A separate request per window avoids changing a caller's thread-wide
// execution state. DisplayRequired and SystemRequired are types 0 and 1.
func (l *layer) inhibitIdle(active bool) {
	if active == l.awake {
		return
	}
	l.awake = active
	if active {
		reason, _ := windows.UTF16PtrFromString("Video playback")
		ctx := struct {
			version, flags uint32
			simple         *uint16
			padding        [2]uintptr // remainder of REASON_CONTEXT's detailed union
		}{flags: 1, simple: reason}
		h, _, _ := createRequest.Call(uintptr(unsafe.Pointer(&ctx)))
		if h != 0 && windows.Handle(h) != windows.InvalidHandle {
			l.power = windows.Handle(h)
			setRequest.Call(h, 0)
			setRequest.Call(h, 1)
		}
	} else if l.power != 0 {
		clearRequest.Call(uintptr(l.power), 0)
		clearRequest.Call(uintptr(l.power), 1)
		windows.CloseHandle(l.power)
		l.power = 0
	}
}

func (l *layer) Clip() image.Rectangle { return l.clip }
func (l *layer) Hidden() (bool, bool) {
	l.inhibitIdle(false)
	p := l.player
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.id == 0 || !p.background || l.err != nil {
		return false, false
	}
	s := l.update(backend.Video{Play: p.play, Volume: p.volume, Speed: p.speed, Serial: p.serial, Seek: p.seek, AudioID: p.audioID})
	p.audio = s.Audio
	p.state = State{Position: s.Position, Duration: s.Duration, Playing: s.Playing, Ready: s.Ready, Ended: s.Ended, Buffering: s.Buffering, Err: s.Err}
	if s.Err != nil || s.Ended {
		p.play = false
	}
	l.publish(s, p.speed)
	return true, s.Err == nil && (p.play || !s.Ready || s.Seeking)
}
func (l *layer) Close() {
	l.inhibitIdle(false)
	l.transportSession.close()
	if l.target != nil {
		l.target.call(3, 0)
		l.device.call(3)
	}
	l.surface.release()
	l.visual.release()
	l.target.release()
	l.device.release()
	l.context.release()
	l.engine.close()
	if l.mask != 0 {
		destroy.Call(l.mask)
	}
	l.player.detach()
}

func newChild(parent uintptr) (uintptr, error) {
	class, _ := windows.UTF16PtrFromString("STATIC")
	h, _, err := child.Call(0, uintptr(unsafe.Pointer(class)), 0, 0x58000000, 0, 0, 1, 1, parent, 0, 0, 0)
	if h == 0 {
		return 0, fmt.Errorf("video: child window: %w", err)
	}
	return h, nil
}

func (l *layer) attach(hwnd uintptr, c backend.Video, direct bool) (err error) {
	l.transportSession.init(hwnd)
	if l.mask, err = newChild(hwnd); err != nil {
		return
	}
	if l.video, err = newChild(l.mask); err != nil {
		return
	}
	if err = l.engine.create(l.video, c.Source); err != nil {
		return
	}
	if direct {
		return nil
	} // the renderer already owns the topmost target
	var d3d *object
	// D3D_DRIVER_TYPE_HARDWARE followed by WARP on basic display drivers.
	for _, driver := range []uintptr{1, 5} {
		hr, _, _ := createD3D.Call(0, driver, 0, 0x20, 0, 0, 7, uintptr(unsafe.Pointer(&d3d)), 0, uintptr(unsafe.Pointer(&l.context)))
		if err = check("D3D11CreateDevice", hr); err == nil {
			break
		}
	}
	if err != nil {
		return
	}
	defer d3d.release()
	dxgi, err := d3d.query(guid("54ec77fa-1377-44e6-8c32-88fd5f44c84c"))
	if err != nil {
		return err
	}
	defer dxgi.release()
	iid := guid("c37ea93a-e7aa-450d-b16f-9746cb0407f3")
	hr, _, _ := createComposition.Call(uintptr(unsafe.Pointer(dxgi)), uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&l.device)))
	if err = check("DCompositionCreateDevice", hr); err != nil {
		return
	}
	if err = check("CreateTargetForHwnd", l.device.call(6, hwnd, 1, uintptr(unsafe.Pointer(&l.target)))); err != nil {
		return
	}
	if err = check("CreateVisual", l.device.call(7, uintptr(unsafe.Pointer(&l.visual)))); err != nil {
		return
	}
	return check("SetRoot", l.target.call(3, uintptr(unsafe.Pointer(l.visual))))
}

func position(h uintptr, b image.Rectangle) error {
	ok, _, err := move.Call(h, 0, uintptr(b.Min.X), uintptr(b.Min.Y), uintptr(b.Dx()), uintptr(b.Dy()), 0x14)
	if ok == 0 {
		return fmt.Errorf("video: SetWindowPos: %w", err)
	}
	return nil
}

func (l *layer) layout(box, clip image.Rectangle) error {
	if box == l.box && clip == l.clip {
		return nil
	}
	if err := position(l.mask, clip); err != nil {
		return err
	}
	if err := position(l.video, box.Sub(clip.Min)); err != nil {
		return err
	}
	dest := windows.Rect{Right: int32(box.Dx()), Bottom: int32(box.Dy())}
	if err := check("UpdateVideoStream", l.media.call(47, 0, uintptr(unsafe.Pointer(&dest)), 0)); err != nil {
		return err
	}
	l.box, l.clip = box, clip
	return nil
}

// Upload just the damaged UI pixels. BeginDraw may allocate a subrectangle
// of a larger texture, so use its returned offset, not the client origin.
func (l *layer) Overlay(pixels []byte, width int, dirty image.Rectangle) error {
	if l.err != nil || l.clip.Empty() {
		return nil
	}
	b := l.clip
	if b != l.uploaded {
		if b.Size() != l.uploaded.Size() {
			l.surface.release()
			l.surface = nil
			// DXGI_FORMAT_B8G8R8A8_UNORM, DXGI_ALPHA_MODE_PREMULTIPLIED.
			if err := check("CreateSurface", l.device.call(8, uintptr(b.Dx()), uintptr(b.Dy()), 87, 1, uintptr(unsafe.Pointer(&l.surface)))); err != nil {
				return err
			}
			if err := check("SetContent", l.visual.call(15, uintptr(unsafe.Pointer(l.surface)))); err != nil {
				return err
			}
		}
		if err := check("SetOffsetX", l.visual.call(4, uintptr(math.Float32bits(float32(b.Min.X))))); err != nil {
			return err
		}
		if err := check("SetOffsetY", l.visual.call(6, uintptr(math.Float32bits(float32(b.Min.Y))))); err != nil {
			return err
		}
		dirty = b
	}
	dirty = dirty.Intersect(b)
	if dirty.Empty() {
		return nil
	}
	if !b.In(image.Rect(0, 0, width, len(pixels)/(4*width))) {
		return fmt.Errorf("video: overlay outside framebuffer")
	}
	r := dirty.Sub(b.Min)
	rect := windows.Rect{Left: int32(r.Min.X), Top: int32(r.Min.Y), Right: int32(r.Max.X), Bottom: int32(r.Max.Y)}
	iid := guid("cafcb56c-6ac3-4889-bf47-9e23bbd260ec")
	var surface *object
	var offset struct{ X, Y int32 }
	if err := check("BeginDraw", l.surface.call(3, uintptr(unsafe.Pointer(&rect)), uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&surface)), uintptr(unsafe.Pointer(&offset)))); err != nil {
		return err
	}
	texture, err := surface.query(guid("6f15aaf2-d208-4e89-9ab4-489535d34f9c"))
	surface.release()
	if err == nil {
		dst := [6]int32{offset.X, offset.Y, 0, offset.X + int32(r.Dx()), offset.Y + int32(r.Dy()), 1}
		start := 4 * (dirty.Min.Y*width + dirty.Min.X)
		l.context.call(48, uintptr(unsafe.Pointer(texture)), 0, uintptr(unsafe.Pointer(&dst)), uintptr(unsafe.Pointer(&pixels[start])), uintptr(width*4), 0)
		texture.release()
	}
	end := check("EndDraw", l.surface.call(4))
	if err != nil {
		return err
	}
	if end != nil {
		return end
	}
	l.uploaded = b
	return check("Commit", l.device.call(3))
}

func presentSurface(p *Player, u *goi.UI, r *goi.Renderer, c backend.Video) backend.VideoState {
	w := r.VideoWindow()
	if w == nil {
		return backend.VideoState{Err: fmt.Errorf("video: requires a live Win32 window")}
	}
	l, _ := w.Video.(*layer)
	if l != nil && l.id != c.ID && l.err == nil && l.media != nil {
		// Reuse the playback HWND and composition resources across a
		// playlist. Give the replacement its own system command queue.
		l.media.call(33)
		l.transportSession.close()
		l.player.detach()
		l.transportSession = transportSession{}
		l.transportSession.init(w.Handle())
		l.id, l.player = c.ID, p
		l.err = l.setSource(c.Source)
	}
	if l == nil || l.id != c.ID {
		w.CloseVideo()
		l = &layer{player: p, id: c.ID}
		// Avoid repeatedly tearing down the Media Foundation work queues
		// on every source change. Decoders still close on each detach.
		if w.ReleaseMedia == nil {
			w.ReleaseMedia, l.err = startMedia()
		}
		if l.err == nil {
			l.err = l.attach(w.Handle(), c, w.Direct)
		}
	}
	w.ShowVideo(l)
	if l.err == nil && l.timeout == nil {
		top := image.Pt(0, w.Top())
		l.err = l.layout(c.Box.Add(top), c.Clip.Add(top))
	}
	if l.err != nil {
		l.inhibitIdle(false)
		return backend.VideoState{Err: l.err}
	}
	s := l.update(c)
	l.inhibitIdle(c.Play && (s.Ready || l.awake && s.Buffering) && !s.Ended && s.Err == nil)
	l.publish(s, c.Speed)
	if s.Ready && !s.Ended {
		text, next := c.Subtitles.At(s.Position)
		s.NextSubtitle = next
		if text != "" {
			l.caption(u, c.Box, text)
		}
	}
	return s
}

func (l *layer) caption(u *goi.UI, box image.Rectangle, text string) {
	var x, y uint32
	l.media.call(41, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)))
	scale := u.Scale()
	w, h := float32(box.Dx())/scale, float32(box.Dy())/scale
	if x > 0 && y > 0 {
		fit := min(w/float32(x), h/float32(y))
		w, h = float32(x)*fit, float32(y)*fit
	}
	drawCaption(u, box, text, w, h)
}
