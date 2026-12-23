// Command files browses a directory without modifying it. Drag files or
// folders into Bookmarks. Reorder and rename bookmarks for this session.
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/icons"
	"github.com/loissascha/goi/icons/lucide"
	"github.com/loissascha/goi/theme"
)

var (
	folder = lucide.Folder
	file   = lucide.File
)

type browser struct {
	icons                           *icons.Set
	wake                            goi.Waker
	scale                           float32
	picked                          *selection
	details                         fileDetails
	root, dir, filter, status       string
	tree, entries, shown, bookmarks []goi.CollectionItem
	directory, selection, marked    goi.Selection
	view                            int
	rename, draft                   string
}

func (b *browser) rowIcon(item goi.CollectionItem) *goi.Icon  { return b.entryIcon(item, 32) }
func (b *browser) tileIcon(item goi.CollectionItem) *goi.Icon { return b.entryIcon(item, 96) }
func (b *browser) entryIcon(item goi.CollectionItem, size int) *goi.Icon {
	if b.icons == nil {
		return item.Icon
	}
	q := icons.Request{Path: item.ID, Directory: item.Branch, Size: size, Scale: b.scale}
	if b.picked != nil {
		// Browser selection names are not local paths.
		q.Path = ""
		if !item.Branch {
			q.MIME = filepath.Ext(item.Label)
		}
	}
	return b.icons.Preview(q, b.wake).Icon
}

