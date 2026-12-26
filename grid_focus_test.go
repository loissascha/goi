//go:build !sdl3

package goi

import "testing"

func posterFocusFrames(t testing.TB) (*windowState, *Selection, func()) {
	t.Helper()
	items := testItems(10)
	page := 0
	var sel Selection
	s, _ := widgetFrames(t, func(u *UI) {
		u.Tabs("tabs", []string{"Home", "Shows"}, &page)
		u.Label("Recent")
		u.GridView("grid", items, &sel, AutoHeight, CollectionOptions{
			MinCellWidth: 150, AutoRowHeight: true,
			Layout: func(u *UI, c CollectionCell) { u.Space(320) },
		})
		u.Button("more", "More")
	})
	r := &Renderer{}
	r.commands.ResetAtlas()
	draw := func() {
		r.commands.Begin(960, 540, 1)
		if _, _, err := s.draw(r, 960, 540, 1); err != nil {
			t.Fatal(err)
		}
	}
	draw()
	return s, &sel, draw
}

func BenchmarkGridFocusEntry(b *testing.B) {
	s, _, draw := posterFocusFrames(b)
	b.ReportAllocs()
	for b.Loop() {
		s.focus = "tabs"
		s.dpad(keyDown, 540)
		draw()
	}
}

// Keep the same rows, focus border and surrounding controls on screen
// even on versions that scroll the entire grid into view.
func BenchmarkGridFocusVisible(b *testing.B) {
	s, sel, draw := posterFocusFrames(b)
	sel.Cursor = "item0"
	b.ReportAllocs()
	for b.Loop() {
		s.focus = "tabs"
		s.dpad(keyDown, 540)
		s.scroll = 0
		draw()
	}
}

func TestGridFocusEntry(t *testing.T) {
	s, sel, draw := posterFocusFrames(t)
	s.focus = "tabs"
	s.dpad(keyDown, 540)
	draw()
	v := s.views[0]
	if s.focus != "grid" || v.grid.cols != 6 || s.scroll != 0 || sel.Cursor != "item0" || len(sel.IDs) != 0 {
		t.Fatal(s.focus, v.grid.cols, s.scroll, sel)
	}
	s.dpad(keyDown, 540)
	draw()
	want := v.box.Y + 640 - 540
	if sel.Cursor != "item6" || s.scroll != want {
		t.Fatal(sel, s.scroll, want)
	}
	s.tab(true, 540)
	draw()
	if s.focus != "tabs" || s.scroll > s.theme.Padding {
		t.Fatal(s.focus, s.scroll)
	}
	s.tab(false, 540)
	draw()
	if s.scroll != want || sel.Cursor != "item6" {
		t.Fatal(s.scroll, want, sel)
	}
	s.tab(false, 540)
	draw()
	s.tab(true, 540)
	draw()
	if s.focus != "grid" || s.scroll != s.layoutScroll {
		t.Fatal(s.focus, s.scroll, s.layoutScroll)
	}
}

func TestGridFocusNested(t *testing.T) {
	items := testItems(30)
	for _, height := range []float32{AutoHeight, 160} {
		for _, variable := range []bool{false, true} {
			sel := Selection{Cursor: "item29"}
			s, draw := widgetFrames(t, func(u *UI) {
				u.Button("before", "Before")
				u.ScrollArea("outer", 130, nil, func(u *UI) {
					u.Space(90)
					u.ScrollArea("inner", 110, nil, func(u *UI) {
						u.Space(70)
						u.GridView("g", items, &sel, height, CollectionOptions{
							MinCellWidth: 400, AutoRowHeight: variable, Style: ListStyle{RowHeight: 40},
							Layout: func(u *UI, cell CollectionCell) {
								if cell.Item.ID == "item29" {
									u.Space(85)
								} else {
									u.Space(40)
								}
							},
						})
						u.Space(300)
					})
					u.Space(300)
				})
			})
			draw()
			s.focus = "before"
			s.tab(false, 300)
			for range 6 {
				draw()
			}
			outer, inner, grid := s.views[0], s.views[1], s.views[2]
			cells := s.collectionAt("g").cells
			if len(cells) == 0 || cells[len(cells)-1].id != sel.Cursor {
				t.Fatal(height, variable, cells)
			}
			b := cells[len(cells)-1].box
			if b.Y+b.H != outer.box.Y+outer.box.H || b.Y+b.H != inner.box.Y+inner.box.H ||
				b.Y < grid.clip.Y || grid.revealH != 0 || s.scroll != 0 || variable && b.H != 85 {
				t.Fatal(height, variable, b, outer, inner, grid)
			}
			// A completed entry must not pull the page back during manual scrolling.
			inner.offset -= 20
			draw()
			if s.views[1].offset != inner.offset {
				t.Fatal("repeated reveal", inner.offset, s.views[1].offset)
			}
		}
	}
}

func TestGridFocusEnabled(t *testing.T) {
	items := testItems(8)
	for j := range items {
		items[j].Disabled = j < 5
	}
	sel := Selection{IDs: []string{"item6", "item7"}, Anchor: "item7", Cursor: "item1"}
	var result CollectionResult
	s, draw := widgetFrames(t, func(u *UI) {
		u.Button("before", "Before")
		result = u.GridView("g", items, &sel, AutoHeight, CollectionOptions{
			Multi: true, MinCellWidth: 400, Style: ListStyle{RowHeight: 60},
		})
		u.Button("after", "After")
	})
	s.focus = "before"
	s.tab(false, 300)
	s.dpad(keyEnter, 300)
	draw()
	if sel.Cursor != "item5" || result.Activated != "item5" || result.Changed ||
		sel.Anchor != "item7" || len(sel.IDs) != 2 || sel.IDs[0] != "item6" || sel.IDs[1] != "item7" ||
		s.scroll != s.views[0].box.Y+6*60-300 {
		t.Fatal(sel, result, s.scroll)
	}
	s.tab(true, 300)
	draw()
	for j := range items {
		items[j].Disabled = true
	}
	before := s.scroll
	s.tab(false, 300)
	draw()
	if s.scroll != before || result.Changed || s.views[0].revealH != 0 {
		t.Fatal(s.scroll, before, result)
	}
	items = nil
	draw()
	s.focus = "before"
	s.tab(false, 300)
	draw()
	if s.focus != "after" || result.Changed {
		t.Fatal(s.focus, result)
	}
}

func TestGridFocusFromGridEdge(t *testing.T) {
	items := testItems(8)
	first := Selection{Cursor: "item0"}
	var second Selection
	s, draw := widgetFrames(t, func(u *UI) {
		opts := CollectionOptions{MinCellWidth: 400, Style: ListStyle{RowHeight: 60}}
		u.GridView("first", items[:1], &first, AutoHeight, opts)
		u.GridView("second", items, &second, AutoHeight, opts)
	})
	s.focus = "first"
	s.dpad(keyDown, 300)
	draw() // grid edges are resolved while consuming queued directions
	draw()
	if s.focus != "second" || second.Cursor != "item0" || s.scroll != 0 {
		t.Fatal(s.focus, second, s.scroll)
	}
	// A pointer press supersedes an unconsumed keyboard entry.
	second.Set()
	s.focus = "first"
	s.tab(false, 300)
	y := s.views[1].box.Y + 75
	s.button(50, y, true)
	draw()
	if second.Cursor != "" {
		t.Fatal(second)
	}
	s.button(50, y, false)
	draw()
	if second.Cursor != "item1" || !second.Contains("item1") || s.scroll != 0 {
		t.Fatal(second, s.scroll)
	}
}
