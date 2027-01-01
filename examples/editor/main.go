// Command editor demonstrates custom text input and modifier-aware selection.
package main

import (
	"log"

	"github.com/go-fonts/dejavu/dejavusans"
	"github.com/loissascha/goi"
)

func main() {
	text := "Cafe\u0301 · שלום 123 · مرحبا"
	name := "mountain_lake — Étude 2026"
	notes := "A line can wrap across several rows. Triple-click anywhere on this paragraph to select the entire logical line.\nDouble-click and drag across words.\nTry dragging back to the first line."
	var area goi.TextEditor
	gain := float32(-12.5)
	var editor goi.TextEditor
	size := float32(20)
	var scroll float32
	names := []string{"Sky", "Mountains", "Forest", "Lake", "Foreground"}
	selected := make([]bool, len(names))
	anchor := 0
	if err := goi.Run(goi.Options{Title: "Custom text and selection", Width: 620, Height: 734, Font: dejavusans.TTF}, func(u *goi.UI) {
		u.Label("Double-click a word or triple-click a line. Hold the last click and drag.")
		fields := u.Split(goi.Flex(1), goi.Fixed(190))
		fields[0].TextField("name", "Name", &name)
		fields[1].FloatField("gain", &gain, -60, 12, goi.FloatFieldOptions{Suffix: "dB"})
		u.TextArea("notes", "Notes", &notes, 160, goi.TextAreaOptions{Editor: &area, LineNumbers: true})
		u.Label("Custom editor • adjust the text size and try the same gestures.")
		u.Slider("size", &size, 12, 36, goi.SliderOptions{ShowValue: true, Step: 1})
		style := goi.LabelStyle{FontSize: size}
		box := u.Widget("title", 54, nil, goi.CanvasOptions{Cursor: goi.CursorText, UseSpace: true})
		editor.HitTest = func(line string, x, y float32) int { return u.TextIndexAt(line, x-8+scroll, style) }
		u.EditText("title", &text, &editor)
		editor.HitTest = nil // the UI is frame-scoped
		b := box.Bounds
		ink := goi.Color{R: 70, G: 160, B: 210, A: 255}
		_ = u.DrawBorder(b, ink, 1)
		b.X += 8
		b.W -= 16
		caret := u.TextCaretX(text, editor.Cursor, style)
		scroll = max(0, min(scroll, caret, u.MeasureText(text, style).W-b.W), caret-b.W+2)
		var preedit goi.Composition
		if box.Focused {
			lo, hi := editor.Selection()
			preedit = u.TextComposition("title", goi.Rect{X: b.X + caret - scroll, Y: b.Y + 6, W: 1, H: b.H - 12})
			paint := func(left, right float32) {
				x, end := max(0, left-scroll), min(b.W, right-scroll)
				if end >= x {
					_ = u.DrawRect(u.SnapRect(goi.Rect{X: b.X + x, Y: b.Y + 8, W: max(1/u.Scale(), end-x), H: b.H - 16}), ink)
				}
			}
			if hi != lo {
				ink.A = 100
				u.TextSelectionX(text, lo, hi, paint, style)
			} else {
				paint(caret, caret)
			}
		}
		_ = u.DrawTextScrolled(text, b, scroll, style)
		if preedit.Text != "" {
			b.X += caret - scroll
			b.W -= caret - scroll
			_ = u.DrawRect(b, u.Theme.Hover)
			_ = u.DrawText(preedit.Text, b, style)
		}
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
