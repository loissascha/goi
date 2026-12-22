//go:build !sdl3

package goi

import (
	"fmt"
	"slices"
	"testing"
)

func testItems(n int) []CollectionItem {
	items := make([]CollectionItem, n)
	for j := range items {
		id := fmt.Sprintf("item%d", j)
		items[j] = CollectionItem{ID: id, Label: id}
	}
	return items
}

func TestCollectionSelection(t *testing.T) {
	items := testItems(8)
	items[1].Disabled = true
	var sel Selection
	var result CollectionResult
	s, draw := widgetFrames(t, func(u *UI) {
		result = u.ListCollection("files", items, &sel, 180, CollectionOptions{Multi: true})
		if u.State("files").Changed != result.Changed {
			t.Error("change state mismatch")
		}
	})
	click := func(j int, m Modifiers) {
		s.mods = m
		y := float32(34 + j*38)
		s.button(50, y, true)
		s.button(50, y, false)
		s.mods = 0
		draw()
	}
	click(0, 0)
	click(1, 0)
	if result.Changed || !sel.Contains("item0") {
		t.Fatal(sel)
	}
	click(3, ModShift)
	if !slices.Equal(sel.IDs, []string{"item0", "item2", "item3"}) {
		t.Fatal(sel)
	}
	click(2, ModShortcut)
	if !slices.Equal(sel.IDs, []string{"item0", "item3"}) {
		t.Fatal(sel)
	}
	items[0], items[2] = items[2], items[0]
	draw()
	click(3, ModShift)
	if !slices.Equal(sel.IDs, []string{"item2", "item0", "item3"}) {
		t.Fatal("anchor after reorder", sel)
	}
	items = items[2:]
	draw()
	click(1, ModShift)
	if !slices.Equal(sel.IDs, []string{"item3"}) {
		t.Fatal("hidden anchor", sel)
	}
	s.send("files", action{key: keySelectAll})
	draw()
	if len(sel.IDs) != 6 {
		t.Fatal(sel)
	}
	s.contextClick(50, 35)
	draw()
	if result.Context != "item0" || len(sel.IDs) != 6 {
		t.Fatal("context", result, sel)
	}
	click(0, 0)
	click(0, 0)
	if result.Activated != "item0" {
		t.Fatal(result)
	}
	s.send("files", action{key: keyEnd})
	draw()
	if sel.Cursor != "item7" || s.views[0].offset == 0 {
		t.Fatal("reveal", sel)
	}
	s.send("files", action{text: "ITEM4"})
	draw()
	if sel.Cursor != "item4" {
		t.Fatal("prefix", sel)
	}
	s.send("files", action{key: keyEnter})
	draw()
	if result.Activated != "item4" {
		t.Fatal(result)
	}
}

func TestActivateOnSingleClick(t *testing.T) {
	items := testItems(4)
	items[2].Disabled = true
	var sel Selection
	var result CollectionResult
	opts := CollectionOptions{Multi: true, MinCellWidth: 160, Style: ListStyle{RowHeight: 60}}
	s, draw := widgetFrames(t, func(u *UI) {
		result = u.GridView("g", items, &sel, 120, opts)
	})
	click := func(x, y float32, mods Modifiers, want string) {
		t.Helper()
		s.mods = mods
		s.button(x, y, true)
		s.button(x, y, false)
		s.mods = 0
		draw()
		if result.Activated != want {
			t.Fatalf("click at %v,%v: got %+v, want activation %q", x, y, result, want)
		}
	}
	click(50, 40, 0, "")
	opts.ActivateOnSingleClick = true
	click(250, 40, 0, "item1")
	if !result.Changed || sel.Cursor != "item1" {
		t.Fatal(result, sel)
	}
	click(250, 40, 0, "") // Second half of a double-click.
	click(50, 100, 0, "") // Disabled.
	click(50, 40, ModShortcut, "")
	click(250, 100, ModShift, "")
	s.contextClick(50, 40)
	draw()
	if result.Context != "item0" || result.Activated != "" {
		t.Fatal(result)
	}
	for _, k := range []key{keyRight, keySpace} {
		s.send("g", action{key: k})
		draw()
		if result.Activated != "" {
			t.Fatal(k, result)
		}
	}
	s.send("g", action{key: keyEnter})
	draw()
	if result.Activated == "" || result.Activated != sel.Cursor {
		t.Fatal(result, sel)
	}
}

