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

// DatePicker displays a Monday-first calendar. month tracks the displayed
// month independently of the selected date. A zero month starts at value
// or today. Selection preserves value's location and time of day.
func (u *UI) DatePicker(id string, value, month *time.Time) bool {
	if !u.valid() {
		return false
	}
	before := *value
	base := before
	if base.IsZero() {
		loc := time.Local
		if !month.IsZero() {
			loc = month.Location()
		}
		today := time.Now().In(loc)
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
	b := u.next(7 * h)
	events := u.control(id, b, false)
	w := b.W / 7
	leading := func() int { return (int(month.Weekday()) + 6) % 7 }
	days := func() int { return month.AddDate(0, 1, -1).Day() }
	at := func(day int) time.Time {
		return time.Date(month.Year(), month.Month(), day, base.Hour(), base.Minute(), base.Second(), base.Nanosecond(), base.Location())
	}
	for _, e := range events {
		if e.click && w > 0 && contains(b, e.x, e.y) {
			col := int((e.x - b.X) / w)
			row := int((e.y-b.Y)/h) - 1
			day := row*7 + col - leading() + 1
			if day >= 1 && day <= days() {
				*value = at(day)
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
		*value = current
		*month = firstOfMonth(current)
	}
	u.label(title, month.Format("January 2006"), u.Theme.Text, 0)
	cell := func(index int, label string, selected bool, c Color) {
		r := Rect{X: b.X + float32(index%7)*w, Y: b.Y + float32(index/7)*h, W: w, H: h}
		if selected {
			u.rounded(inset(r, 2), u.Theme.Radius, u.Theme.Accent)
			c = u.Theme.Background
		} else if index >= 7 && contains(u.visible(r), u.input.x, u.input.y) {
			u.rounded(inset(r, 2), u.Theme.Radius, u.Theme.Surface)
		}
		u.label(inset(r, max(0, (w-u.font.width(label, u.scale))/2)), label, c, 0)
	}
	for j, name := range []string{"Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"} {
		cell(j, name, false, u.Theme.Muted)
	}
	start, count := 7+leading(), days()
	for j := range count {
		cell(start+j, strconv.Itoa(j+1), !value.IsZero() && sameDay(*value, at(j+1)), u.Theme.Text)
	}
	return !sameDay(before, *value)
}
