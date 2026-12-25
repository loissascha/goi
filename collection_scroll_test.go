//go:build !sdl3

package goi

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestGridWheelMotion(t *testing.T) {
	items := testItems(80)
	var sel Selection
	var opts CollectionOptions
	s, draw := widgetFrames(t, func(u *UI) {
		u.GridView("g", items, &sel, 200, opts)
	})
	now := time.Time{}
	s.clock = &now
	in := s.backendInput()
	in.SetPosition(40, 40)
	check := func(dt time.Duration, want float32, active bool) {
		t.Helper()
		now = now.Add(dt)
		draw()
		v := s.views[0]
		if v.offset != want || v.wheelMotion.active() != active {
			t.Fatalf("offset %v, active %v; want %v, %v", v.offset, v.wheelMotion.active(), want, active)
		}
	}
	s.verticalWheel(40, &now)
	s.verticalWheel(40, &now)
	check(0, 0, true)
	check(60*time.Millisecond, 60, true)
	s.verticalWheel(40, &now)
	check(60*time.Millisecond, 105, true)
	s.verticalWheel(-40, &now)
	check(60*time.Millisecond, 75, true)
	check(60*time.Millisecond, 65, false)
	s.verticalWheel(40, &now)
	check(30*time.Millisecond, 82.5, true)
	in.Scroll(0, 0.25)
	check(0, 82.75, false)
	check(time.Second, 82.75, false)
	s.verticalWheel(40, &now)
	opts.Reveal = "item0"
	check(30*time.Millisecond, 0, false)
	opts.Reveal = ""
	s.verticalWheel(40, &now)
	check(time.Second, 40, false)
}

func TestFlingEdges(t *testing.T) {
	var state ScrollState
	var inner float32
	s, draw := widgetFrames(t, func(u *UI) {
		u.ScrollArea2D("outer", 150, 600, &state, func(c *UI) {
			c.ScrollArea("inner", 100, &inner, func(list *UI) { list.Space(300) })
			c.Space(400)
		})
	})
	in := s.backendInput()
	in.SetPosition(40, 40)
	if in.Fling(-1, -1) || !in.Fling(0, 250) {
		t.Fatal("expected to move only toward the bottom")
	}
	draw()
	if inner <= 0 || state.Offset.Y <= 0 || inner+state.Offset.Y != 250 {
		t.Fatal("nested fling lost excess movement", inner, state.Offset)
	}
	if !in.Fling(0, 1000) || in.Fling(0, 1) || !in.Fling(1000, 1) || in.Fling(1, 1) {
		t.Fatal("fling should stop when both axes reach their limits")
	}
}

func TestWheelMotionHandoff(t *testing.T) {
	if Backend == "goiweb" {
		t.Skip("browser wheel units")
	}
	var state ScrollState
	var sel Selection
	items := testItems(12)
	s, draw := widgetFrames(t, func(u *UI) {
		u.ScrollArea2D("outer", 150, 600, &state, func(c *UI) {
			c.GridView("g", items, &sel, 100, CollectionOptions{
				MinCellWidth: 250, Style: ListStyle{RowHeight: 50},
			})
			c.Space(400)
		})
	})
	now := time.Time{}
	s.clock = &now
	in := s.backendInput()
	in.SetPosition(40, 40)
	in.ScrollSteps(in.LineHeight, in.LineHeight)
	in.ScrollSteps(0, in.LineHeight)
	now = now.Add(60 * time.Millisecond)
	draw()
	if state.Offset != (Point{90, 30}) || s.views[1].offset != 150 {
		t.Fatal(state.Offset, s.views[1].offset)
	}
	state.Offset.X = 5
	now = now.Add(60 * time.Millisecond)
	draw()
	if state.Offset != (Point{5, 40}) || s.views[1].offset != 200 {
		t.Fatal(state.Offset, s.views[1].offset)
	}
}

