package goi

import (
	"strings"
	"time"
)

type DateFieldOptions struct {
	Calendar  DatePickerOptions
	Layout    string // Go date layout, default 2006-01-02.
	Clearable bool
}

type TimePickerOptions struct {
	Seconds    bool
	TwelveHour bool
}

type dateDraft struct {
	initial time.Time
	text    string
}

// dateInput commits only valid drafts. Dates and times share the same
// focus/submit behavior, while the caller owns the time zone and bounds.
func (u *UI) dateInput(id string, value *time.Time, layout string, clearable bool, parse func(string) (time.Time, bool)) {
	key := u.widgetID(id)
	i := u.input
	d, active := i.dateDrafts[key]
	if !active || d.initial != *value {
		active = false
		delete(i.dateDrafts, key)
		d = dateDraft{initial: *value}
		if !value.IsZero() {
			d.text = value.Format(layout)
		}
	}
	n := len(u.targets)
	placeholder := layout
	if layout == time.DateOnly {
		placeholder = "YYYY-MM-DD"
	}
	submit := u.TextField(id, placeholder, &d.text, TextFieldOptions{Clearable: clearable})
	edited := u.changed[key]
	delete(u.changed, key)
	if len(u.targets) == n {
		return
	}
	u.targets[n].numeric = true
	if !active && !edited {
		return
	}
	if !active {
		u.editEvent(key, editStarted)
	}
	cancel := false
	for _, e := range i.actions[key] {
		cancel = cancel || e.cancel
	}
	if !cancel && !submit && i.focus == key {
		if i.dateDrafts == nil {
			i.dateDrafts = map[string]dateDraft{}
		}
		i.dateDrafts[key] = d
		return
	}
	delete(i.dateDrafts, key)
	u.RequestRedraw()
	text := strings.TrimSpace(d.text)
	next, valid := parse(text)
	if clearable && text == "" {
		next, valid = time.Time{}, true
	}
	if cancel || !valid {
		delete(i.histories, key)
		u.editEvent(key, editCanceled)
	} else {
		*value = next
		u.editEvent(key, editCommitted)
	}
}

type calendarState struct{ date, month time.Time }

// DateField is an editable date with a compact calendar button. Calendar
// navigation is provisional until a day is accepted or Today is pressed.
func (u *UI) DateField(id string, value *time.Time, options ...DateFieldOptions) bool {
	o := option(options)
	key := u.widgetID(id)
	before := *value
	if o.Layout == "" {
		o.Layout = time.DateOnly
	}
	loc := value.Location()
	if before.IsZero() {
		loc = time.Local
	}
	combine := func(d time.Time) time.Time {
		return time.Date(d.Year(), d.Month(), d.Day(), before.Hour(), before.Minute(), before.Second(), before.Nanosecond(), loc)
	}
	cols := u.Split(Flex(1), Fixed(u.Theme.Height))
	cols[0].dateInput(id, value, o.Layout, o.Clearable, func(text string) (time.Time, bool) {
		date, err := time.ParseInLocation(o.Layout, text, loc)
		if err != nil {
			return before, false
		}
		next := combine(date)
		return next, sameDay(date, next) && o.Calendar.allowed(next)
	})
	box := cols[0].State(id).Visible
	open := cols[1].buttonContent(id+"/open", nil, "", true)
	u.finishColumns()
	for _, e := range u.input.actions[key] {
		open = open || e.key == keyDown
	}
	base := *value
	if base.IsZero() {
		base = combine(time.Now().In(loc))
	}
	panel := u.openPanel(key, key+"/days", open, &calendarState{date: *value, month: firstOfMonth(base)})
	if panel != nil {
		if !panel.cancel && !panel.done {
			st := panel.state.(*calendarState)
			h := 3*(u.Theme.Height+u.Theme.Gap) + 7*positive(o.Calendar.CellHeight, u.Theme.Height) + 20
			u.layoutPanel(id, panel, box, 352, h, 10, func(v *UI) {
				month, year := int(st.month.Month()), st.month.Year()
				parts := v.Columns(2)
				m := parts[0].NumberField(id+"/month", &month, 1, 12, NumberFieldOptions{Prefix: "M"})
				y := parts[1].NumberField(id+"/year", &year, 1, 9999, NumberFieldOptions{Prefix: "Y"})
				if m || y {
					st.month = time.Date(year, time.Month(month), 1, 0, 0, 0, 0, loc)
				}
				accept := false
				v.calendar(id+"/days", &st.date, &st.month, o.Calendar, &accept)
				buttons := v.Columns(2)
				today := combine(time.Now().In(loc))
				buttons[0].Disabled(!o.Calendar.allowed(today), func(b *UI) {
					if b.Button(id+"/today", "Today") {
						st.date = today
						accept = true
					}
				})
				if o.Clearable {
					if buttons[1].Button(id+"/clear", "Clear") {
						st.date = time.Time{}
						accept = true
					}
				} else if buttons[1].Button(id+"/cancel", "Cancel") {
					panel.cancel = true
				}
				if accept {
					*value = st.date
					panel.done = true
				}
			})
		}
		if panel.done || panel.cancel {
			u.closePanel(panel)
		}
	}
	return u.markChanged(key, before != *value)
}

