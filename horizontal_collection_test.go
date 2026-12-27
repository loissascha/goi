//go:build !sdl3

package goi

import (
	"testing"
	"time"

	"github.com/loissascha/goi/internal/backend"
)

func TestHorizontalCollectionVirtualization(t *testing.T) {
	items := testItems(100000)
	var sel Selection
	var result CollectionResult
	var layouts, icons, hidden int
	o := CollectionOptions{
		CellWidth: 100, ActivateOnSingleClick: true,
		Layout: func(*UI, CollectionCell) { layouts++ },
		Icon:   func(CollectionItem) *Icon { icons++; return nil },
	}
	s, draw := widgetFrames(t, func(u *UI) {
		layouts, icons = 0, 0
		result = u.HorizontalCollection("movies", items, &sel, 160, o)
		u.Space(400)
		u.HorizontalCollection("hidden", items, &Selection{}, 160, CollectionOptions{
			Layout: func(*UI, CollectionCell) { hidden++ },
			Icon:   func(CollectionItem) *Icon { hidden++; return nil },
		})
	})
	o.Reveal = "item99999"
	draw()
	o.Reveal = ""
	x := s.views[0].xAxis
	cells := s.collectionAt("movies").cells
	if hidden != 0 || layouts != 4 || icons != 4 || len(cells) != 4 || cells[0].id != "item99996" || x.offset != x.limit {
		t.Fatal(hidden, layouts, icons, cells, x.offset, x.limit)
	}
	b := cells[3].box
	if b.X+b.W != x.box.X+x.box.W || b.Y+b.H != x.track().Y {
		t.Fatal(b, x.box)
	}
	s.button(b.X+20, b.Y+10, true)
	s.button(b.X+20, b.Y+10, false)
	draw()
	if result.Activated != "item99999" || sel.Cursor != result.Activated {
		t.Fatal(result, sel)
	}
	items = items[:2]
	draw()
	if s.views[0].xAxis.offset != 0 || s.views[0].box.H != 160 || layouts != 2 {
		t.Fatal(s.views[0], layouts)
	}
	items = nil
	draw()
	if layouts != 0 || icons != 0 {
		t.Fatal(layouts, icons)
	}
}

func homeRowFrames(t testing.TB) (*windowState, func(key)) {
	t.Helper()
	items := testItems(10)
	var page int
	var selections [4]Selection
	s, draw := widgetFrames(t, func(u *UI) {
		u.Tabs("tabs", []string{"Home", "Shows"}, &page)
		u.ScrollArea("page", 200, nil, func(u *UI) {
			for j, id := range []string{"shows", "movies", "recent", "saved"} {
				u.Label(id)
				u.HorizontalCollection(id, items, &selections[j], 150)
			}
		})
	})
	draw()
	s.focus = "tabs"
	return s, func(k key) {
		s.dpad(k, 300)
		for range 3 {
			draw()
		}
	}
}

func TestHorizontalCollectionReturnPastHeader(t *testing.T) {
	s, move := homeRowFrames(t)
	for _, id := range []string{"shows", "movies", "recent", "saved"} {
		move(keyDown)
		if s.focus != id {
			t.Fatalf("Down: got %q, want %q", s.focus, id)
		}
	}
	for _, id := range []string{"recent", "movies", "shows", "shows", "tabs"} {
		before := s.views[0].offset
		move(keyUp)
		after := s.views[0].offset
		if s.focus != id || id != "tabs" && after >= before {
			t.Fatalf("Up: got %q, want %q; scroll %v -> %v", s.focus, id, before, after)
		}
	}
	if s.views[0].offset != 0 {
		t.Fatal("heading still clipped", s.views[0].offset)
	}
}

func TestDpadScrollAreaFooter(t *testing.T) {
	var offset float32
	s, draw := widgetFrames(t, func(u *UI) {
		u.ScrollArea("page", 100, &offset, func(u *UI) {
			u.Button("last", "Last")
			u.Space(90)
			u.Label("Footer")
		})
		u.Button("after", "After")
	})
	s.focus = "last"
	s.dpad(keyDown, 300)
	draw()
	if offset <= 0 || offset != s.views[0].limit || s.focus != "last" {
		t.Fatal(offset, s.views[0].limit, s.focus)
	}
	s.dpad(keyDown, 300)
	draw()
	if s.focus != "after" {
		t.Fatal(s.focus)
	}
}

func BenchmarkHomeRowNavigation(b *testing.B) {
	_, move := homeRowFrames(b)
	move(keyDown)
	move(keyDown)
	b.ReportAllocs()
	for b.Loop() {
		move(keyDown)
		move(keyUp)
	}
}

