//go:build !sdl3

package goi

import (
	"math"
	"testing"
)

func TestAutoGridRows(t *testing.T) {
	items := testItems(5)
	var sel Selection
	tall := float32(72)
	calls := 0
	s, draw := widgetFrames(t, func(u *UI) {
		calls = 0
		u.GridView("g", items, &sel, 230, CollectionOptions{
			AutoRowHeight: true, MinCellWidth: 160, Style: ListStyle{RowHeight: 10},
			Layout: func(u *UI, cell CollectionCell) {
				calls++
				switch cell.Item.ID {
				case "item1":
					cols := u.Columns(2)
					cols[1].Space(tall)
				case "item4":
					u.Space(55)
				default:
					u.Space(30)
				}
			},
		})
	})
	check := func() {
		t.Helper()
		c := s.collectionAt("g")
		if calls != 5 || len(c.cells) != 5 {
			t.Fatal(calls, c.cells)
		}
		y := s.views[0].box.Y
		for i, h := range []float32{tall, tall, 30, 30, 55} {
			if b := c.cells[i].box; b.H != h || b.Y != y {
				t.Fatal(i, b, h, y)
			}
			if i%2 == 1 {
				y += h
			}
		}
	}
	check()
	s.button(50, s.views[0].box.Y+65, true)
	s.button(50, s.views[0].box.Y+65, false)
	draw()
	if sel.Cursor != "item0" {
		t.Fatal(sel)
	}
	tall = 48
	draw()
	check()
}

func TestAutoGridPosterScroll(t *testing.T) {
	items := testItems(100000)
	var sel Selection
	var reveal string
	var width float32
	calls := 0
	s, draw := widgetFrames(t, func(u *UI) {
		calls = 0
		u.GridView("g", items, &sel, 200, CollectionOptions{
			MinCellWidth: 125, AutoRowHeight: true, Reveal: reveal,
			Layout: func(u *UI, cell CollectionCell) {
				calls++
				width = u.AvailableWidth()
				u.Theme.Gap = 0
				u.ImageRatio(nil, 2.0/3, ImageContain)
				u.Space(25)
			},
		})
		if calls > 9 {
			t.Fatal("laid out offscreen posters", calls)
		}
	})
	draw()
	v := s.views[0]
	if v.grid.width*float32(v.grid.cols) != v.contentWidth() || v.grid.delta != nil {
		t.Fatal(v.grid)
	}
	h := width*1.5 + 25
	if got := s.collectionAt("g").cells[0].box.H; got != h {
		t.Fatal(got, h)
	}
	in := s.backendInput()
	in.SetPosition(40, 40)
	in.Scroll(0, h+15)
	draw()
	first := s.collectionAt("g").cells[0]
	if first.id != items[v.grid.cols].ID || first.box.Y != v.box.Y-15 {
		t.Fatal(first)
	}
	reveal = items[len(items)-1].ID
	draw()
	reveal = ""
	draw()
	// Reveal aligns an oversized poster at the top. Scroll to its bottom.
	in.Scroll(0, h)
	draw()
	c := s.collectionAt("g").cells
	if c[len(c)-1].id != "item99999" || s.views[0].offset != s.views[0].limit {
		t.Fatal(c, s.views[0])
	}
}

func TestAutoGridVariableReveal(t *testing.T) {
	items := testItems(20)
	var sel Selection
	s, draw := widgetFrames(t, func(u *UI) {
		u.GridView("g", items, &sel, 120, CollectionOptions{
			MinCellWidth: 400, AutoRowHeight: true,
			Layout: func(u *UI, cell CollectionCell) {
				if cell.Item.ID == "item19" {
					u.Space(90)
				} else {
					u.Space(40)
				}
			},
		})
	})
	draw()
	s.send("g", action{key: keyEnd})
	draw()
	draw()
	v := s.views[0]
	if v.offset != 19*40+90-120 || v.grid.reveal != -1 || sel.Cursor != "item19" {
		t.Fatal(v, sel)
	}
	if got := s.collectionAt("g").hit(40, v.box.Y+119).id; got != "item19" {
		t.Fatal(got)
	}
}

func TestImageRatioSpace(t *testing.T) {
	widgetFrames(t, func(u *UI) {
		y := u.y
		for _, bad := range []float32{0, -1, float32(math.NaN()), float32(math.Inf(1))} {
			u.ImageRatio(nil, bad)
		}
		u.ImageRatio(nil, 2)
		if u.y != y+u.AvailableWidth()/2+u.Theme.Gap {
			t.Fatal(u.y)
		}
	})
}

func TestGridHeightIndex(t *testing.T) {
	g := gridHeights{rows: 97, base: 44}
	for i := 0; i < g.rows; i++ {
		g.set(i, g.height(i), float32(20+i%11))
	}
	y := float32(0)
	for i := 0; i < g.rows; i++ {
		h := float32(20 + i%11)
		if g.first(y) != i || g.first(y+h-1) != i || g.height(i) != h || g.top(i) != float64(y) {
			t.Fatal(i, y, g.first(y), g.height(i))
		}
		y += h
	}
}

func TestAutoGridReflow(t *testing.T) {
	items := testItems(200)
	var sel Selection
	width := float32(360)
	s, draw := widgetFrames(t, func(u *UI) {
		u.Center(width, func(u *UI) {
			u.GridView("g", items, &sel, 200, CollectionOptions{
				MinCellWidth: 120, AutoRowHeight: true,
				Layout: func(u *UI, cell CollectionCell) {
					u.ImageRatio(nil, 1.37)
					u.Label(cell.Item.Label)
				},
			})
		})
	})
	draw()
	v := s.views[0]
	if v.grid.cols != 2 || v.grid.width != 174 {
		t.Fatal(v.grid)
	}
	v.offset = 10*v.grid.base + 11.25
	draw()
	if v.grid.delta != nil {
		t.Fatal("uniform rows allocated an index")
	}
	width = 215
	draw()
	draw()
	first := s.collectionAt("g").cells[0]
	if first.id != "item20" || first.box.W != 203 || math.Abs(float64(first.box.Y-(v.box.Y-11.25))) > .001 {
		t.Fatal(first, s.views[0].grid)
	}
	items = items[:1]
	draw()
	if s.views[0].offset != 0 || s.views[0].limit != 0 || s.collectionAt("g").cells[0].box.W != width {
		t.Fatal(s.views[0])
	}
}
