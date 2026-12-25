package goi

import (
	"fmt"
	"math"
)

// LayoutDirection sets the starting edge of rows and default label alignment.
// It does not reorder characters or change editor or canvas coordinates.
type LayoutDirection uint8

const (
	LeftToRight LayoutDirection = iota
	RightToLeft
)

func (u *UI) rowX(row Rect, x, width float32) float32 {
	if u.Direction == RightToLeft {
		return row.X + row.W - (x - row.X) - width
	}
	return x
}

func (u *UI) alignment(a TextAlign) TextAlign {
	if a == AlignDefault && u.Direction == RightToLeft {
		return AlignRight
	}
	return a
}

// ColumnSize describes a track in Split, SplitVertical or Table.
type ColumnSize struct {
	value    float32
	flex     bool
	dynamic  bool
	explicit bool
}

// Fixed reserves a nonnegative width in logical units.
func Fixed(width float32) ColumnSize { return ColumnSize{value: width, explicit: true} }

// Flex takes a share of the remaining width proportional to its positive weight.
func Flex(weight float32) ColumnSize { return ColumnSize{value: weight, flex: true, explicit: true} }

// Dynamic fits a Split column to its widest child or a SplitVertical track
// to its stack height. Measurements take effect on the following frame.
func Dynamic() ColumnSize { return ColumnSize{dynamic: true, explicit: true} }

func (u *UI) valid() bool {
	if u.frameState != nil && u.ended {
		panic("goi: UI used after the frame callback returned")
	}
	if u.finished {
		u.check(fmt.Errorf("goi: column used after its parent resumed layout"))
		return false
	}
	return true
}

// Only resolve a group when its parent needs the cursor again. Until then,
// siblings can be populated in any order, including interleaved nested splits.
func (u *UI) finishColumns() {
	for i := range u.children {
		child := &u.children[i]
		child.finishColumns()
		if !u.vertical && child.y > u.y {
			u.y, u.trailingGap = child.y, child.trailingGap
		}
		child.finished = true
	}
	if u.tracks != nil {
		u.finishMeasurements()
	}
	u.children = nil
	u.vertical = false
}

// AvailableWidth is the content width after padding and any scroll gutter.
func (u *UI) AvailableWidth() float32 {
	if !u.valid() {
		return 0
	}
	return u.w
}

// cursorY measures pending columns without closing their layout handles.
func (u *UI) cursorY() float32 {
	y := u.y
	if !u.vertical {
		for i := range u.children {
			y = max(y, u.children[i].cursorY())
		}
	}
	return y
}

// AvailableHeight is the space left in this region. Scrolling does not change it.
func (u *UI) AvailableHeight() float32 {
	if !u.valid() {
		return 0
	}
	return max(0, u.bottom-u.cursorY())
}

// Center lays out a horizontally centered stack no wider than maxWidth.
func (u *UI) Center(maxWidth float32, layout func(*UI)) {
	u.box(BoxStyle{HorizontalAlign: AlignCenter}, max(0, maxWidth), layout)
}

// SplitVertical allocates clipped stacks from the remaining height. Fixed
// tracks and gaps are reserved first, then Dynamic, then Flex.
// As with Split, populate the children before resuming the parent.
func (u *UI) SplitVertical(sizes ...ColumnSize) []*UI {
	return u.splitVertical(u.AvailableHeight(), sizes...)
}

func (u *UI) splitVertical(space float32, sizes ...ColumnSize) []*UI {
	n := len(sizes)
	if n == 0 || !u.valid() {
		return nil
	}
	u.finishColumns()
	gap := u.Theme.Gap
	if n > 1 {
		gap = min(gap, space/float32(n-1))
	}
	u.measureTracks(n, sizes, true)
	at := func(i int) ColumnSize { return u.trackSize(i, sizes) }
	factors := columnScale("SplitVertical", max(0, float64(space)-float64(gap)*float64(n-1)), n, at)
	u.vertical = true
	u.children = make([]UI, n)
	parts := make([]*UI, n)
	for j := range sizes {
		if j > 0 {
			u.y += gap
		}
		h := factors.width(at(j))
		b := Rect{X: u.x, Y: u.y, W: u.w, H: h}
		v := &viewport{box: b, clip: u.visible(b), parent: u.view}
		u.children[j] = u.child(b.X, b.Y, b.W, b.Y+h, v)
		u.children[j].preferred = u.preferred
		parts[j] = &u.children[j]
		u.y += h
	}
	u.y += u.Theme.Gap
	u.trailingGap = u.Theme.Gap
	return parts
}

func (u *UI) child(x, y, w, bottom float32, view *viewport) UI {
	return UI{Theme: u.Theme, Direction: u.Direction, Width: w, Height: u.Height, x: x, y: y, w: w, bottom: bottom,
		frameState: u.frameState, input: u.input, disabled: u.disabled, scope: u.scope, form: u.form, view: view}
}

