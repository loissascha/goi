//go:build !sdl3

package goi

import (
	"strings"
	"testing"
)

func BenchmarkScrollAreaGutter(b *testing.B) {
	for _, name := range []string{"Visible", "Hidden"} {
		b.Run(name, func(b *testing.B) {
			style := ScrollbarStyle{Hidden: name == "Hidden"}
			var offset float32
			_, draw := widgetFrames(b, func(u *UI) {
				u.ScrollArea("page", 200, &offset, func(body *UI) {
					for range 4 {
						body.Label("Section")
						body.Space(150)
					}
				}, style)
			})
			draw()
			b.ReportAllocs()
			for b.Loop() {
				offset = float32((int(offset) + 10) % 500)
				draw()
			}
		})
	}
}

func TestHiddenScrollbarDpad(t *testing.T) {
	var offset float32
	var sel Selection
	items := testItems(10)
	s, draw := widgetFrames(t, func(u *UI) {
		u.ScrollArea("page", 120, &offset, func(body *UI) {
			body.Label("Heading")
			body.HorizontalCollection("row", items, &sel, 100, CollectionOptions{CellWidth: 120})
			body.Button("next", "Next")
		}, ScrollbarStyle{Hidden: true})
	})
	s.focus = "row"
	sel.Cursor = items[0].ID
	s.dpad(keyDown, 300)
	for range 3 {
		draw()
	}
	if offset <= 0 || s.focus != "next" || s.views[0].hasScrollbar() || !s.views[1].xAxis.hasScrollbar() {
		t.Fatal(offset, s.focus)
	}
}

func TestHiddenScrollbar(t *testing.T) {
	var offset, width float32
	style := ScrollbarStyle{Width: 24}
	s, draw := widgetFrames(t, func(u *UI) {
		u.ScrollArea("page", 100, &offset, func(body *UI) {
			width = body.AvailableWidth()
			body.Button("edge", "Edge")
			body.Space(300)
		}, style)
	})
	draw()
	b := s.views[0].box
	x, y := b.X+b.W-2, b.Y+10
	s.button(x, y, true)
	if width != b.W-24 || s.scrollDrag != "page" {
		t.Fatal(width, s.scrollDrag)
	}
	style.Hidden = true
	draw()
	if width != b.W || s.scrollDrag != "" || s.views[0].hasScrollbar() {
		t.Fatal(width, s.scrollDrag)
	}
	s.button(x, y, false)
	s.button(x, y, true)
	if s.capture != "edge" || s.scrollDrag != "" {
		t.Fatal(s.capture, s.scrollDrag)
	}
	s.button(x, y, false)
	s.backendInput().SetPosition(x, y)
	s.wheel(40)
	draw()
	if width != b.W || offset != 40 {
		t.Fatal(width, offset)
	}
	style.Hidden = false
	draw()
	if width != b.W-24 || offset != 40 {
		t.Fatal(width, offset)
	}
}

func TestHiddenScrollbarAxes(t *testing.T) {
	var state ScrollState
	var sel Selection
	items := testItems(20)
	source := GridSource{
		Count: len(items),
		Row:   func(i int) CollectionItem { return items[i] },
		Text:  func(i int, column string) string { return items[i].ID },
	}
	cols := []GridColumn{{ID: "id", Width: 700}}
	s, draw := widgetFrames(t, func(u *UI) {
		u.ScrollArea2D("page", 100, 700, &state, func(body *UI) {
			body.Space(400)
		}, ScrollbarStyle{Hidden: true})
		u.DataGrid("grid", cols, source, &sel, 120, GridOptions{Style: TableStyle{HideScrollbar: true, HeaderHeight: 20}})
	})
	draw()
	for _, v := range s.views {
		x := v.xAxis
		if v.hasScrollbar() || x.hasScrollbar() || v.box.H != 100 || x.box.W != v.box.W || x.limit != 700-v.box.W || v.limit <= 0 {
			t.Fatal(v.id, v.box, x.box, v.limit, x.limit)
		}
		s.backendInput().SetPosition(v.box.X+10, v.box.Y+10)
		s.scrollPrecise(30, 40)
		if v.offset != 40 || x.offset != 30 {
			t.Fatal(v.id, v.offset, x.offset)
		}
	}
}

func TestHiddenScrollbarRows(t *testing.T) {
	var sel Selection
	var index int
	var node string
	items := testItems(25)
	list := ListStyle{HideScrollbar: true}
	s, draw := widgetFrames(t, func(u *UI) {
		u.ListView("list", []string{"a", "b", "c"}, &index, 40, list)
		u.TreeView("tree", []TreeNode{{ID: "a"}, {ID: "b"}}, &node, 40, TreeStyle{Rows: list})
		u.Table("table", TableColumns("Title"), [][]string{{"a"}, {"b"}}, &index, 60, TableStyle{HideScrollbar: true})
		u.GridView("grid", items, &sel, 60, CollectionOptions{HideScrollbar: true, MinCellWidth: u.AvailableWidth() / 3})
		u.Theme.Styles = &WidgetStyles{Scrollbar: ScrollbarStyle{Hidden: true}}
		u.ListCollection("themed", items, &sel, 40)
	})
	draw()
	for _, v := range s.views {
		if v.limit <= 0 || v.hasScrollbar() || v.contentWidth() != v.box.W {
			t.Fatal(v.id, v.limit, v.contentWidth(), v.box.W)
		}
	}
}

func TestHiddenScrollbarTextReflow(t *testing.T) {
	value := strings.Repeat("W", 16) + "\nshort"
	opts := TextAreaOptions{LineHeight: 20}
	s, draw := widgetFrames(t, func(u *UI) {
		u.Theme.Styles = &WidgetStyles{Scrollbar: ScrollbarStyle{Width: 120}}
		u.TextArea("code", "", &value, 28, opts)
	})
	for _, hidden := range []bool{false, true, false} {
		opts.HideScrollbar = hidden
		draw()
		want := float32(40)
		if hidden {
			want = 20
		}
		if v := s.views[0]; v.limit != want || v.hasScrollbar() == hidden {
			t.Fatal(hidden, v.limit, v.hasScrollbar())
		}
	}
}
