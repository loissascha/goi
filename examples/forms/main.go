// Command forms demonstrates a small, in-memory schedule with editable rows.
package main

import (
	"cmp"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/loissascha/goi"
)

type task struct {
	id, title, owner string
	when             time.Time
	done             bool
}

func main() {
	now := time.Now().Truncate(time.Minute)
	tasks := []task{{"1", "Review drawings", "Avery", now, false}, {"2", "Send estimate", "Jordan", now.AddDate(0, 0, 1), true}, {"3", "Site visit", "Sam", now.AddDate(0, 0, 2), false}}
	people := []goi.CollectionItem{{ID: "a", Label: "Avery", Subtitle: "Design"}, {ID: "j", Label: "Jordan", Subtitle: "Operations"}, {ID: "s", Label: "Sam", Subtitle: "Engineering"}}
	var rows []int
	columns := []goi.GridColumn{
		{ID: "title", Title: "Task", Width: 240, Sortable: true, Editable: true},
		{ID: "owner", Title: "Owner", Width: 162, Sortable: true, Editable: true},
		{ID: "when", Title: "Scheduled", Width: 204, Sortable: true},
		{ID: "done", Title: "Status", Width: 130, Layout: func(u *goi.UI, c goi.GridCell) { u.Checkbox("check", "Done", &tasks[rows[c.Row]].done) }},
	}
	var selected, visible goi.Selection
	var choices []goi.CollectionItem
	for _, col := range columns {
		choices = append(choices, goi.CollectionItem{ID: col.ID, Label: col.Title})
		visible.IDs = append(visible.IDs, col.ID)
	}
	sortBy, desc := "", false
	var start, end time.Time
	title, owner, when := "", "Avery", now
	text := func(t task, col string) string {
		switch col {
		case "title":
			return t.title
		case "owner":
			return t.owner
		case "done":
			return strconv.FormatBool(t.done)
		}
		return t.when.Format("2006-01-02 15:04")
	}
	err := goi.Run(goi.Options{Title: "Goi forms", Width: 890, Height: 640, MinWidth: 500, MinHeight: 400}, func(u *goi.UI) {
		u.Label("Schedule", u.HeadingStyle())
		row := u.Columns(2)
		row[0].TextField("title", "New task", &title)
		row[1].ComboBox("owner", "Owner", &owner, people, goi.ComboBoxOptions{FreeText: true, RowHeight: 50})
		form := u.Split(goi.Flex(1), goi.Fixed(112))
		form[0].DateTimeField("when", &when)
		if form[1].Button("add", "Add task") && strings.TrimSpace(title) != "" {
			tasks = append(tasks, task{strconv.Itoa(len(tasks) + 1), title, owner, when, false})
			title = ""
			sortBy = ""
		}
		u.Label("Filter dates   /   inclusive")
		u.DateRangeField("dates", &start, &end, goi.DateFieldOptions{Clearable: true})
		u.Label("Visible columns")
		u.MultiSelect("columns", "Choose columns", choices, &visible)
		for j := range columns {
			columns[j].Hidden = !visible.Contains(columns[j].ID)
		}
		u.Label("Double-click a task or owner to edit. Drag headers to reorder.")
		rows = rows[:0]
		for j, t := range tasks {
			day := t.when.Format(time.DateOnly)
			if !start.IsZero() && day < start.Format(time.DateOnly) || !end.IsZero() && day > end.Format(time.DateOnly) {
				continue
			}
			rows = append(rows, j)
		}
		if sortBy != "" {
			slices.SortStableFunc(rows, func(a, b int) int {
				if desc {
					a, b = b, a
				}
				return cmp.Compare(text(tasks[a], sortBy), text(tasks[b], sortBy))
			})
		}
		source := goi.GridSource{Count: len(rows), Row: func(j int) goi.CollectionItem {
			t := tasks[rows[j]]
			return goi.CollectionItem{ID: t.id, Label: t.title}
		}, Text: func(j int, col string) string { return text(tasks[rows[j]], col) }}
		r := u.DataGrid("tasks", columns, source, &selected, max(180, u.AvailableHeight()), goi.GridOptions{SortBy: sortBy, Descending: desc, Multi: true, Frozen: 1})
		if r.SortBy != "" {
			sortBy, desc = r.SortBy, r.Descending
		}
		if edit := r.Edit; edit != nil {
			for j := range tasks {
				if tasks[j].id != edit.RowID {
					continue
				}
				if edit.Column == "title" {
					tasks[j].title = edit.Text
				} else {
					tasks[j].owner = edit.Text
				}
			}
		}
	})
	if err != nil {
		log.Fatal(err)
	}
}