// Stack reserves one row and lays out each layer from its top left, in paint
// order. Layers share input and IDs. Drawing and hit testing are clipped to
// the row. Use non-interactive backgrounds behind interactive widgets.
func (u *UI) Stack(height float32, layers ...func(*UI)) {
	if !u.valid() || height <= 0 {
		return
	}
	b := u.nextRow(height)
	view := &viewport{parent: u.view, box: b, clip: u.visible(b)}
	for _, layout := range layers {
		if layout != nil {
			body := u.child(b.X, b.Y, b.W, b.Y+b.H, view)
			body.preferred = u.preferred
			layout(&body)
			body.finishColumns()
			body.finished = true
		}
	}
}

// Columns starts n equal-width stacks separated by Theme.Gap. The next widget
// or layout group on u resumes below the tallest stack and ends all n handles.
// A count of zero returns no columns.
func (u *UI) Columns(n int) []*UI {
	if n < 0 {
		panic("goi: negative column count")
	}
	return u.split(n, nil)
}

// Split starts a group like Columns with explicit widths. Gaps and Fixed
// widths are reserved first, then Dynamic widths. Flex columns share the
// remainder. Dynamic widths shrink proportionally before Fixed widths.
func (u *UI) Split(sizes ...ColumnSize) []*UI {
	return u.split(len(sizes), sizes)
}

func (u *UI) split(n int, sizes []ColumnSize) []*UI {
	if n == 0 {
		return nil
	}
	valid := u.valid()
	u.finishColumns()
	gap := u.Theme.Gap
	available := max(0, float64(u.w)-float64(gap)*float64(n-1))
	u.measureTracks(n, sizes, false)
	at := func(i int) ColumnSize { return u.trackSize(i, sizes) }
	scale := columnScale("Split", available, len(sizes), at)
	// Own the regions separately from the returned slice: callers may reorder
	// the handles without changing which columns participate in layout.
	u.children = make([]UI, n)
	cols := make([]*UI, n)
	x := u.x
	for i := range cols {
		width := float32(available / float64(n))
		if sizes != nil {
			width = scale.width(at(i))
		}
		left := u.rowX(Rect{X: u.x, W: u.w}, x, width)
		u.children[i] = u.child(left, u.y, width, u.bottom, u.view)
		if u.tracks != nil && (u.tracks[i].size.dynamic || u.tracks[i].size.flex) {
			u.children[i].preferred = &u.tracks[i].width
		}
		u.children[i].finished = !valid
		cols[i] = &u.children[i]
		x += width + gap
	}
	return cols
}

type columnFactors struct{ fixed, dynamic, flex float64 }

func columnScale(widget string, available float64, n int, at func(int) ColumnSize) columnFactors {
	var fixed, dynamic, weight float64
	for i := range n {
		size := at(i)
		v := float64(size.value)
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || size.flex && v == 0 {
			panic(fmt.Sprintf("goi: invalid %s size at column %d: %v", widget, i, v))
		}
		if size.dynamic {
			dynamic += v
		} else if size.flex {
			weight += v
		} else {
			fixed += v
		}
	}
	factors := columnFactors{fixed: 1, dynamic: 1}
	if fixed > available {
		factors.fixed, factors.dynamic = available/fixed, 0
	} else if dynamic > available-fixed {
		factors.dynamic = (available - fixed) / dynamic
	} else if weight > 0 {
		factors.flex = (available - fixed - dynamic) / weight
	}
	return factors
}

func (f columnFactors) width(size ColumnSize) float32 {
	factor := f.fixed
	if size.dynamic {
		factor = f.dynamic
	} else if size.flex {
		factor = f.flex
	}
	return float32(float64(size.value) * factor)
}

// Row is the callback form of Columns. Its callbacks use the original receiver
// as their current column. Prefer Columns when passing regions to helpers.
func (u *UI) Row(columns ...func()) {
	if len(columns) == 0 || !u.valid() {
		return
	}
	u.finishColumns()
	x, y, w := u.x, u.y, u.w
	gap := u.Theme.Gap
	n := len(columns)
	cw := max(0, (w-gap*float32(n-1))/float32(n))
	bottom, trailing := y, u.trailingGap
	preferred := u.preferred
	var widest float32
	for j, column := range columns {
		if preferred != nil {
			u.preferred = new(float32)
		}
		u.x, u.y, u.w = x+float32(j)*(cw+gap), y, cw
		u.trailingGap = 0
		column()
		u.finishColumns()
		if u.y > bottom {
			bottom, trailing = u.y, u.trailingGap
		}
		if preferred != nil {
			widest = max(widest, *u.preferred)
		}
	}
	u.preferred, u.trailingGap = preferred, trailing
	u.prefer(widest*float32(n) + gap*float32(n-1))
	u.x, u.y, u.w = x, bottom, w
}
