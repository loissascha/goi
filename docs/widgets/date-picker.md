# DatePicker

[Widgets](README.md) · `DatePicker(id string, value, month *time.Time) bool`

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