func TestDPadGridActivation(t *testing.T) {
	items := testItems(6)
	var sel Selection
	var result CollectionResult
	s, draw := widgetFrames(t, func(u *UI) {
		result = u.GridView("g", items, &sel, 120, CollectionOptions{
			ActivateOnSingleClick: true, MinCellWidth: 160, Style: ListStyle{RowHeight: 60},
		})
		u.Button("below", "Below")
	})
	in := s.backendInput()
	in.DPad(keyNone, 300)
	draw()
	in.DPad(keyDown, 300)
	in.DPad(keyRight, 300)
	in.DPad(keyRight, 300) // No wrapping at the right edge.
	draw()
	if result.Activated != "" || sel.Cursor != "item1" {
		t.Fatal(result, sel)
	}
	in.DPad(keyDown, 300)
	in.DPad(keyDown, 300)
	draw()
	if result.Activated != "" || sel.Cursor != "item5" || s.views[0].offset == 0 {
		t.Fatal(result, sel)
	}
	in.DPad(keyEnter, 300)
	draw()
	if result.Activated != "item5" {
		t.Fatal(result)
	}
	in.DPad(keyDown, 300)
	draw()
	if s.focus != "below" || result.Activated != "" {
		t.Fatal(s.focus, result)
	}
}

func TestGridLayoutAndVirtualDrawing(t *testing.T) {
	items := testItems(10000)
	var sel Selection
	var cells []CollectionCell
	o := CollectionOptions{Multi: true, MinCellWidth: 120, Style: ListStyle{RowHeight: 50}, Layout: func(u *UI, c CollectionCell) {
		cells = append(cells, c)
		u.Label(c.Item.Label)
		u.Button("action", "More")
	}}
	s, draw := widgetFrames(t, func(u *UI) {
		cells = nil
		u.GridView("g", items, &sel, 100, o)
	})
	// A scrollbar takes the third column away.
	if len(cells) != 4 || cells[3].Item.ID != "item3" {
		t.Fatal(len(cells))
	}
	s.button(250, 40, true)
	s.button(250, 40, false)
	draw()
	s.send("g", action{key: keyDown, shift: true})
	draw()
	if !slices.Equal(sel.IDs, []string{"item1", "item2", "item3"}) {
		t.Fatal(sel)
	}
	o.Reveal = "item9999"
	draw()
	if cells[len(cells)-1].Item.ID != "item9999" {
		t.Fatal("last item hidden")
	}
	items = items[:6]
	o.Reveal = ""
	draw()
	if len(cells) != 6 || s.views[0].offset != 0 {
		t.Fatal("shrink", len(cells))
	}
}

func TestTreeCollection(t *testing.T) {
	nodes := []CollectionItem{{ID: "folder", Label: "Folder", Children: testItems(3)}}
	var sel Selection
	var result CollectionResult
	s, draw := widgetFrames(t, func(u *UI) {
		result = u.TreeCollection("folders", nodes, &sel, 200, CollectionOptions{Multi: true, DragGroup: "tree", DropGroup: "tree"})
	})
	s.button(36, 38, true)
	s.button(36, 38, false)
	draw()
	if result.Toggled != "folder" || len(sel.IDs) > 0 || !nodes[0].Expanded {
		t.Fatal(result, sel)
	}
	s.send("folders", action{key: keyHome})
	s.send("folders", action{key: keyRight})
	draw()
	if sel.Cursor != "item0" {
		t.Fatal(sel)
	}
	s.button(75, 38, true)
	s.button(75, 80, false)
	draw()
	if result.Drop != nil {
		t.Fatal("dropped into descendant")
	}
	s.send("folders", action{key: keyLeft})
	s.send("folders", action{key: keyLeft})
	draw()
	if sel.Cursor != "folder" || nodes[0].Expanded {
		t.Fatal(sel)
	}
}

