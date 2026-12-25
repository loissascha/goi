//go:build !sdl3

package goi

import (
	"image/color"
	"testing"
)

func TestCollectionMiddleClick(t *testing.T) {
	for _, kind := range []string{"list", "tree", "tiles", "table"} {
		t.Run(kind, func(t *testing.T) {
			items := testItems(80)
			var sel Selection
			sel.Set("item0")
			var result CollectionResult
			s, draw := widgetFrames(t, func(u *UI) {
				u.Button("other", "Other")
				o := CollectionOptions{Style: ListStyle{RowHeight: 32}}
				switch kind {
				case "list":
					result = u.ListCollection("g", items, &sel, 190, o)
				case "tree":
					result = u.TreeCollection("g", items, &sel, 190, o)
				case "tiles":
					result = u.GridView("g", items, &sel, 190, o)
				case "table":
					source := GridSource{Count: len(items), Row: func(j int) CollectionItem { return items[j] },
						Text: func(j int, _ string) string { return items[j].Label }}
					result = u.DataGrid("g", []GridColumn{{ID: "name"}}, source, &sel, 190).CollectionResult
				}
			})
			s.focus, s.keyboardFocus = "other", true
			s.views[0].offset = 120
			draw()
			in := s.backendInput()
			button := func(n int, down bool) {
				b := intersectRect(s.collectionAt("g").cells[n].box, s.views[0].box)
				in.Auxiliary(b.X+b.W/2, b.Y+b.H/2, true, down)
			}
			check := func(want string) {
				t.Helper()
				draw()
				if result != (CollectionResult{MiddleClicked: want}) || s.focus != "other" || !s.keyboardFocus ||
					len(sel.IDs) != 1 || sel.IDs[0] != "item0" || sel.Cursor != "item0" {
					t.Fatalf("want %q, got %+v focus=%q selection=%+v", want, result, s.focus, sel)
				}
			}
			id := s.collectionAt("g").cells[1].id
			button(1, true)
			check("")
			button(1, false)
			check(id)
			check("")
			button(1, true)
			button(2, false)
			check("")
			button(1, true)
			s.cancelPointers()
			button(1, false)
			check("")
			items = items[:1]
			items[0].Disabled = true
			draw()
			button(0, true)
			button(0, false)
			b := s.views[0].box
			for _, down := range []bool{true, false} {
				in.Auxiliary(b.X+20, b.Y+b.H-10, true, down)
			}
			check("")
		})
	}
}

func TestCollectionOuterFocus(t *testing.T) {
	for _, kind := range []string{"list", "tree", "table"} {
		t.Run(kind, func(t *testing.T) {
			var sel Selection
			var always bool
			s, r, draw := focusFrames(t, func(u *UI) {
				u.SetAccessibility(AccessibilityOptions{AlwaysShowFocus: always})
				o := CollectionOptions{Style: ListStyle{FocusIndicator: FocusNone, KeyboardFocus: FocusNone}}
				switch kind {
				case "list":
					u.ListCollection("g", nil, &sel, 150, o)
				case "tree":
					u.TreeCollection("g", nil, &sel, 150, o)
				case "table":
					u.DataGrid("g", nil, GridSource{}, &sel, 150, GridOptions{Style: TableStyle{FocusIndicator: FocusNone, KeyboardFocus: FocusNone}})
				}
			})
			draw()
			s.focus = "g"
			for _, keyboard := range []bool{false, true} {
				s.keyboardFocus = keyboard
				draw()
				if got := r.commands.Frame.Pixels.RGBAAt(22, 100); got != color.RGBA(s.theme.Surface) {
					t.Fatalf("keyboard=%v: unexpected outer mark %v", keyboard, got)
				}
			}
			always = true
			draw()
			if got := r.commands.Frame.Pixels.RGBAAt(22, 100); got != (color.RGBA{A: 255}) {
				t.Fatal("missing accessibility ring", got)
			}
		})
	}
}
