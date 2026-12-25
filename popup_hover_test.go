//go:build !sdl3

package goi

import (
	"image/color"
	"testing"
)

func TestPopupRowHover(t *testing.T) {
	for _, popup := range []string{"menu", "context", "select"} {
		for _, view := range []string{"list", "grid", "auto", "table"} {
			t.Run(popup+"/"+view, func(t *testing.T) {
				items := testItems(3)
				if view == "grid" || view == "auto" {
					items = testItems(6)
				}
				var sel Selection
				selected := items[len(items)-1].ID
				if popup == "context" {
					// Right-clicking an unselected item would select it.
					selected = items[0].ID
				}
				sel.Set(selected)
				row, choice := 2, -1
				var open bool
				var hovered string
				highlight := Color{R: 255, B: 255, A: 255}
				// Leave row paint visible even under a full-width select.
				menu := MenuStyle{Background: Solid(Color{}), HoverBackground: Solid(Color{})}
				actions := []MenuItem{{Label: "A"}, {Label: "B", Action: func() { choice = 1 }}, {Label: "C"}}
				h, err := NewHeadless(HeadlessOptions{Width: 500, Height: 340}, func(u *UI) {
					switch popup {
					case "menu":
						u.MenuBar("view", []MenuItem{{Label: "View", Submenu: actions}}, menu)
					case "context":
						u.Space(u.Theme.Height)
					case "select":
						u.Select("view", "View", []string{"A", "B", "C"}, &choice, &open,
							SelectOptions{Mode: SelectPopup, Style: SelectStyle{Menu: menu}})
					}
					hovered = ""
					o := CollectionOptions{Style: ListStyle{HoverBackground: Solid(highlight)},
						Layout: func(u *UI, cell CollectionCell) {
							if cell.Hovered {
								hovered = cell.Item.ID
							}
							u.Space(38)
						}}
					switch view {
					case "list":
						u.ListCollection("rows", items, &sel, 200, o)
					case "grid", "auto":
						o.AutoRowHeight, o.MinCellWidth, o.Style.RowHeight = view == "auto", 200, 38
						u.GridView("rows", items, &sel, 200, o)
					case "table":
						u.Table("rows", []TableColumn{{Title: "Name"}}, [][]string{{"A"}, {"B"}, {"C"}},
							&row, 200, TableStyle{HoverBackground: Solid(highlight)})
					}
					if popup == "context" {
						u.ContextMenu("rows", actions, menu)
					}
				})
				if err != nil {
					t.Fatal(err)
				}
				defer h.Close()
				draw := func(y int, want bool) {
					t.Helper()
					img, err := h.Draw()
					if err != nil {
						t.Fatal(err)
					}
					if y != 0 {
						painted := img.RGBAAt(215, y) == color.RGBA(highlight)
						if painted != want || view != "table" && (hovered != "") != want {
							t.Fatalf("y=%d: painted=%v hovered=%q, want hover=%v", y, painted, hovered, want)
						}
					}
					if row != 2 || len(sel.IDs) != 1 || sel.IDs[0] != selected || sel.Cursor != selected {
						t.Fatalf("selection changed: row=%d sel=%+v", row, sel)
					}
				}
				draw(0, false)
				if popup == "context" {
					h.s.contextClick(32, 70)
					draw(70, false)
				} else {
					if err := h.Click("view"); err != nil {
						t.Fatal(err)
					}
					draw(0, false)
				}
				if h.s.popup == nil {
					t.Fatal("popup did not open")
				}
				focus := h.s.focus
				if popup != "select" {
					h.Move(215, 105)
					draw(105, true)
				}
				for _, y := range []int{70, 105} {
					h.Move(32, float32(y))
					draw(y, false)
				}
				h.Press(KeyDown, 0)
				draw(105, false)
				if h.s.focus != focus || h.s.popup == nil || h.s.popup.index != 0 {
					t.Fatal("popup lost keyboard navigation")
				}
				if popup == "menu" {
					h.Button(true)
					h.Button(false)
				} else {
					h.Press(KeyEscape, 0)
				}
				draw(105, true)
				if h.s.popup != nil || h.s.focus != focus || (popup == "menu") != (choice == 1) {
					t.Fatalf("dismissal: popup=%v focus=%q choice=%d", h.s.popup, h.s.focus, choice)
				}
			})
		}
	}
}
