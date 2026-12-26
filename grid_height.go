package goi

import "math/bits"

// Unseen rows use the first measured height. A sparse Fenwick tree stores
// deviations from that baseline: uniform grids need no per-row storage.
// Prefix sums, changes and jumps into the middle cost at most O(log rows).
type gridHeights struct {
	count, cols, rows int
	width, estimate   float32
	base              float32
	delta             map[int]float64
	reveal            int
	gutter, measured  bool
	fitHeight         float32
}

func (g *gridHeights) top(row int) float64 {
	y := float64(row) * float64(g.base)
	for ; row > 0 && g.delta != nil; row &= row - 1 {
		y += g.delta[row]
	}
	return y
}

func (g *gridHeights) height(row int) float32 {
	if g.delta == nil {
		return g.base
	}
	return float32(g.top(row+1) - g.top(row))
}

func (g *gridHeights) set(row int, old, h float32) {
	if old == h {
		return
	}
	if g.delta == nil {
		g.delta = make(map[int]float64)
	}
	for i := row + 1; i <= g.rows; i += i & -i {
		g.delta[i] += float64(h) - float64(old)
	}
}

func (g *gridHeights) first(offset float32) int {
	if g.delta == nil {
		return min(g.rows, int(float64(offset)/float64(g.base)))
	}
	row, y := 0, float64(0)
	for step := 1 << (bits.Len(uint(g.rows)) - 1); step > 0; step >>= 1 {
		if next := row + step; next <= g.rows {
			end := y + float64(step)*float64(g.base) + g.delta[next]
			if end <= float64(offset) {
				row, y = next, end
			}
		}
	}
	return row
}

func (g *gridHeights) revealItem(v *viewport) {
	row := g.reveal / g.cols
	v.revealGridRow(float32(g.top(row)), g.height(row))
}

func (v *viewport) clearGridReveal() {
	v.focusReveal = false
	v.rowIndex = 0
	if v.grid != nil {
		v.grid.reveal = -1
	}
}

func (v *viewport) revealGridRow(y, h float32) {
	v.reveal(y, h)
	if !v.autoHeight {
		// After scrolling inside a fixed grid, reveal only the part of
		// the row that fits in its own viewport to the ancestors.
		v.revealY = max(0, y-v.offset)
		v.revealH = min(v.box.H, y+h-v.offset) - v.revealY
	}
}

func (u *UI) initGridHeights(v *viewport, count int, minWidth, estimate float32) {
	var old *gridHeights
	sameSize := false
	for _, prev := range u.input.views {
		if prev.id == v.id {
			old = prev.grid
			sameSize = prev.box.W == v.box.W && prev.box.H == v.box.H
			break
		}
	}
	// Use the last actual overflow decision. Keep the gutter if narrowing
	// the posters alone makes them fit, or width could oscillate forever.
	bar := !v.autoHeight && sameSize && old != nil && old.count == count && old.gutter && v.showScrollbar(true)
	width := v.box.W
	if bar {
		width -= v.bar.Width
	}
	cols := max(1, int(width/minWidth))
	width /= float32(cols)
	g := old
	if old == nil || old.count != count || old.cols != cols || old.width != width || old.estimate != estimate || old.gutter != bar {
		g = &gridHeights{count: count, cols: cols, rows: (count + cols - 1) / cols,
			width: width, estimate: estimate, base: estimate, reveal: -1, gutter: bar}
		if old != nil {
			g.reveal = old.reveal
			if g.reveal >= count {
				g.reveal = -1
			}
			if old.measured && old.estimate == estimate {
				g.base = old.base
			}
			first := old.first(v.offset)
			v.offset = float32(g.top(first*old.cols/cols)) + (v.offset - float32(old.top(first)))
			v.wheelMotion = wheelMotion{}
		}
	}
	v.grid = g
	v.measure(float32(g.top(g.rows)))
	if g.reveal >= 0 {
		g.revealItem(v)
	}
}

