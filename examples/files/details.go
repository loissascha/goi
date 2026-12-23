package main

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/loissascha/goi"
)

type fileDetails struct {
	columns []goi.GridColumn
	info    map[string]os.FileInfo
	by      string
	desc    bool
}

func kind(it goi.CollectionItem) string {
	if it.Branch {
		return "Folder"
	}
	if ext := filepath.Ext(it.Label); len(ext) > 1 {
		return strings.ToUpper(ext[1:])
	}
	return "File"
}

func (d *fileDetails) sort(items []goi.CollectionItem) {
	if d.by == "" {
		return
	}
	slices.SortStableFunc(items, func(a, b goi.CollectionItem) int {
		if d.desc {
			a, b = b, a
		}
		x, y := d.info[a.ID], d.info[b.ID]
		switch d.by {
		case "type":
			return cmp.Compare(kind(a), kind(b))
		case "size", "modified":
			if x == nil || y == nil {
				if x == y {
					return 0
				}
				if x == nil {
					return -1
				}
				return 1
			}
			if d.by == "size" {
				return cmp.Compare(x.Size(), y.Size())
			}
			return x.ModTime().Compare(y.ModTime())
		}
		return cmp.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label))
	})
}

func (d *fileDetails) frame(u *goi.UI, b *browser, h float32, o goi.CollectionOptions) goi.CollectionResult {
	if d.columns == nil {
		d.columns = []goi.GridColumn{
			{ID: "name", Title: "Name", Width: 230, Sortable: true, Layout: func(v *goi.UI, c goi.GridCell) {
				v.IconLabel(b.rowIcon(c.Item), c.Text, goi.LabelStyle{Height: v.AvailableHeight(), Ellipsis: true})
			}},
			{ID: "type", Title: "Kind", Width: 108, Sortable: true},
			{ID: "size", Title: "Bytes", Width: 116, Align: goi.AlignRight, Sortable: true},
			{ID: "modified", Title: "Modified", Width: 186, Sortable: true},
			{ID: "path", Title: "Location", Width: 400},
		}
	}
	// Read metadata once per folder, only if Details is requested.
	if d.info == nil {
		d.info = make(map[string]os.FileInfo, len(b.entries))
		for _, it := range b.entries {
			d.info[it.ID], _ = b.stat(it.ID)
		}
	}
	source := goi.GridSource{
		Count: len(b.shown),
		Row:   func(j int) goi.CollectionItem { return b.shown[j] },
		Text: func(j int, column string) string {
			it := b.shown[j]
			info := d.info[it.ID]
			switch column {
			case "name":
				return it.Label
			case "type":
				return kind(it)
			case "path":
				return it.ID
			case "size":
				if info != nil && !it.Branch {
					return strconv.FormatInt(info.Size(), 10)
				}
			case "modified":
				if info != nil {
					return info.ModTime().Format("2006-01-02 15:04")
				}
			}
			return ""
		},
	}
	r := u.DataGrid("entries", d.columns, source, &b.selection, h, goi.GridOptions{
		Frozen: 1, Multi: true, DragGroup: o.DragGroup, Reveal: o.Reveal, SortBy: d.by, Descending: d.desc,
	})
	if r.SortBy != "" {
		d.by, d.desc = r.SortBy, r.Descending
		d.sort(b.shown)
	}
	if r.Copied {
		u.Toast("Copied selected rows", 0)
	}
	return r.CollectionResult
}