func TestWheelMotionRedraw(t *testing.T) {
	var offset float32
	s, draw := widgetFrames(t, func(u *UI) {
		u.ScrollArea("area", 100, &offset, func(c *UI) { c.Space(500) })
		u.Space(500)
	})
	app := NewApp(AppOptions{})
	defer app.cancel()
	s.redraw = &redrawState{app: app}
	defer s.redraw.stop()
	s.onDemand = true
	now := time.Time{}
	s.clock = &now
	in := s.backendInput()
	for _, y := range []float32{40, 200} {
		in.SetPosition(40, y)
		in.ScrollSteps(0, in.LineHeight)
		now = now.Add(60 * time.Millisecond)
		draw()
		select {
		case <-app.wake:
		default:
			t.Fatalf("no animation wake at y=%v", y)
		}
		now = now.Add(60 * time.Millisecond)
		draw()
		select {
		case <-app.wake:
			t.Fatalf("idle wake at y=%v", y)
		default:
		}
	}
	want := float32(120)
	if Backend == "goiweb" {
		want = in.LineHeight
	}
	if offset != want || s.scroll != want {
		t.Fatal(offset, s.scroll)
	}
}

func TestTreeBufferReuse(t *testing.T) {
	items := []CollectionItem{{ID: "folder", Expanded: true, Children: testItems(1000)}}
	var sel Selection
	s, draw := widgetFrames(t, func(u *UI) { u.TreeCollection("tree", items, &sel, 200) })
	buffer := func() []collectionRow {
		rows := s.collectionAt("tree").treeBuffer
		for _, row := range rows[:cap(rows)] {
			if row.item != nil {
				t.Fatal("retained application item")
			}
		}
		return rows[:cap(rows)]
	}
	first := buffer()
	items[0].Children[0].ID = "new"
	draw()
	if &buffer()[0] != &first[0] || s.collectionAt("tree").cells[1].id != "new" {
		t.Fatal("missing reuse or stale tree")
	}
	items[0].Expanded = false
	draw()
	if len(buffer()) != 0 {
		t.Fatal("retained collapsed tree")
	}
}

func TestGridWheelAcrossScrollbarReflow(t *testing.T) {
	// Three columns fit before reserving the scrollbar, only two after.
	items := testItems(12)
	var sel Selection
	s, draw := widgetFrames(t, func(u *UI) {
		u.GridView("g", items, &sel, 100, CollectionOptions{
			MinCellWidth: 120, Style: ListStyle{RowHeight: 50},
		})
	})
	s.motion(35, 40)
	for step := 1; step <= 8; step++ {
		s.wheel(25)
		draw()
		if got := s.views[0].offset; got != float32(step*25) {
			t.Fatalf("step %d: offset %v, want %d", step, got, step*25)
		}
	}
	draw()
	cells := s.collectionAt("g").cells
	if cells[len(cells)-1].id != "item11" {
		t.Fatal("last row disappeared on redraw")
	}
	s.wheel(-25)
	draw()
	if got := s.views[0].offset; got != 175 {
		t.Fatalf("reverse wheel: offset %v, want 175", got)
	}
}

func TestGridDragSelectionIndex(t *testing.T) {
	items := testItems(100000)
	items[5].Disabled = true
	index := map[string]int{"item99999": 99999, "item2": 2, "item5": 5, "stale": 3, "past": len(items), "hidden": -1}
	sel := Selection{IDs: []string{"item99999", "item5", "item2", "item2", "stale", "past", "hidden"}}
	calls := 0
	source := GridSource{
		Count: len(items),
		Row:   func(j int) CollectionItem { calls++; return items[j] },
		Index: func(id string) int { return index[id] },
		Text:  func(j int, _ string) string { return items[j].Label },
	}
	s, draw := widgetFrames(t, func(u *UI) {
		u.DataGrid("g", []GridColumn{{ID: "name"}}, source, &sel, 200, GridOptions{Multi: true, DragGroup: "files"})
	})
	check := func(want ...string) {
		t.Helper()
		if got := s.collectionAt("g").selected; !slices.Equal(got, want) {
			t.Fatalf("drag IDs %v, want %v", got, want)
		}
		if source.Index != nil && calls > 20 {
			t.Fatalf("read %d rows for sparse indexed selection", calls)
		}
		calls = 0
	}
	check("item2", "item99999")
	items[2], items[99999] = items[99999], items[2]
	index["item2"], index["item99999"] = 99999, 2
	s.views[0].offset = 12000
	draw()
	check("item99999", "item2")
	source.Index = nil
	draw()
	check("item99999", "item2")
}

