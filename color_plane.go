package goi

import "math"

// Cache the unit disc once. Interpolating from white to each hue produces
// the saturation gradient without generating or uploading an image per picker.
const wheelSteps = 180

var wheelRim, wheelTriangles = func() ([wheelSteps]Vertex, [wheelSteps * 3]int32) {
	var rim [wheelSteps]Vertex
	var triangles [wheelSteps * 3]int32
	for j := range rim {
		x, y := math.Sincos(2 * math.Pi * float64(j) / wheelSteps)
		rim[j] = Vertex{Position: Point{X: float32(x), Y: -float32(y)}, Color: floatColor(HSV(float32(j)*360/wheelSteps, 1, 1))}
		triangles[3*j+1], triangles[3*j+2] = int32(j+1), int32((j+1)%wheelSteps+1)
	}
	return rim, triangles
}()

func wheelVertices(vertices []Vertex, b Rect) {
	cx, cy, r := b.X+b.W/2, b.Y+b.H/2, b.W/2
	vertices[0] = Vertex{Position: Point{X: cx, Y: cy}, Color: FloatColor{R: 1, G: 1, B: 1, A: 1}}
	for j, v := range wheelRim {
		v.Position.X = cx + v.Position.X*r
		v.Position.Y = cy + v.Position.Y*r
		vertices[j+1] = v
	}
}

func (u *UI) horizontalColors(b Rect, left, right Color) error {
	l, r := floatColor(left), floatColor(right)
	x, y := b.X+b.W, b.Y+b.H
	return u.r.RenderGeometry(nil, []Vertex{
		{Position: Point{X: b.X, Y: b.Y}, Color: l}, {Position: Point{X: x, Y: b.Y}, Color: r},
		{Position: Point{X: x, Y: y}, Color: r}, {Position: Point{X: b.X, Y: y}, Color: l},
	}, []int32{0, 1, 2, 0, 2, 3})
}

func (u *UI) drawPlane(b Rect, p pickerState, square bool) error {
	white, black := Color{R: 255, G: 255, B: 255, A: 255}, Color{A: 255}
	var x, y float32
	if square {
		if err := u.horizontalColors(b, white, HSV(p.h, 1, 1)); err != nil {
			return err
		}
		if err := u.DrawPaint(LinearGradient(Color{}, black), b); err != nil {
			return err
		}
		x, y = p.s, 1-p.v
	} else {
		var verts [wheelSteps + 1]Vertex
		wheelVertices(verts[:], b)
		if err := u.r.RenderGeometry(nil, verts[:], wheelTriangles[:]); err != nil {
			return err
		}
		sin, cos := math.Sincos(float64(p.h) * math.Pi / 180)
		x, y = .5+.5*p.s*float32(sin), .5-.5*p.s*float32(cos)
	}
	center := Point{X: b.X + b.W*x, Y: b.Y + b.H*y}
	for j, c := range []Color{black, white, p.last} {
		c.A = 255
		if err := u.DrawCircle(center, 7-2*float32(j), c); err != nil {
			return err
		}
	}
	return nil
}

// ColorWheel edits hue and saturation at the current brightness. A black
// starting color uses full brightness on the first direct wheel selection.
func (u *UI) ColorWheel(id string, value *Color, size float32) bool {
	key := u.widgetID(id)
	p := u.pickerState(key, *value, ColorHEX)
	before := *value
	side := min(u.w, positive(size, 200))
	b := u.next(side)
	b.X += (b.W - side) / 2
	b.W = side
	u.pickerTrack(key, key, b, p, planeWheel)
	*value = p.last
	return u.markChanged(key, before != *value)
}

type pickerTrack uint8

const (
	planeWheel pickerTrack = iota
	planeSquare
	stripValue
	stripHue
	stripAlpha
)

func (u *UI) pickerTrack(owner, key string, b Rect, p *pickerState, kind pickerTrack) {
	if _, ok := u.registerControl(key, b, false); !ok || b.W <= 0 || b.H <= 0 {
		return
	}
	if !u.disabled {
		t := &u.targets[len(u.targets)-1]
		t.slider = true
		t.canvas.Cursor = CursorCrosshair
		for _, e := range u.input.actions[key] {
			p.trackEvent(u, owner, key, b, kind, e)
		}
	}
	u.canvas(b, func(_ *Renderer, b Rect) error {
		if kind <= planeSquare {
			return u.drawPlane(b, *p, kind == planeSquare)
		}
		return u.drawColorStrip(b, *p, kind)
	})
	if u.input.focus == key {
		u.border(b, 0, 1, u.Theme.Accent)
	}
}