// DateRangeField presents inclusive start/end dates. Each field respects
// the other endpoint and the supplied calendar limits.
func (u *UI) DateRangeField(id string, start, end *time.Time, options ...DateFieldOptions) bool {
	if start == end {
		panic("goi: distinct date range endpoints required")
	}
	left, right := u, u
	if u.w >= 450 {
		cols := u.Columns(2)
		left, right = cols[0], cols[1]
	}
	o := option(options)
	a, b := o, o
	c := o.Calendar
	if !end.IsZero() && (DatePickerOptions{Max: c.Max}).allowed(*end) {
		a.Calendar.Max = *end
	}
	first := left.DateField(id+"/start", start, a)
	if !start.IsZero() && (DatePickerOptions{Min: c.Min}).allowed(*start) {
		b.Calendar.Min = *start
	}
	last := right.DateField(id+"/end", end, b)
	return first || last
}

// TimePicker edits local clock text while retaining the date and zone.
// Hidden seconds and subsecond precision are preserved.
func (u *UI) TimePicker(id string, value *time.Time, options ...TimePickerOptions) bool {
	o := option(options)
	before := *value
	layout := "15:04"
	if o.TwelveHour {
		layout = "03:04"
	}
	if o.Seconds {
		layout += ":05"
	}
	if o.TwelveHour {
		layout += " PM"
	}
	u.dateInput(id, value, layout, false, func(text string) (time.Time, bool) {
		t, err := time.Parse(layout, strings.ToUpper(text))
		if err != nil {
			return before, false
		}
		base := before
		if base.IsZero() {
			base = time.Now()
			base = time.Date(base.Year(), base.Month(), base.Day(), 0, 0, 0, 0, base.Location())
		}
		sec := base.Second()
		if o.Seconds {
			sec = t.Second()
		}
		next := time.Date(base.Year(), base.Month(), base.Day(), t.Hour(), t.Minute(), sec, base.Nanosecond(), base.Location())
		return next, sameDay(next, base) && next.Hour() == t.Hour() && next.Minute() == t.Minute()
	})
	return u.markChanged(u.widgetID(id), before != *value)
}

// DateTimeField combines a date and a 24-hour time using the same value.
func (u *UI) DateTimeField(id string, value *time.Time, options ...DateFieldOptions) bool {
	date, clock := u, u
	if u.w >= 340 {
		parts := u.Split(Flex(1), Fixed(110))
		date, clock = parts[0], parts[1]
	}
	d := date.DateField(id+"/date", value, options...)
	var t bool
	clock.Disabled(value.IsZero(), func(v *UI) { t = v.TimePicker(id+"/time", value) })
	return d || t
}