func TestHorizontalCollectionStack(t *testing.T) {
	items := testItems(20)
	items[18].Disabled = true
	var a, b Selection
	var result CollectionResult
	s, draw := widgetFrames(t, func(u *UI) {
		u.Button("before", "Before")
		u.ScrollArea("page", 160, nil, func(u *UI) {
			result = u.HorizontalCollection("recent", items, &a, 150)
			u.HorizontalCollection("saved", items, &b, 150)
		})
	})
	draw()
	move := func(k key) {
		s.dpad(k, 300)
		for range 3 {
			draw()
		}
	}
	s.focus = "before"
	move(keyDown)
	if s.focus != "recent" || a.Cursor != "item0" || len(a.IDs) != 0 {
		t.Fatal(s.focus, a)
	}
	s.send("recent", action{key: keyEnd})
	draw()
	move(keyLeft)
	if a.Cursor != "item17" {
		t.Fatal(a)
	}
	move(keyRight)
	s.dpad(keyEnter, 300)
	draw()
	x := s.views[1].xAxis
	if result.Activated != "item19" || x.offset != x.limit {
		t.Fatal(result, x)
	}
	move(keyDown)
	if s.focus != "saved" || b.Cursor != "item0" || s.views[0].offset == 0 || s.views[2].xAxis.offset != 0 {
		t.Fatal(s.focus, b, s.views[0])
	}
	move(keyUp)
	if s.focus != "recent" || a.Cursor != "item19" || s.views[1].xAxis.offset != x.limit {
		t.Fatal(s.focus, a, s.views[1].xAxis)
	}
	s.backendInput().SetPosition(60, 90)
	s.scrollPrecise(-100, 0)
	draw()
	s.mods = ModShift
	s.wheel(-20)
	s.mods = 0
	draw()
	if s.views[1].xAxis.offset != x.limit-120 {
		t.Fatal(s.views[1].xAxis)
	}
	before := s.views[0].offset
	s.wheel(40)
	draw()
	if s.views[0].offset != before+40 || s.views[1].xAxis.offset != x.limit-120 {
		t.Fatal(s.views[0], s.views[1].xAxis)
	}
}

func TestHorizontalCollectionReorder(t *testing.T) {
	items := testItems(40)
	var sel Selection
	s, draw := widgetFrames(t, func(u *UI) {
		u.HorizontalCollection("movies", items, &sel, 100)
	})
	s.focus = "movies"
	s.send("movies", action{key: keyEnd})
	draw()
	items[39], items[7] = items[7], items[39]
	s.dpad(keyRight, 300)
	draw()
	if sel.Cursor != "item8" || s.views[0].xAxis.offset != 8*120 {
		t.Fatal(sel, s.views[0].xAxis)
	}
	s.send("movies", action{key: keyHome})
	draw()
	if sel.Cursor != "item0" || s.views[0].xAxis.offset != 0 {
		t.Fatal(sel, s.views[0].xAxis)
	}
}

func TestHorizontalCollectionTouch(t *testing.T) {
	items := testItems(30)
	var sel Selection
	s, draw := widgetFrames(t, func(u *UI) {
		u.ScrollArea("page", 200, nil, func(u *UI) {
			u.HorizontalCollection("movies", items, &sel, 180)
			u.Space(500)
		})
	})
	draw()
	w := backend.Config{Input: s.backendInput(), Scale: 1}
	swipe := func(x, y float32) {
		var touch backend.Touch
		now := time.Now()
		touch.Handle(&w, func() {}, "pointerdown", 1, 200, 120, now)
		touch.Handle(&w, func() {}, "pointermove", 1, x, y, now.Add(50*time.Millisecond))
		touch.Handle(&w, func() {}, "pointerup", 1, x, y, now.Add(60*time.Millisecond))
		touch.Inertia(&w, now.Add(76*time.Millisecond))
		draw()
	}
	swipe(100, 120)
	offset := s.views[1].xAxis.offset
	if offset <= 100 || s.views[0].offset != 0 || sel.Cursor != "" {
		t.Fatal(offset, s.views[0].offset, sel)
	}
	swipe(200, 70)
	if s.views[1].xAxis.offset != offset || s.views[0].offset <= 50 || sel.Cursor != "" {
		t.Fatal(s.views[1].xAxis.offset, s.views[0].offset, sel)
	}
}

func BenchmarkHorizontalCollection(b *testing.B) {
	all := testItems(100000)
	for _, name := range []string{"Short", "Deep", "Remote", "Stacked", "Arrows", "State"} {
		b.Run(name, func(b *testing.B) {
			items := all
			if name == "Short" {
				items = all[:20]
			}
			ids := []string{"recent", "new", "saved", "recommended"}
			var selections [4]Selection
			o := CollectionOptions{CellWidth: 150, Layout: func(u *UI, cell CollectionCell) {
				u.ImageRatio(nil, 2.0/3)
				u.Label(cell.Item.Label)
			}}
			if name == "Arrows" || name == "State" {
				o.Scroll = &HorizontalScroll{}
				if name == "Arrows" {
					o.Arrows = &ScrollArrows{}
				}
			}
			s, _ := widgetFrames(b, func(u *UI) {
				if name == "Stacked" {
					u.ScrollArea("page", 500, nil, func(u *UI) {
						for j, id := range ids {
							u.Label(id)
							u.HorizontalCollection(id, items, &selections[j], 280, o)
						}
					})
				} else {
					u.HorizontalCollection(ids[0], items, &selections[0], 280, o)
				}
			})
			r := &Renderer{}
			r.commands.ResetAtlas()
			draw := func() {
				r.commands.Begin(960, 540, 1)
				if _, _, err := s.draw(r, 960, 540, 1); err != nil {
					b.Fatal(err)
				}
			}
			draw()
			draw()
			row := 0
			if name == "Stacked" {
				row = 1
			}
			s.views[row].xAxis.offset = s.views[row].xAxis.limit * .9
			if name == "Remote" {
				s.focus = ids[0]
				s.send(s.focus, action{key: keyEnd})
			}
			draw()
			key := keyLeft
			b.ReportAllocs()
			for b.Loop() {
				if name == "Remote" {
					s.dpad(key, 540)
					if key == keyLeft {
						key = keyRight
					} else {
						key = keyLeft
					}
				} else {
					x := s.views[row].xAxis
					x.offset += 37
					if x.offset >= x.limit {
						x.offset = x.limit * .9
					}
				}
				draw()
			}
		})
	}
}