// Warm frame construction only: move the viewport without rasterizing or presenting.
func BenchmarkCollectionScroll(b *testing.B) {
	items := testItems(100000)
	folders := testItems(100)
	for j := range folders {
		folders[j].ID = "folder-" + folders[j].ID
		folders[j].Expanded = true
		folders[j].Children = items[j*1000 : (j+1)*1000]
	}
	index := make(map[string]int, len(items))
	for j := range items {
		index[items[j].ID] = j
	}
	source := GridSource{
		Count: len(items),
		Row:   func(j int) CollectionItem { return items[j] },
		Index: func(id string) int { return index[id] },
		Text:  func(j int, _ string) string { return items[j].Label },
	}
	columns := []GridColumn{{ID: "name"}, {ID: "size"}, {ID: "date"}, {ID: "type"}}
	for _, name := range []string{"List", "Tree", "DataGrid", "DataGridDrag", "GridFixed", "GridAuto", "GridVariable", "ParentFixed", "ParentAuto", "ParentVariable", "Stacked"} {
		b.Run(name, func(b *testing.B) {
			cache, err := newTextCache(nil)
			if err != nil {
				b.Fatal(err)
			}
			defer cache.close()
			var sel Selection
			o := GridOptions{Multi: true}
			if name == "DataGridDrag" {
				sel.Set("item99999", "item2", "item50000")
				o.DragGroup = "files"
			}
			s := windowState{cache: cache, theme: Dark(), frame: func(u *UI) {
				switch name {
				case "List":
					u.ListCollection("files", items, &sel, 600)
				case "Tree":
					u.TreeCollection("files", folders, &sel, 600)
				case "GridFixed", "GridAuto", "GridVariable", "ParentFixed", "ParentAuto", "ParentVariable", "Stacked":
					opts := CollectionOptions{
						MinCellWidth: 150, AutoRowHeight: name != "GridFixed" && name != "ParentFixed", Style: ListStyle{RowHeight: 296.5},
						Layout: func(u *UI, cell CollectionCell) {
							u.ImageRatio(nil, 2.0/3)
							u.Label(cell.Item.Label)
							if (name == "GridVariable" || name == "ParentVariable") && cell.Item.ID[len(cell.Item.ID)-1] == '0' {
								u.Space(28)
							}
						},
					}
					if name == "Stacked" {
						u.ScrollArea("page", 600, nil, func(u *UI) {
							for _, id := range []string{"recent", "popular", "new", "saved"} {
								u.Label(id)
								u.GridView(id, items[:10], &sel, AutoHeight, opts)
							}
						})
					} else if strings.HasPrefix(name, "Grid") {
						u.GridView("files", items, &sel, 600, opts)
					} else {
						u.ScrollArea("page", 600, nil, func(u *UI) {
							u.GridView("files", items, &sel, AutoHeight, opts)
						})
					}
				default:
					u.DataGrid("files", columns, source, &sel, 600, o)
				}
			}}
			r := &Renderer{}
			r.commands.ResetAtlas()
			draw := func() {
				r.commands.Begin(800, 680, 1)
				if _, _, err := s.draw(r, 800, 680, 1); err != nil {
					b.Fatal(err)
				}
			}
			for range 3 {
				draw()
			}
			if strings.HasPrefix(name, "Parent") {
				s.views[0].offset = s.views[0].limit * 0.75
			}
			b.ReportAllocs()
			for b.Loop() {
				v := s.views[0]
				v.offset += 37
				if v.offset > v.limit {
					v.offset = 0
				}
				draw()
			}
		})
	}
}
