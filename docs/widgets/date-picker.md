# DatePicker

## Compact fields

```go
var start, end time.Time
var scheduled = time.Now()

func frame(ui *goi.UI) {
    ui.DateRangeField("dates", &start, &end, goi.DateFieldOptions{Clearable: true})
    ui.DateTimeField("scheduled", &scheduled)
}
```

`DateField("day", &day)` accepts `YYYY-MM-DD` by default. Set `DateFieldOptions.Layout` to a Go date layout and `Calendar` to the options below. Use the arrow button or Down to open the calendar. Type a month or year, use the calendar arrows, or select Today. A day click, Enter or Space accepts the highlighted date; Escape dismisses the popup. `Clearable` permits a zero `time.Time`.

`DateRangeField` uses two distinct variables and enforces inclusive bounds on edits. A zero endpoint leaves that side open. `DateTimeField` pairs a date with a 24-hour clock, enabled once a date is set. Both stack in narrow layouts.

`TimePicker("clock", &when, goi.TimePickerOptions{TwelveHour: true, Seconds: true})` accepts e.g. `03:15:30 PM`. The default is `15:04`. Editing preserves the date, location, hidden seconds and nanoseconds. A standalone empty clock starts on today's local date. Typed drafts commit on Enter or focus loss. Escape and invalid input restore the previous value. See [the schedule](../../examples/forms/main.go).

## Inline calendar

[Widgets](README.md) · `DatePicker(id string, value, month *time.Time, options ...goi.DatePickerOptions) bool`

Use `FirstDay` (a pointer to `time.Weekday`) to override Monday. `Weekdays` starts at Sunday, and `MonthLabel` formats the month heading. `Min` and `Max` are inclusive calendar dates; `Disabled` can reject specific dates. Customize `Today`, `Weekend`, `SelectedText`, `SelectedBackground` and `CellHeight`.

Keep the selection and displayed month in **separate variables**. The header arrows browse months without changing the selection. The return value reports a change of calendar date. A zero `month` starts at the selected month or, if nothing is selected, the current month.

```go
var date, month time.Time

func frame(ui *goi.UI) {
    ui.DatePicker("delivery", &date, &month)
    if !date.IsZero() {
        ui.Label(date.Format("Monday, 2 January 2006"))
    }
}
```

Click a day or focus the calendar with Tab. Left/Right move by one day, Up/Down by one week, Home/End to the first/last day. Enter or Space selects the first day when the displayed month has no selection. Weeks start on Monday.

Picking a day retains the selected time of day and location. An initial empty selection uses midnight in the displayed month's location. `month` is normalized to its first day. Reserve `id+"/prev"` and `id+"/next"` for navigation.