func (u *UI) autoGrid(items []CollectionItem, hits *collectionHits, s *Selection, member func(string) bool, o *CollectionOptions, paint TableStyle, align TextAlign) {
	v, g := u.view, u.view.grid
	if v.clip.H <= 0 || v.clip.W <= 0 {
		return
	}
	first := g.first(v.offset + (v.clip.Y - v.box.Y))
	y := v.box.Y + float32(g.top(first)-float64(v.offset))
	start := v.offset
	outer := u.pending == nil
	if outer {
		u.pending = make([]func(), 0, 3*min(g.cols, len(items)))
	}
	for row := first; row < g.rows && y < v.clip.Y+v.clip.H; row++ {
		old := g.height(row)
		cells := items[row*g.cols : min(len(items), (row+1)*g.cols)]
		h := u.autoGridRow(cells, hits, s, member, o, &paint, align, row, y, old)
		if outer {
			draws := u.pending
			u.pending = nil
			for _, draw := range draws {
				draw()
			}
			u.pending = draws[:0]
		}
		if !g.measured {
			// Changing the estimate must not move the first visible row.
			// A parent's clip can also hide rows; preserve its own scroll.
			shift := float32(float64(g.first(start)) * (float64(h) - float64(g.base)))
			v.offset += shift
			start += shift
			if first > 0 && v.clip.Y > v.box.Y && h != g.base {
				u.RequestRedraw()
			}
			g.base, g.measured = h, true
		} else if h-old < 0.001 && old-h < 0.001 {
			// Ignore rounding noise from subtracting fractional scroll positions.
			h = old
		} else {
			g.set(row, old, h)
		}
		if y+h <= y {
			break
		}
		y += h
	}
	if outer {
		u.pending = nil
	}
	total := float32(g.top(g.rows))
	v.measure(total)
	reflow := !g.gutter && v.hasScrollbar()
	if reflow {
		g.gutter = true
	} else if g.gutter {
		// If the content subsequently shrinks, try reclaiming the gutter.
		// A fit caused by the gutter itself stays stable across frames.
		if g.measured && g.fitHeight > total && v.limit == 0 {
			g.gutter = false
			reflow = true
		}
		g.fitHeight = total
	}
	if g.reveal >= 0 {
		g.revealItem(v)
		if reflow || v.offset != start {
			// Recompute the parent request after the internal layout settles.
			v.revealH = 0
		}
	}
	if reflow || v.offset != start {
		u.RequestRedraw()
	}
}

// As in Panel, defer painting until the row is measured. Layout and input
// run once. Each cell reserves its background before its child draws.
func (u *UI) autoGridRow(items []CollectionItem, hits *collectionHits, s *Selection, member func(string) bool, o *CollectionOptions, paint *TableStyle, align TextAlign, row int, y, estimate float32) float32 {
	layout := o.Layout
	v, g := u.view, u.view.grid
	height := float32(0)
	custom := layout != nil
	for j := range items {
		it := &items[j]
		b := Rect{X: v.box.X + float32(j)*g.width, Y: y, W: g.width, H: estimate}
		content := inset(b, paint.CellPadding)
		cell := CollectionCell{Item: *it, Bounds: content, Selected: member(it.ID),
			Focused: u.input.focus == v.id && s.Cursor == it.ID, Text: u.Theme.Text,
			Hovered: u.input.hovered(u.visible(b))}
		if o.Icon != nil {
			cell.Item.Icon = displayIcon(*it, o.Icon)
		}
		if it.Disabled {
			cell.Text = u.Theme.disabledColor()
		} else if cell.Selected {
			cell.Text = paint.SelectionText
		}
		var clip *viewport
		if custom && content.W > 0 {
			// Allow children to grow past the estimate during layout.
			room := content
			room.H = max(estimate, v.box.Y+v.box.H-y)
			clip = &viewport{box: room, clip: u.visible(room), parent: v}
		}
		u.pending = append(u.pending, func() {
			b, cell := b, cell
			b.H = height
			cell.Bounds.H = height
			cell.Hovered = u.input.hovered(u.visible(b))
			u.collectionBackground(b, paint, row, cell.Item.Disabled, cell.Selected, cell.Focused, cell.Hovered)
			if clip != nil {
				clip.box, clip.clip = cell.Bounds, u.visible(cell.Bounds)
			} else if !custom {
				u.drawCollectionItem(cell, true, align)
			}
		})
		if !custom {
			h := u.Theme.FontSize + 6
			if it.Subtitle != "" {
				h *= 2
			}
			if it.Thumbnail != nil || cell.Item.Icon != nil {
				h += max(0, content.W) + 8
			}
			height = max(height, h)
		} else if clip != nil {
			child := u.child(content.X, y, content.W, y+estimate, clip)
			child.disabled = u.disabled || it.Disabled
			child.scope += scopeKey(hits.local) + scopeKey(it.ID)
			layout(&child, cell)
			child.finishColumns()
			child.finished = true
			height = max(height, child.y-y-child.trailingGap)
		}
	}
	height = positive(height, g.estimate)
	for j := range items {
		b := Rect{X: v.box.X + float32(j)*g.width, Y: y, W: g.width, H: height}
		if visible := u.visible(b); visible.W > 0 && visible.H > 0 {
			it := &items[j]
			hits.cells = append(hits.cells, itemHit{id: it.ID, box: b, disabled: it.Disabled, branch: it.Branch || len(it.Children) > 0})
		}
	}
	return height
}
