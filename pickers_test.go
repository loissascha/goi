//go:build !sdl3

package goi

import (
	"testing"
	"time"
)

func TestDatePickerBrowsingAndLeapDay(t *testing.T) {
	loc := time.FixedZone("local", 3600)
	original := time.Date(2024, time.January, 31, 14, 30, 0, 0, loc)
	date := original
	var month time.Time
	var changed bool
	s, draw := widgetFrames(t, func(u *UI) { changed = u.DatePicker("date", &date, &month) })
	click := func(x, y float32) {
		s.button(x, y, true)
		s.button(x, y, false)
		draw()
	}
	click(360, 35)
	if changed || date != original || month.Month() != time.February {
		t.Fatalf("browsing from January 31: %v, %v", date, month)
	}
	click(40, 120) // blank Monday before February 1
	if changed || date != original {
		t.Fatal("blank cell selected a day")
	}
	click(200, 120) // Thursday
	if !changed || date != original.AddDate(0, 0, 1) {
		t.Fatalf("first day: %v", date)
	}
	s.send(s.focus, action{key: keyEnd})
	draw()
	if !changed || date != time.Date(2024, time.February, 29, 14, 30, 0, 0, loc) {
		t.Fatalf("leap day: %v", date)
	}
	s.send(s.focus, action{key: keyRight})
	draw()
	if date.Day() != 1 || date.Month() != time.March || month.Month() != time.March {
		t.Fatalf("cross-month selection: %v, %v", date, month)
	}
}

func TestColorPickerChannelCaptureAndKeyboard(t *testing.T) {
	color := Color{G: 64, B: 128, A: 255}
	var changed bool
	s, draw := widgetFrames(t, func(u *UI) { changed = u.ColorPicker("color", &color) })
	s.button(100, 80, true)
	s.motion(500, 210)
	s.button(500, 210, false)
	draw()
	if !changed || color != (Color{R: 255, G: 64, B: 128, A: 255}) {
		t.Fatalf("drag: %v", color)
	}
	s.send(s.focus, action{key: keyRight})
	draw()
	if changed || color.R != 255 {
		t.Fatal("channel wrapped at 255")
	}
	s.tab(true, 300)
	s.send(s.focus, action{key: keyLeft})
	draw()
	if !changed || color.A != 254 {
		t.Fatalf("alpha: %v", color)
	}
}

func TestToastOutlivesRegionAndExpires(t *testing.T) {
	show := true
	s, draw := widgetFrames(t, func(u *UI) {
		if show {
			u.ScrollArea("panel", 40, nil, func(child *UI) {
				child.Spinner("Working")
				child.Toast("Saved", time.Hour)
			})
		}
		u.Button("next", "Next")
	})
	show = false
	draw()
	if s.toast != "Saved" || s.hit(35, 35) != "next" || len(s.targets) != 1 {
		t.Fatal("toast affected layout or expired with its region")
	}
	s.toastUntil = time.Now().Add(-time.Second)
	draw()
	if s.toast != "" {
		t.Fatal("expired toast persisted")
	}
}
