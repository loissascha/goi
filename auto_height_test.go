//go:build !sdl3

package goi

import "testing"

func TestAutoHeightStack(t *testing.T) {
	items := testItems(10)
	var first, second Selection
	var offset float32
	width := float32(160)
	s, draw := widgetFrames(t, func(u *UI) {
		u.ScrollArea("page", 140, &offset, func(u *UI) {
			opts := CollectionOptions{MinCellWidth: width, Style: ListStyle{RowHeight: 40}}
			u.GridView("first", items, &first, AutoHeight, opts)
			u.GridView("second", items[:5], &second, -1, opts)
		})
	})
	draw()
	check := func(a, b float32) {
		t.Helper()
		p, x, y := s.views[0], s.views[1], s.views[2]
		if x.box.H != a || y.box.H != b || y.box.Y != x.box.Y+a+s.theme.Gap ||
			x.limit != 0 || y.limit != 0 || p.limit != a+b+s.theme.Gap-140 || x.contentWidth() != p.contentWidth() {
			t.Fatal(p, x, y)
		}
	}
	check(200, 120)
	s.x, s.y = 40, 40
	s.wheel(80)
	draw()
	check(200, 120)
	if offset != 80 || s.collectionAt("first").cells[0].id != "item4" {
		t.Fatal(offset, s.collectionAt("first").cells)
	}
	in := s.backendInput()
	in.SetPosition(40, 40)
	if !in.Fling(0, 40) {
		t.Fatal("fling over a grid did not move the page")
	}
	draw()
	if offset != 120 || s.views[1].offset != 0 {
		t.Fatal(offset, s.views[1])
	}
	width = 100
	draw()
	check(160, 80)
	items = items[:5]
	draw()
	check(80, 80)
}

func TestAutoHeightVirtualization(t *testing.T) {
	items := testItems(100000)
	for _, root := range []bool{false, true} {
		for _, variable := range []bool{false, true} {
			var sel Selection
			calls := 0
			grid := func(u *UI) {
				calls = 0
				u.GridView("g", items, &sel, AutoHeight, CollectionOptions{
					MinCellWidth: 160, AutoRowHeight: variable, Style: ListStyle{RowHeight: 50},
					Layout: func(u *UI, c CollectionCell) {
						calls++
						if calls > 16 {
							t.Fatal("offscreen layout", calls)
						}
						if c.Item.ID == "item99999" {
							u.Space(90)
						} else {
							u.Space(50)
						}
					},
				})
			}
			s, draw := widgetFrames(t, func(u *UI) {
				if root {
					grid(u)
				} else {
					u.ScrollArea("page", 140, nil, grid)
				}
			})
			draw()
			s.focus = "g"
			s.send("g", action{key: keyEnd})
			for range 4 {
				draw()
			}
			cells := s.collectionAt("g").cells
			v := s.views[len(s.views)-1]
			if len(cells) == 0 || cells[len(cells)-1].id != "item99999" || v.limit != 0 || v.offset != 0 || calls != len(cells) {
				t.Fatal(root, variable, calls, cells, v)
			}
			last := cells[len(cells)-1].box
			if last.Y+last.H > v.clip.Y+v.clip.H {
				t.Fatal("clipped last row", last, v.clip)
			}
			s.dpad(keyUp, 300)
			draw()
			if sel.Cursor != "item99997" {
				t.Fatal(sel)
			}
			s.send("g", action{key: keyHome})
			draw()
			draw()
			if s.collectionAt("g").cells[0].id != "item0" {
				t.Fatal("home failed")
			}
			for range 7 {
				s.dpad(keyDown, 300)
			}
			draw()
			draw()
			cells = s.collectionAt("g").cells
			if sel.Cursor != "item14" || len(cells) < 2 || cells[len(cells)-2].id != sel.Cursor {
				t.Fatal("D-pad did not reveal the selected row", sel.Cursor, cells)
			}
		}
	}
}

func TestAutoHeightRevealAcrossGutter(t *testing.T) {
	items := testItems(100)
	for _, auto := range []bool{false, true} {
		var sel Selection
		reveal := "item99"
		s, draw := widgetFrames(t, func(u *UI) {
			u.ScrollArea("page", 140, nil, func(u *UI) {
				u.GridView("g", items, &sel, AutoHeight, CollectionOptions{MinCellWidth: 120, AutoRowHeight: auto, Reveal: reveal})
			})
		})
		reveal = ""
		for range 5 {
			draw()
		}
		cells := s.collectionAt("g").cells
		if len(cells) == 0 || cells[len(cells)-1].id != "item99" || s.views[1].revealH != 0 {
			t.Fatal(auto, cells, s.views[1])
		}
	}
}

func TestAutoHeightLists(t *testing.T) {
	tree := testItems(1)
	tree[0].Children = testItems(2)
	tree[0].ID = "parent"
	var sel Selection
	index := -1
	rich := -1
	style := ListStyle{RowHeight: 35}
	s, draw := widgetFrames(t, func(u *UI) {
		u.ScrollArea("page", 100, nil, func(u *UI) {
			u.TreeCollection("tree", tree, &sel, AutoHeight, CollectionOptions{Style: style})
			u.ListCollection("list", tree, &sel, AutoHeight, CollectionOptions{Style: style})
			u.ListItems("rich", []ListItem{{}, {}}, &rich, AutoHeight, style)
			u.ListView("simple", []string{"a", "b", "c"}, &index, AutoHeight, style)
		})
	})
	tree[0].Expanded = true
	draw()
	for j, h := range []float32{105, 35, 70, 105} {
		if v := s.views[j+1]; v.box.H != h || v.limit != 0 {
			t.Fatal(j, v)
		}
	}
	s.send("simple", action{key: keyEnd})
	draw()
	draw()
	if index != 2 || s.views[0].offset != s.views[0].limit {
		t.Fatal(index, s.views[0])
	}
}

func TestAutoHeightPosterReflow(t *testing.T) {
	items := testItems(1)
	var sel Selection
	var width, pageHeight float32
	s, draw := widgetFrames(t, func(u *UI) {
		if pageHeight == 0 {
			pageHeight = (u.AvailableWidth() - 26) / 2
		}
		u.ScrollArea("page", pageHeight, nil, func(u *UI) {
			u.GridView("g", items, &sel, AutoHeight, CollectionOptions{
				MinCellWidth: 400, AutoRowHeight: true,
				Layout: func(u *UI, cell CollectionCell) {
					width = u.AvailableWidth()
					u.Space(width / 2)
				},
			})
		})
	})
	for range 5 {
		draw()
	}
	for range 3 {
		draw()
		if s.views[1].box.W != s.views[0].box.W-gutter || s.views[1].box.H != width/2 || s.views[0].limit != 0 {
			t.Fatal("unstable layout", width, s.views[0], s.views[1])
		}
	}
	pageHeight += 30
	draw()
	if s.views[1].box.W != s.views[0].box.W {
		t.Fatal("did not reclaim gutter", width)
	}
}