func (p *pickerState) trackEvent(u *UI, owner, key string, b Rect, kind pickerTrack, e action) {
	if e.cancel {
		if p.drag == key {
			p.pickerColor = p.dragStart
			p.drag = ""
			u.pickerEdit(owner, editCanceled)
		}
		return
	}
	x, y := (e.x-b.X)/b.W, (e.y-b.Y)/b.H
	if e.drag {
		if e.press {
			if kind == planeWheel && math.Hypot(float64(x-.5), float64(y-.5)) > .5 {
				return
			}
			p.drag, p.dragStart = key, p.pickerColor
			u.pickerEdit(owner, editStarted)
		}
		if p.drag != key {
			return
		}
		if e.release {
			p.drag = ""
			u.pickerEdit(owner, editCommitted)
		}
	} else {
		switch e.key {
		case keyUp, keyDown, keyLeft, keyRight, keyHome, keyEnd:
			u.pickerEdit(owner, editStarted|editCommitted)
		default:
			return
		}
	}
	step := float32(1)
	if e.key == keyLeft || e.key == keyDown {
		step = -1
	}
	adjust := func(v, maxValue float32) float32 {
		switch e.key {
		case keyHome:
			return 0
		case keyEnd:
			return 1
		}
		return colorUnit(v + step/maxValue)
	}
	switch kind {
	case planeWheel:
		if e.drag {
			dx, dy := float64(x-.5), float64(.5-y)
			p.s = min(1, float32(2*math.Hypot(dx, dy)))
			if p.s > 0 {
				p.h = hueDegrees(float32(math.Atan2(dx, dy) * 180 / math.Pi))
			}
			if p.v == 0 {
				p.v = 1
			}
		} else if e.key == keyLeft || e.key == keyRight {
			p.h = hueDegrees(p.h + step)
		} else {
			p.s = adjust(p.s, 100)
		}
	case planeSquare:
		if e.drag {
			p.s, p.v = colorUnit(x), colorUnit(1-y)
		} else if e.key == keyLeft || e.key == keyRight {
			p.s = adjust(p.s, 100)
		} else {
			p.v = adjust(p.v, 100)
		}
	case stripValue:
		if e.drag {
			p.v = colorUnit(1 - y)
		} else {
			p.v = adjust(p.v, 100)
		}
	case stripHue:
		if e.drag {
			p.h = 360 * colorUnit(y)
		} else {
			p.h = 360 * adjust(p.h/360, 360)
		}
	case stripAlpha:
		if e.drag {
			p.last.A = colorByte(x)
		} else {
			p.last.A = colorByte(adjust(float32(p.last.A)/255, 255))
		}
		return
	}
	p.applyHSV()
}

func (u *UI) drawColorStrip(b Rect, p pickerState, kind pickerTrack) error {
	c := p.last
	c.A = 255
	var t float32
	switch kind {
	case stripValue:
		t = 1 - p.v
		if err := u.DrawPaint(LinearGradient(HSV(p.h, p.s, 1), Color{A: 255}), b); err != nil {
			return err
		}
	case stripHue:
		t = p.h / 360
		for j := range 6 {
			r := b
			r.Y += float32(j) * b.H / 6
			r.H = b.H / 6
			if err := u.DrawPaint(LinearGradient(HSV(float32(j)*60, 1, 1), HSV(float32(j+1)*60, 1, 1)), r); err != nil {
				return err
			}
		}
	case stripAlpha:
		t = float32(p.last.A) / 255
		u.checker(b)
		from := c
		from.A = 0
		if err := u.horizontalColors(b, from, c); err != nil {
			return err
		}
	}
	for j, ink := range []Color{{A: 255}, {R: 255, G: 255, B: 255, A: 255}} {
		r := b
		size := float32(6 - 4*j)
		if kind == stripAlpha {
			r.X += 3 + t*(b.W-6) - size/2
			r.W = size
		} else {
			r.Y += 3 + t*(b.H-6) - size/2
			r.H = size
		}
		if err := u.DrawRect(r, ink); err != nil {
			return err
		}
	}
	return nil
}
