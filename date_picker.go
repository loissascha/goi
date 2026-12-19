package goi

import (
	"strconv"
	"time"
)

func firstOfMonth(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
}

func sameDay(a, b time.Time) bool {
	return a.Year() == b.Year() && a.Month() == b.Month() && a.Day() == b.Day()
}

type DatePickerOptions struct {
	FirstDay                                         *time.Weekday // nil starts weeks on Monday.
	Min, Max                                         time.Time     // Inclusive calendar dates. Zero leaves the bound open.
	Disabled                                         func(time.Time) bool
	Weekdays                                         [7]string // Indexed by time.Weekday, starting Sunday.
	MonthLabel                                       func(time.Time) string
	CellHeight                                       float32
	Today, Weekend, SelectedText, SelectedBackground Color
}

func (o DatePickerOptions) allowed(d time.Time) bool {
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	return (o.Min.IsZero() || !day(d).Before(day(o.Min))) && (o.Max.IsZero() || !day(d).After(day(o.Max))) && (o.Disabled == nil || !o.Disabled(d))
}

// DatePicker displays a Monday-first calendar. month tracks the displayed
// month independently of the selected date. A zero month starts at value
// or today. Selection preserves value's location and time of day.
func (u *UI) DatePicker(id string, value, month *time.Time, options ...DatePickerOptions) bool {
	return u.calendar(id, value, month, option(options), nil)
}

func (u *UI) calendar(id string, value, month *time.Time, o DatePickerOptions, accepted *bool) bool {
	first := time.Monday
	if o.FirstDay != nil && *o.FirstDay >= time.Sunday && *o.FirstDay <= time.Saturday {
		first = *o.FirstDay
	}
	if !u.valid() {
		return false
	}
	before := *value
	base := before
	if base.IsZero() {
		loc := u.Now().Location()
		if !month.IsZero() {
			loc = month.Location()
		}
		today := u.Now().In(loc)
		base = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, loc)
	}
	if month.IsZero() {
		*month = base
	}
	*month = firstOfMonth(*month)
	h := u.Theme.Height
	header := u.Split(Fixed(h), Flex(1), Fixed(h))
	if header[0].Button(id+"/prev", "‹") {
		*month = month.AddDate(0, -1, 0)
	}
	if header[2].Button(id+"/next", "›") {
		*month = month.AddDate(0, 1, 0)
	}
	title := header[1].next(h)
	h = positive(o.CellHeight, h)
	b := u.next(7 * h)
	id = u.widgetID(id)
	events := u.control(id, b, false)
	w := b.W / 7
	leading := func() int { return (int(month.Weekday()-first) + 7) % 7 }
	days := func() int { return month.AddDate(0, 1, -1).Day() }
	at := func(day int) time.Time {
		return time.Date(month.Year(), month.Month(), day, base.Hour(), base.Minute(), base.Second(), base.Nanosecond(), base.Location())
	}
	for _, e := range events {
		if e.click && w > 0 && contains(b, e.x, e.y) {
			col := int((e.x - b.X) / w)
			row := int((e.y-b.Y)/h) - 1
			day := row*7 + col - leading() + 1
			if day >= 1 && day <= days() && o.allowed(at(day)) {
				*value = at(day)
				if accepted != nil {
					*accepted = true
				}
			}
			continue
		}
		current := *value
		if current.IsZero() || current.Month() != month.Month() || current.Year() != month.Year() {
			current = at(1)
		}
		switch e.key {
		case keyLeft:
			current = current.AddDate(0, 0, -1)
		case keyRight:
			current = current.AddDate(0, 0, 1)
		case keyUp:
			current = current.AddDate(0, 0, -7)
		case keyDown:
			current = current.AddDate(0, 0, 7)
		case keyHome:
			current = at(1)
		case keyEnd:
			current = at(days())
		case keyEnter, keySpace:
		default:
			continue
		}
		if !o.allowed(current) {
			continue
		}
		*value = current
		if accepted != nil && (e.key == keyEnter || e.key == keySpace) {
			*accepted = true
		}
		*month = firstOfMonth(current)
	}
	name := month.Format("January 2006")
	if o.MonthLabel != nil {
		name = o.MonthLabel(*month)
	}
	u.label(title, name, u.Theme.Text, 0)
	cell := func(index int, label string, selected bool, c Color) {
		r := Rect{X: b.X + float32(index%7)*w, Y: b.Y + float32(index/7)*h, W: w, H: h}
		if selected {
			u.rounded(inset(r, 2), u.Theme.Radius, colorOr(o.SelectedBackground, u.Theme.Accent))
			c = colorOr(o.SelectedText, u.Theme.Background)
		} else if index >= 7 && contains(u.visible(r), u.input.x, u.input.y) {
			u.rounded(inset(r, 2), u.Theme.Radius, u.Theme.Surface)
		}
		u.alignedLabel(r, label, c, AlignCenter)
	}
	for j := range 7 {
		weekday := (int(first) + j) % 7
		name := o.Weekdays[weekday]
		if name == "" {
			name = time.Weekday(weekday).String()[:2]
		}
		cell(j, name, false, u.Theme.Muted)
	}
	start, count := 7+leading(), days()
	today := u.Now().In(base.Location())
	for j := range count {
		d := at(j + 1)
		c := u.Theme.Text
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			c = colorOr(o.Weekend, c)
		}
		if sameDay(today, d) {
			c = colorOr(o.Today, c)
		}
		if !o.allowed(d) {
			c = u.Theme.Muted
		}
		cell(start+j, strconv.Itoa(j+1), !value.IsZero() && sameDay(*value, d), c)
	}
	return u.markChanged(id, !sameDay(before, *value))
}