func (b *browser) read(path string) ([]goi.CollectionItem, error) {
	if b.picked != nil {
		return b.picked.dirs[path], nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	items := make([]goi.CollectionItem, 0, len(entries))
	for _, entry := range entries {
		it := goi.CollectionItem{ID: filepath.Join(path, entry.Name()), Label: entry.Name(), Icon: file}
		if entry.IsDir() {
			it.Branch = true
			it.Icon = folder
		}
		items = append(items, it)
	}
	sortEntries(items)
	return items, nil
}

func sortEntries(items []goi.CollectionItem) {
	slices.SortStableFunc(items, func(a, b goi.CollectionItem) int {
		if a.Branch == b.Branch {
			return 0
		}
		if a.Branch {
			return -1
		}
		return 1
	})
}

func (b *browser) filterItems() {
	b.shown = b.shown[:0]
	q := strings.ToLower(b.filter)
	for _, it := range b.entries {
		if strings.Contains(strings.ToLower(it.Label), q) {
			b.shown = append(b.shown, it)
		}
	}
	b.details.sort(b.shown)
}

func (b *browser) open(path string) {
	if path == "" {
		return
	}
	info, err := b.stat(path)
	if err != nil {
		b.status = err.Error()
		return
	}
	if info != nil && !info.IsDir() {
		b.status = fmt.Sprintf("%s   /   %d bytes   /   %s", info.Name(), info.Size(), info.ModTime().Format("2006-01-02 15:04"))
		return
	}
	items, err := b.read(path)
	if err != nil {
		b.status = err.Error()
		return
	}
	b.dir, b.entries, b.filter, b.status = path, items, "", ""
	b.details.info = nil
	b.details.by = ""
	b.selection.Set()
	b.directory.Set(path)
	b.filterItems()
}

func find(items []goi.CollectionItem, id string) *goi.CollectionItem {
	for j := range items {
		if items[j].ID == id {
			return &items[j]
		}
		if child := find(items[j].Children, id); child != nil {
			return child
		}
	}
	return nil
}

func (b *browser) expand(id string) {
	node := find(b.tree, id)
	if node == nil || !node.Expanded || node.Children != nil {
		return
	}
	items, err := b.read(id)
	if err != nil {
		node.Expanded = false
		b.status = err.Error()
		return
	}
	for _, it := range items {
		if it.Branch {
			node.Children = append(node.Children, it)
		}
	}
}

// Keep paths unique and retain custom labels when an item is moved.
func (b *browser) bookmark(d *goi.CollectionDrop) {
	if d == nil {
		return
	}
	var moved, rest []goi.CollectionItem
	for _, id := range d.IDs {
		it := find(b.bookmarks, id)
		if it == nil {
			it = find(b.entries, id)
		}
		if it != nil {
			copy := *it
			copy.Branch = false
			moved = append(moved, copy)
		}
	}
	at := -1
	for _, it := range b.bookmarks {
		if it.ID == d.Target {
			at = len(rest)
			if d.Position == goi.DropAfter && !slices.Contains(d.IDs, it.ID) {
				at++
			}
		}
		if !slices.Contains(d.IDs, it.ID) {
			rest = append(rest, it)
		}
	}
	if at < 0 {
		at = len(rest)
	}
	b.bookmarks = slices.Insert(rest, at, moved...)
	b.marked.Set(d.IDs...)
}

func (b *browser) frame(u *goi.UI) {
	b.wake, b.scale = u.Waker(), u.Scale()
	if b.picked != nil {
		b.picker(u)
		if b.dir == "" {
			if b.status != "" {
				u.Label(b.status)
			}
			return
		}
	}
	var switchView bool
	u.RegionPanel("toolbar", func(u *goi.UI) {
		bar := u.Split(goi.Fixed(68), goi.Flex(1), goi.Fixed(234))
		bar[0].Disabled(b.dir == b.root, func(v *goi.UI) {
			up := lucide.Up
			if b.icons != nil {
				up = b.icons.Preview(icons.Request{Name: icons.Up, Size: 20, Scale: b.scale}, b.wake).Icon
			}
			if v.IconButton("up", up, "Up", goi.ButtonStyle{Padding: 4}) {
				b.open(filepath.Dir(b.dir))
			}
		})
		bar[1].Label(b.dir, goi.LabelStyle{Ellipsis: true})
		switchView = bar[2].Tabs("view", []string{"List", "Grid", "Details"}, &b.view)
	})
	status := u.Theme.Region("statusbar")
	reserve := u.Theme.Gap + 2*status.Padding + max(status.Height, status.FontSize+4)
	cols := u.Split(goi.Fixed(224), goi.Flex(1))
	cols[0].RegionPanel("sidebar", func(left *goi.UI) {
		left.Label("Folders")
		h := max(100, left.AvailableHeight()-reserve-max(left.Theme.Height, left.Theme.FontSize+4)-2*left.Theme.Gap)
		tree := left.TreeCollection("folders", b.tree, &b.directory, h*.48, goi.CollectionOptions{Icon: b.rowIcon})
		if tree.Toggled != "" {
			b.expand(tree.Toggled)
		}
		if tree.Changed {
			b.open(b.directory.Cursor)
		} else if tree.Activated != "" {
			b.open(tree.Activated)
		}
		left.Label("Bookmarks")
		marks := left.ListCollection("marks", b.bookmarks, &b.marked, h*.52,
			goi.CollectionOptions{Multi: true, DragGroup: "paths", DropGroup: "paths", Layout: b.bookmarkRow, Icon: b.rowIcon})
		b.bookmark(marks.Drop)
		b.open(marks.Activated)
		left.ContextMenu("marks", []goi.MenuItem{
			{Label: "Rename bookmark", Disabled: len(b.marked.IDs) != 1, Action: func() {
				if len(b.marked.IDs) == 1 {
					if it := find(b.bookmarks, b.marked.IDs[0]); it != nil {
						b.rename, b.draft = it.ID, it.Label
					}
				}
			}},
			{Label: "Remove bookmarks", Disabled: len(b.marked.IDs) == 0, Action: func() {
				b.bookmarks = slices.DeleteFunc(b.bookmarks, func(it goi.CollectionItem) bool { return b.marked.Contains(it.ID) })
				b.marked.Set()
			}},
		})
	})
	cols[1].RegionPanel("content", func(right *goi.UI) {
		right.TextField("filter", "Filter this folder", &b.filter, goi.TextFieldOptions{Clearable: true})
		h := max(100, right.AvailableHeight()-reserve)
		if right.State("filter").Changed {
			b.filterItems()
		}
		o := goi.CollectionOptions{Multi: true, DragGroup: "paths", Icon: b.rowIcon}
		if switchView {
			o.Reveal = b.selection.Cursor
		}
		var result goi.CollectionResult
		right.Scope(b.dir, func(v *goi.UI) {
			if b.view == 2 {
				result = b.details.frame(v, b, h, o)
				return
			}
			view := v.ListCollection
			if b.view == 1 {
				view = v.GridView
				o.Icon = b.tileIcon
			}
			result = view("entries", b.shown, &b.selection, h, o)
		})
		b.open(result.Activated)
	})
	u.RegionPanel("statusbar", func(u *goi.UI) {
		if b.status != "" {
			u.Label(b.status, goi.LabelStyle{Ellipsis: true})
		} else {
			u.Label(fmt.Sprintf("%d shown   /   %d selected      Drag to Bookmarks. Right-click a bookmark for actions.", len(b.shown), len(b.selection.IDs)))
		}
	})
}

func (b *browser) bookmarkRow(u *goi.UI, c goi.CollectionCell) {
	if c.Item.ID != b.rename {
		u.IconLabel(c.Item.Icon, c.Item.Label, goi.LabelStyle{Height: c.Bounds.H, Text: c.Text, Ellipsis: true})
		return
	}
	submit := u.TextField("name", "Name", &b.draft)
	if submit || u.State("name").FocusLost {
		if submit && b.draft != "" {
			if it := find(b.bookmarks, b.rename); it != nil {
				it.Label = b.draft
			}
		}
		b.rename = ""
	} else if !u.Focused("name") {
		u.Focus("name")
	}
}

func main() {
	if goi.Backend == "goiweb" {
		b := browser{picked: &selection{}, view: 1, icons: icons.Lucide()}
		if err := goi.Run(goi.Options{Title: "Goi files", ScreenReader: true, OnDropDocuments: b.selectFiles}, b.frame); err != nil {
			log.Fatal(err)
		}
		return
	}
	path := "."
	if len(os.Args) > 1 {
		path = os.Args[1]
	}
	root, err := filepath.Abs(path)
	if err != nil {
		log.Fatal(err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		log.Fatal(err)
	}
	b := browser{root: root, view: 1, icons: icons.Global(), tree: []goi.CollectionItem{{ID: root, Label: filepath.Base(root), Icon: folder, Branch: true, Expanded: true}}}
	b.open(root)
	if b.dir == "" {
		log.Fatalf("Cannot browse %s: %s", root, b.status)
	}
	b.expand(root)
	t, err := theme.Global()
	if err != nil {
		log.Print(err)
	}
	var stop func()
	defer func() {
		if stop != nil {
			stop()
		}
	}()
	if err := goi.Run(goi.Options{
		Theme: t, Title: "Goi files", Decorations: goi.DecorationsClient,
		Width: 960, Height: 640, MinWidth: 560, MinHeight: 420,
	}, func(u *goi.UI) {
		if stop == nil {
			stop = b.icons.Watch(u.Waker())
		}
		b.frame(u)
	}); err != nil {
		log.Fatal(err)
	}
}
