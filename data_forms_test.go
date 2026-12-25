//go:build !sdl3

package goi

import (
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"
)

func TestDataGridInteraction(t *testing.T) {
	cols := []GridColumn{
		{ID: "a", Title: "Alpha", Width: 130, Sortable: true, Editable: true},
		{ID: "b", Title: "Beta", Width: 180},
		{ID: "hidden", Hidden: true},
		{ID: "c", Title: "Gamma", Width: 180},
	}
	var selected Selection
	var result GridResult
	var calls int
	source := GridSource{
		Count: 100000,
		Row:   func(j int) CollectionItem { calls++; return CollectionItem{ID: strconv.Itoa(j)} },
		Index: func(id string) int { j, _ := strconv.Atoi(id); return j },
		Text:  func(j int, id string) string { return fmt.Sprintf("%s%d", id, j) },
	}
	o := GridOptions{Frozen: 1, Multi: true}
	s, draw := widgetFrames(t, func(u *UI) {
		calls = 0
		result = u.DataGrid("g", cols, source, &selected, 210, o)
	})
	if calls > 6 {
		t.Fatalf("visited %d rows", calls)
	}
	click := func(x, y float32) { s.button(x, y, true); s.button(x, y, false); draw() }
	click(60, 40)
	if result.SortBy != "a" || result.Descending {
		t.Fatal(result)
	}
	o.SortBy = "a"
	click(60, 40)
	if !result.Descending {
		t.Fatal(result)
	}
	click(60, 71)
	s.mods = ModShift
	click(60, 150)
	s.mods = 0
	if !slices.Equal(selected.IDs, []string{"0", "1", "2"}) {
		t.Fatal(selected)
	}
	var text string
	s.copyText = func(v string) bool { text = v; return true }
	s.send("g", action{key: keyCopy})
	draw()
	if !result.Copied || text != "a0\tb0\tc0\na1\tb1\tc1\na2\tb2\tc2" {
		t.Fatal(text)
	}
	o.DisableTextCopy = true
	text = "application data"
	s.send("g", action{key: keyCopy})
	draw()
	if result.Copied || text != "application data" {
		t.Fatal("grid overwrote application clipboard", text)
	}
	s.motion(270, 100)
	in := s.backendInput()
	in.Scroll(100, 0)
	draw()
	if s.views[0].xAxis.offset != 100 || s.hit(40, 40) != "g/header/a" {
		t.Fatal(s.views[0].xAxis)
	}
	click(60, 72)
	click(60, 72)
	if !s.editing() {
		t.Fatal("no editor", s.focus)
	}
	s.send(s.focus, action{text: "replacement"})
	s.send(s.focus, action{key: keyEnter})
	draw()
	if result.Edit == nil || *result.Edit != (GridEdit{"0", "a", "replacement"}) {
		t.Fatal(result.Edit)
	}
	click(60, 72)
	click(60, 72)
	s.send(s.focus, action{text: "discard"})
	s.escape()
	draw()
	if result.Edit != nil || s.editing() {
		t.Fatal("cancel", result)
	}
	s.button(147, 39, true)
	s.motion(180, 39)
	draw()
	if !result.Resized || cols[0].Width != 163 {
		t.Fatal(cols)
	}
	s.escape()
	draw()
	if cols[0].Width != 130 {
		t.Fatal("resize cancellation", cols)
	}
	s.button(60, 39, true)
	s.motion(188, 39)
	s.button(188, 39, false)
	draw()
	if !result.Reordered || cols[0].ID != "b" || cols[1].ID != "a" {
		t.Fatal(cols)
	}
	o.Reveal = "99999"
	draw()
	o.Reveal = ""
	draw()
	if v := s.views[0]; v.offset != v.limit || v.offset == 0 {
		t.Fatal("last row moved", v.offset, v.limit)
	}
}

