package goi

import (
	"math"
	"slices"
	"strings"
)

// TableColumn describes one column. Width defaults to Flex(1), Align to
// AlignLeft, and HeaderAlign to the column's Align. Dynamic measures the
// header and every row, including offscreen cells, each frame.
type TableColumn struct {
	Title              string
	Width              ColumnSize
	Align, HeaderAlign TextAlign
}

// TableColumns creates equal-width, left-aligned columns.
func TableColumns(titles ...string) []TableColumn {
	cols := make([]TableColumn, len(titles))
	for i, title := range titles {
		cols[i].Title = title
	}
	return cols
}

type tableCell struct {
	x, width, pad float32
}

func (c tableCell) bounds(row Rect) Rect {
	row.X, row.W = c.x, c.width
	return inset(row, c.pad)
}

func tableCells(b Rect, columns []TableColumn, padding float32) []tableCell {
	size := func(i int) ColumnSize {
		w := columns[i].Width
		if !w.explicit {
			return Flex(1)
		}
		return w
	}
	scale := columnScale("Table", float64(max(0, b.W)), len(columns), size)
	cells := make([]tableCell, len(columns))
	x := b.X
	for i := range cells {
		w := scale.width(size(i))
		cells[i] = tableCell{x, w, min(padding, w/2)}
		x += w
	}
	return cells
}

// Table displays a fixed header and scrollable rows. Height includes the header.
// Missing cells are blank. Selection works as in ListView.
func (u *UI) Table(id string, columns []TableColumn, rows [][]string, selected *int, height float32, style ...TableStyle) bool {
	id = u.widgetID(id)
	if len(columns) == 0 {
		return false
	}
	s := styled(u.styles().Table, style).resolve(u.Theme)
	b := u.next(max(0, height))
	if _, ok := u.registerControl(id, b, false); !ok {
		return false
	}
	u.rounded(b, u.Theme.Radius, u.Theme.Surface)
	header := b
	header.H = min(s.HeaderHeight, b.H)
	body := b
	body.Y += header.H
	body.H -= header.H
	view := u.beginRows(id, body, len(rows), s.RowHeight)
	view.bar.Hidden = view.bar.Hidden || s.HideScrollbar
	content := b
	content.W = view.contentWidth()
	cloned := false
	for i, col := range columns {
		if !col.Width.dynamic {
			continue
		}
		if !cloned {
			columns = slices.Clone(columns)
			cloned = true
		}
		width := u.textWidth(col.Title)
		for _, row := range rows {
			if i < len(row) {
				width = max(width, u.textWidth(row[i]))
			}
		}
		columns[i].Width.value = width + 2*s.CellPadding
	}
	cells := tableCells(content, columns, s.CellPadding)
	u.tablePaint(b, header, s.HeaderBackground)
	for i, col := range columns {
		align := col.HeaderAlign
		if align == AlignDefault {
			align = col.Align
		}
		u.alignedLabel(cells[i].bounds(header), col.Title, s.HeaderText, align)
	}
	changed := u.rows(view, u.input.actions[id], selected, len(rows), s.RowHeight, nil, func(v *UI, j int, row Rect, active bool) {
		if v.semantics != nil {
			var name strings.Builder
			for i, cell := range rows[j][:min(len(rows[j]), len(columns))] {
				if i > 0 {
					name.WriteString(", ")
				}
				name.WriteString(columns[i].Title)
				name.WriteString(": ")
				name.WriteString(cell)
			}
			v.readerRow(id, j, name.String(), row, false, selected)
		}
		text := v.rowBackground(b, row, j, active, false, s)
		for i, value := range rows[j][:min(len(rows[j]), len(cells))] {
			v.alignedLabel(cells[i].bounds(row), value, text, columns[i].Align)
		}
		if s.RowSeparator.A != 0 && j+1 < len(rows) {
			v.tableRule(b, row, s.SeparatorWidth, s.RowSeparator)
		}
	})
	if s.ColumnSeparator.A != 0 {
		for i, c := range cells {
			if i == 0 || c.width == 0 || c.x <= b.X {
				continue
			}
			w := min(s.SeparatorWidth, c.x-b.X)
			u.tablePaint(b, Rect{X: c.x - w, Y: b.Y, W: w, H: b.H}, Solid(s.ColumnSeparator))
		}
	}
	if s.HeaderSeparator.A != 0 {
		u.tableRule(b, header, s.SeparatorWidth, s.HeaderSeparator)
	}
	u.focusMark(id, b)
	return changed
}

func (u *UI) tableRule(table, row Rect, width float32, c Color) {
	h := min(row.H, width)
	row.Y += row.H - h
	row.H = h
	u.tablePaint(table, row, Solid(c))
}

// Clip fills against the outer corners, keeping the original paint bounds
// so gradients and images don't move as a row scrolls out of view.
func (u *UI) tablePaint(table, b Rect, p Paint) {
	if p.kind == 0 || b.W <= 0 || b.H <= 0 || (p.kind == solidPaint && p.from.A == 0) {
		return
	}
	clip := u.visible(b)
	if clip.W <= 0 || clip.H <= 0 || clip.Y >= u.Height || clip.Y+clip.H <= 0 {
		return
	}
	paint := func(box Rect) {
		if p.kind == solidPaint {
			u.fill(box, p.from)
			return
		}
		u.canvas(box, func(_ *Renderer, _ Rect) error { return u.drawPaint(p, b, 0) })
	}
	r := min(u.Theme.Radius, table.W/2, table.H/2)
	top, bottom := table.Y+r, table.Y+table.H-r
	if r <= 0 || (clip.Y >= top && clip.Y+clip.H <= bottom) ||
		(clip.X >= table.X+r && clip.X+clip.W <= table.X+table.W-r) {
		paint(clip)
		return
	}
	// Only the two corner bands need scanline clips. Draw the center once.
	for y, end := max(0, clip.Y), min(u.Height, clip.Y+clip.H); y < end; {
		next := min(end, float32(math.Floor(float64(y)))+1)
		if y >= top && y < bottom {
			next = min(end, bottom)
		}
		mid := (y + next) / 2
		d := max(0, top-mid, mid-bottom)
		inset := r - float32(math.Sqrt(float64(max(0, r*r-d*d))))
		left := max(clip.X, table.X+inset)
		right := min(clip.X+clip.W, table.X+table.W-inset)
		if right > left {
			paint(Rect{X: left, Y: y, W: right - left, H: next - y})
		}
		y = next
	}
}
