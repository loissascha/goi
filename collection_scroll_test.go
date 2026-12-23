//go:build !sdl3

package goi

import (
	"slices"
	"testing"
)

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
	for _, name := range []string{"List", "Tree", "DataGrid", "DataGridDrag"} {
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
