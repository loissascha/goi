package playgroundcli

var titles = []string{"Split & tabs", "Columns", "Vertical", "Controls", "Blank"}

var examples = [...]string{
	`var page int
var name string
var enabled bool

cols := u.Split(
    goi.Fixed(132),
    goi.Flex(1),
    goi.Dynamic(),
)

cols[0].Label("Workspace")
cols[0].Button("files", "Files")
cols[0].Button("media", "Media")

cols[1].Tabs("tabs", []string{
    "Profile", "Display",
}, &page)

if page == 0 {
    cols[1].Label("Profile name")
    cols[1].TextField("name", "Type here", &name)
    cols[1].Label(name)
}
if page == 1 {
    row := cols[1].Columns(2)
    row[0].Label("Grid")
    row[1].Checkbox("show", "Visible", &enabled)
}

// Edit this label to resize the last column.
cols[2].Button("save", "Save")`,
	`row := u.Columns(3)
row[0].Button("one", "One")
row[1].Button("two", "Two")
row[2].Button("three", "Three")

u.Label("Weighted columns")
cols := u.Split(goi.Flex(2), goi.Flex(1))
cols[0].Button("wide", "Two shares")
cols[1].Button("narrow", "One share")

inner := cols[0].Columns(2)
inner[0].Button("a", "A")
inner[1].Button("b", "B")

if u.AvailableWidth() < 500 {
    u.Label("Compact layout")
}
if u.AvailableWidth() >= 500 {
    u.Label("Wide layout")
}

var ratio float32
u.Label("Drag the divider")
panes := u.Splitter("panes", &ratio, 110)
panes[0].Button("left", "Left")
panes[1].Button("right", "Right")`,
	`rows := u.SplitVertical(
    goi.Dynamic(),
    goi.Flex(1),
    goi.Fixed(56),
)
rows[0].Label("Header")
rows[0].Button("new", "New document")

body := rows[1].Split(
    goi.Fixed(150), goi.Flex(1),
)
body[0].Label("Outline")
body[1].Label("Document")
rows[2].Button("done", "Done")`,
	`var level float32
var details bool
u.Label("Progress")
u.Slider("level", &level, 0, 1)
u.Progress(level)
u.Space(12)
u.Checkbox("details", "Show details", &details)
if details {
    u.Label("Drag the slider to update progress.")
}`,
	``,
}