func TestComboBoxDraft(t *testing.T) {
	items := []CollectionItem{{ID: "a", Label: "Red"}, {ID: "b", Label: "Green", Disabled: true}, {ID: "c", Label: "Rose"}}
	value := "Red"
	var changed bool
	o := ComboBoxOptions{}
	s, draw := widgetFrames(t, func(u *UI) {
		changed = u.ComboBox("c", "Choose", &value, items, o)
		u.Button("behind", "Behind")
	})
	typeText := func(text string) {
		s.focus = "c"
		s.send("c", action{key: keySelectAll})
		s.send("c", action{text: text})
		draw()
	}
	typeText("r")
	if changed || s.panel == nil || s.focus != "c" || s.hit(45, 90) == "behind" {
		t.Fatal(value, s.focus)
	}
	s.send("c", action{key: keyDown})
	s.send("c", action{key: keyEnter})
	draw()
	if value != "Rose" || !changed || s.panel != nil {
		t.Fatal(value)
	}
	typeText("no match")
	s.escape()
	draw()
	if value != "Rose" || changed {
		t.Fatal(value)
	}
	o.FreeText = true
	typeText("Amber")
	s.send("c", action{key: keyEnter})
	draw()
	if value != "Amber" || !changed {
		t.Fatal(value)
	}
	s.button(360, 35, true)
	s.button(360, 35, false)
	draw()
	s.button(60, 85, true)
	s.button(60, 85, false)
	draw()
	if value != "Red" || !changed {
		t.Fatal(value, s.focus)
	}
}

func TestMultiSelectPanel(t *testing.T) {
	var selected Selection
	selected.Set("item0")
	items := testItems(3)
	var changed bool
	s, draw := widgetFrames(t, func(u *UI) { changed = u.MultiSelect("m", "Choose", items, &selected) })
	s.send("m", action{key: keyEnter})
	draw()
	if s.panel == nil {
		t.Fatal("closed")
	}
	var row Rect
	for _, target := range s.targets {
		if target.id == "m/items" {
			row = target.full
		}
	}
	s.button(row.X+20, row.Y+50, true)
	s.button(row.X+20, row.Y+50, false)
	draw()
	if !changed || len(selected.IDs) != 2 {
		t.Fatal(selected)
	}
	s.escape()
	draw()
	if !changed || s.panel != nil || !slices.Equal(selected.IDs, []string{"item0"}) {
		t.Fatal(selected)
	}
}

func TestDateTimeFields(t *testing.T) {
	zone := time.FixedZone("local", 3600)
	date := time.Date(2024, 2, 28, 12, 35, 12, 99, zone)
	o := DateFieldOptions{Clearable: true, Calendar: DatePickerOptions{Min: date}}
	s, draw := widgetFrames(t, func(u *UI) {
		u.DateField("d", &date, o)
		u.TimePicker("t", &date, TimePickerOptions{TwelveHour: true})
	})
	enter := func(id, text string) {
		s.focus = id
		s.send(id, action{key: keySelectAll})
		s.send(id, action{text: text})
		s.send(id, action{key: keyEnter})
		draw()
	}
	enter("d", "2024-02-29")
	enter("t", "03:15 pm")
	want := time.Date(2024, 2, 29, 15, 15, 12, 99, zone)
	if date != want {
		t.Fatal(date)
	}
	enter("d", "2023-02-29")
	enter("d", "2024-02-01")
	enter("t", "13:99 PM")
	if date != want {
		t.Fatal(date)
	}
	s.send("d/open", action{key: keyEnter})
	draw()
	s.send("d/days", action{key: keyRight})
	draw()
	if date != want || s.panel == nil {
		t.Fatal("early commit", date)
	}
	s.escape()
	draw()
	if date != want || s.panel != nil {
		t.Fatal("cancel", date)
	}
	s.send("d/open", action{key: keyEnter})
	draw()
	s.send("d/days", action{key: keyRight})
	s.send("d/days", action{key: keyEnter})
	draw()
	if date != want.AddDate(0, 0, 1) || s.panel != nil {
		t.Fatal(date)
	}
	s.send("d/open", action{key: keyEnter})
	draw()
	s.send("d/clear", action{click: true})
	draw()
	if !date.IsZero() {
		t.Fatal(date)
	}
}

func TestDateRangeOrder(t *testing.T) {
	a := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)
	b := a.AddDate(0, 0, 3)
	s, draw := widgetFrames(t, func(u *UI) { u.DateRangeField("dates", &a, &b) })
	s.focus = "dates/start"
	s.send(s.focus, action{key: keySelectAll})
	s.send(s.focus, action{text: "2025-02-05"})
	s.send(s.focus, action{key: keyEnter})
	draw()
	if a.Day() != 1 {
		t.Fatal("inverted range", a, b)
	}
}
