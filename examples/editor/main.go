// Command editor demonstrates custom text input and modifier-aware selection.
package main

import (
	"log"

	"github.com/loissascha/goi"
)

func main() {
	text := "Click or drag to edit this label"
	var editor goi.TextEditor
	names := []string{"Sky", "Mountains", "Forest", "Lake", "Foreground"}
	selected := make([]bool, len(names))
	anchor := 0
	if err := goi.Run(goi.Options{Title: "Custom text and selection", Width: 540, Height: 420}, func(u *goi.UI) {
		u.Label("Click to place the caret. Drag to select. Try copy and paste.")
		box := u.Widget("title", 54, nil, goi.CanvasOptions{Cursor: goi.CursorText, UseSpace: true})
		editor.HitTest = func(line string, x, y float32) int { return u.TextIndexAt(line, x-8) }
		u.EditText("title", &text, &editor)
		editor.HitTest = nil // the UI is frame-scoped
		b := box.Bounds
		ink := goi.Color{R: 70, G: 160, B: 210, A: 255}
		_ = u.DrawBorder(b, ink, 1)
		b.X += 8
		b.W -= 16
		if box.Focused {
			lo, hi := editor.Selection()
			x := min(b.W, u.MeasureText(text[:lo]).W)
			end := min(b.W, u.MeasureText(text[:hi]).W)
			if hi != lo {
				ink.A = 100
			}
			_ = u.DrawRect(u.SnapRect(goi.Rect{X: b.X + x, Y: b.Y + 8, W: max(1/u.Scale(), end-x), H: b.H - 16}), ink)
		}
		_ = u.DrawText(text, b)
		u.Label("Shift selects a range. Ctrl or Command toggles a row.")
		for i, name := range names {
			row := u.Widget(name, 32, nil)
			if row.Clicked {
				m := row.ClickModifiers
				if m&goi.ModShortcut == 0 {
					clear(selected)
				}
				if m.Shift() {
					for j := min(i, anchor); j <= max(i, anchor); j++ {
						selected[j] = true
					}
				} else {
					selected[i] = !selected[i]
					anchor = i
				}
			}
			if selected[i] {
				_ = u.DrawRect(row.Bounds, goi.Color{R: 50, G: 100, B: 170, A: 155})
			}
			if row.Focused {
				_ = u.DrawBorder(row.Bounds, ink, 1)
			}
			_ = u.DrawText(name, row.Bounds)
		}
	}); err != nil {
		log.Fatal(err)
	}
}
