package goi

import (
	"fmt"
	"math"
)

// ColumnSize describes one column in a Split or Table. Use Fixed or Flex to create it.
type ColumnSize struct {
	value    float32
	flex     bool
	explicit bool
}

// Fixed reserves a nonnegative width in logical units.
func Fixed(width float32) ColumnSize { return ColumnSize{value: width, explicit: true} }

// Flex takes a share of the remaining width proportional to its positive weight.
func Flex(weight float32) ColumnSize { return ColumnSize{value: weight, flex: true, explicit: true} }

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
		u.y = max(u.y, child.y)
		child.finished = true
	}
	u.children = nil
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
// widths are reserved first, then Flex columns share the remainder. If Fixed
// widths alone exceed the available space they shrink proportionally.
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
	scale := columnScale("Split", available, len(sizes), func(i int) ColumnSize { return sizes[i] })
	// Own the regions separately from the returned slice: callers may reorder
	// the handles without changing which columns participate in layout.
	u.children = make([]UI, n)
	cols := make([]*UI, n)
	x := u.x
	for i := range cols {
		width := float32(available / float64(n))
		if sizes != nil {
			width = scale.width(sizes[i])
		}
		u.children[i] = UI{Theme: u.Theme, Width: width, Height: u.Height, x: x, y: u.y, w: width,
			frameState: u.frameState, input: u.input, disabled: u.disabled, view: u.view, finished: !valid}
		cols[i] = &u.children[i]
		x += width + gap
	}
	return cols
}

type columnFactors struct{ fixed, flex float64 }

func columnScale(widget string, available float64, n int, at func(int) ColumnSize) columnFactors {
	var fixed, weight float64
	for i := range n {
		size := at(i)
		v := float64(size.value)
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || size.flex && v == 0 {
			panic(fmt.Sprintf("goi: invalid %s size at column %d: %v", widget, i, v))
		}
		if size.flex {
			weight += v
		} else {
			fixed += v
		}
	}
	fixedScale, flexUnit := 1.0, 0.0
	if fixed > available {
		fixedScale = available / fixed
	} else if weight > 0 {
		flexUnit = (available - fixed) / weight
	}
	return columnFactors{fixedScale, flexUnit}
}

func (f columnFactors) width(size ColumnSize) float32 {
	factor := f.fixed
	if size.flex {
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
	cw := max(0, (w-gap*float32(len(columns)-1))/float32(len(columns)))
	bottom := y
	for j, column := range columns {
		u.x, u.y, u.w = x+float32(j)*(cw+gap), y, cw
		column()
		u.finishColumns()
		bottom = max(bottom, u.y)
	}
	u.x, u.y, u.w = x, bottom, w
}