func TestCollectionDrop(t *testing.T) {
	items := testItems(6)
	var left, right Selection
	left.Set("item2", "item0", "filtered")
	dest := []CollectionItem{{ID: "folder", Branch: true}}
	var result CollectionResult
	var reverse bool
	s, draw := widgetFrames(t, func(u *UI) {
		cols := u.Columns(2)
		source := func() {
			cols[0].ListCollection("a", items, &left, 160, CollectionOptions{Multi: true, DragGroup: "file"})
		}
		if !reverse {
			source()
		}
		result = cols[1].TreeCollection("b", dest, &right, 160, CollectionOptions{DropGroup: "file"})
		if reverse {
			source()
		}
	})
	for _, reverse = range []bool{false, true} {
		s.button(50, 39, true)
		s.motion(290, 39)
		draw()
		if result.Drop != nil {
			t.Fatal("premature drop")
		}
		s.mods = ModAlt
		s.button(290, 39, false)
		draw()
		d := result.Drop
		if d == nil || d.Source != "a" || d.Position != DropInto || d.Target != "folder" || d.Modifiers != ModAlt || !slices.Equal(d.IDs, []string{"item0", "item2"}) {
			t.Fatal(d)
		}
		s.mods = 0
		draw()
		if result.Drop != nil {
			t.Fatal("repeated drop")
		}
		s.button(50, 39, true)
		s.motion(290, 39)
		s.escape()
		s.button(290, 39, false)
		draw()
		if result.Drop != nil || s.itemDrag != nil || s.capture != "" {
			t.Fatal("cancel")
		}
	}
	s.button(50, 39, true)
	s.button(290, 21, false)
	draw()
	if result.Drop == nil || result.Drop.Position != DropBefore {
		t.Fatal("one-frame drag", result)
	}
}

func TestCollectionDropGuardsAndEdgeScroll(t *testing.T) {
	items := testItems(30)
	var sel Selection
	var result CollectionResult
	o := CollectionOptions{DragGroup: "a", DropGroup: "b"}
	s, draw := widgetFrames(t, func(u *UI) {
		result = u.ListCollection("files", items, &sel, 120, o)
	})
	s.button(50, 35, true)
	s.button(50, 90, false)
	draw()
	if result.Drop != nil || result.Changed {
		t.Fatal("mismatched groups", result)
	}
	o.DropGroup = "a"
	draw()
	s.button(50, 35, true)
	s.motion(50, 135)
	draw()
	if s.views[0].offset == 0 {
		t.Fatal("no edge scroll")
	}
	s.cancelDrag()
	s.button(50, 135, false)
	draw()
	if result.Drop != nil || result.Changed {
		t.Fatal("canceled drag", result)
	}
	s.button(50, 35, true)
	s.button(50, 112, false)
	draw()
	if result.Drop == nil || result.Drop.Position != DropAfter || result.Drop.Target != "item2" {
		t.Fatal(result.Drop)
	}
}

func TestCollectionLayoutScopedControls(t *testing.T) {
	items := testItems(3)
	var sel Selection
	var clicked string
	s, draw := widgetFrames(t, func(u *UI) {
		u.ListCollection("items", items, &sel, 90, CollectionOptions{Layout: func(row *UI, c CollectionCell) {
			if row.Button("action", "Choose") {
				clicked = c.Item.ID
			}
		}})
	})
	s.button(65, 67, true)
	s.button(65, 67, false)
	items[0], items[1] = items[1], items[0]
	draw()
	if clicked != "item1" || len(sel.IDs) != 0 {
		t.Fatal(clicked, sel)
	}
	if s.hit(65, 112) != "" {
		t.Fatal("item control escaped viewport")
	}
}
