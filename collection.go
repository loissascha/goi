package goi

import (
	"image"
	"slices"
	"strings"
	"time"
)

// CollectionItem IDs must be unique and nonempty within a collection.
// Trees update Expanded in place. Branch allows an empty or unloaded folder.
type CollectionItem struct {
	ID, Label, Subtitle        string
	Icon                       *Icon
	Thumbnail                  image.Image
	Disabled, Branch, Expanded bool
	Children                   []CollectionItem
}

// Selection belongs to the application. IDs survive sorting and filtering.
// Cursor is the keyboard position; Anchor is the start of a Shift range.
type Selection struct {
	IDs            []string
	Cursor, Anchor string
}

func (s Selection) Contains(id string) bool { return slices.Contains(s.IDs, id) }

// Set replaces the selection. Pass no IDs to clear it.
func (s *Selection) Set(ids ...string) {
	*s = Selection{IDs: slices.Clone(ids)}
	if len(ids) > 0 {
		s.Cursor = ids[len(ids)-1]
		s.Anchor = ids[0]
	}
}

// CollectionOptions is shared by ListCollection, GridView, HorizontalCollection and TreeCollection.
type CollectionOptions struct {
	ActivateOnSingleClick bool // A plain click or tap activates instead of waiting for a double-click.
	ToggleOnClick         bool // With Multi, plain clicks toggle one item.
	Multi                 bool
	Style                 ListStyle
	MinCellWidth          float32           // Grid only; default 120. Style.RowHeight sets tile height.
	CellWidth             float32           // HorizontalCollection only; fixed width, default 120.
	Scroll                *HorizontalScroll // HorizontalCollection only; optional position and commands.
	Arrows                *ScrollArrows     // HorizontalCollection only; nil hides both buttons.
	HideScrollbar         bool              // HorizontalCollection only; reclaim the scrollbar's height.
	AutoRowHeight         bool              // Grid only: size each row to its tallest cell. RowHeight is an initial estimate.
	Indent                float32           // Tree only.
	Reveal                string            // Scroll to a visible ID. Clear after one frame.
	DragGroup, DropGroup  string            // Nonempty matching groups enable in-window drops.
	// Icon supplies a display icon for visible rows only. Keep the callback
	// nonblocking; nil preserves the item's own icon.
	Icon func(CollectionItem) *Icon
	// Layout replaces the default content. Each visible item gets a clipped,
	// ID-scoped region for ordinary widgets or a canvas.
	Layout func(*UI, CollectionCell)
}

// CollectionCell describes a visible item's content area in window coordinates.
// With AutoRowHeight, Bounds.H is provisional. Size content from its width.
type CollectionCell struct {
	Item                       CollectionItem
	Bounds                     Rect
	Text                       Color
	Selected, Focused, Hovered bool
}

// CollectionResult reports item IDs for this frame only.
type CollectionResult struct {
	Changed                     bool // IDs or their order changed.
	Activated, Context, Toggled string
	MiddleClicked               string // Same enabled item pressed and released; leaves focus and selection alone.
	Drop                        *CollectionDrop
}

type collectionLayout uint8

const (
	listLayout collectionLayout = iota
	gridLayout
	treeLayout
	horizontalLayout
)

// ListCollection displays rich rows with stable selection and item events.
// Pass [AutoHeight] to fit all rows and let the parent scroll.
func (u *UI) ListCollection(id string, items []CollectionItem, s *Selection, height float32, options ...CollectionOptions) CollectionResult {
	return u.collection(id, items, s, height, listLayout, option(options))
}

// GridView lays out equal-width tiles, wrapping to fit the available width.
// Tab and D-pad entry reveal Cursor, initializing it to the first enabled
// item if needed without changing the selected IDs or range anchor.
// Pass [AutoHeight] to fit all rows and let the parent scroll. This works
// with both fixed row heights and [CollectionOptions.AutoRowHeight].
func (u *UI) GridView(id string, items []CollectionItem, s *Selection, height float32, options ...CollectionOptions) CollectionResult {
	return u.collection(id, items, s, height, gridLayout, option(options))
}

// HorizontalCollection displays a single scrolling row of fixed-width tiles.
// Height includes the scrollbar when needed. Use a positive height and
// CollectionOptions.CellWidth to size tiles. Focus and selection match GridView.
func (u *UI) HorizontalCollection(id string, items []CollectionItem, s *Selection, height float32, options ...CollectionOptions) CollectionResult {
	o := option(options)
	o.CellWidth = positive(o.CellWidth, 120)
	return u.collection(id, items, s, max(0, height), horizontalLayout, o)
}

// TreeCollection displays expanded descendants. Click a disclosure marker
// to expand a branch independently of selection.
// Pass [AutoHeight] to fit the expanded tree and let the parent scroll.
func (u *UI) TreeCollection(id string, items []CollectionItem, s *Selection, height float32, options ...CollectionOptions) CollectionResult {
	return u.collection(id, items, s, height, treeLayout, option(options))
}

type collectionRow struct {
	item          *CollectionItem
	depth, parent int
}

// Flat views access the caller's slice directly. Only trees need an index
// over the expanded hierarchy.
type collectionRows struct {
	source *GridSource
	items  []CollectionItem
	tree   []collectionRow
}

func expandedRowCount(items []CollectionItem) int {
	n := len(items)
	for j := range items {
		if items[j].Expanded {
			n += expandedRowCount(items[j].Children)
		}
	}
	return n
}

func (r *collectionRows) flatten() {
	// Count on first use. Later frames reuse the storage but rebuild the
	// index because callers can change the hierarchy between frames.
	clear(r.tree)
	r.tree = r.tree[:0]
	if cap(r.tree) == 0 {
		r.tree = slices.Grow(r.tree, expandedRowCount(r.items))
	}
	var visit func([]CollectionItem, int, int)
	visit = func(items []CollectionItem, depth, parent int) {
		for j := range items {
			item := &items[j]
			r.tree = append(r.tree, collectionRow{item, depth, parent})
			if item.Expanded {
				visit(item.Children, depth+1, len(r.tree)-1)
			}
		}
	}
	visit(r.items, 0, -1)
}
func (r collectionRows) len() int {
	if r.source != nil {
		return r.source.Count
	}
	if r.tree != nil {
		return len(r.tree)
	}
	return len(r.items)
}
func (r collectionRows) at(j int) collectionRow {
	if r.source != nil {
		item := r.source.Row(j)
		return collectionRow{&item, 0, -1}
	}
	if r.tree != nil {
		return r.tree[j]
	}
	return collectionRow{&r.items[j], 0, -1}
}
func (r collectionRows) index(id string) int {
	if id != "" {
		if r.source != nil && r.source.Index != nil {
			j := r.source.Index(id)
			if j >= 0 && j < r.len() && r.at(j).item.ID == id {
				return j
			}
			return -1
		}
		for j := 0; j < r.len(); j++ {
			if r.at(j).item.ID == id {
				return j
			}
		}
	}
	return -1
}

func (r collectionRows) choose(s *Selection, j int, multi bool, mods Modifiers, move bool) {
	item := r.at(j).item
	if item.Disabled {
		return
	}
	id := item.ID
	toggle := multi && mods&ModShortcut != 0
	if multi && mods.Shift() {
		start := r.index(s.Anchor)
		if start < 0 {
			start = r.index(s.Cursor)
		}
		if start < 0 {
			start = j
		}
		s.Anchor = r.at(start).item.ID
		seen := map[string]bool{}
		if toggle {
			for _, k := range s.IDs {
				seen[k] = true
			}
		} else {
			s.IDs = nil
		}
		for k := min(start, j); k <= max(start, j); k++ {
			it := r.at(k).item
			if !it.Disabled && !seen[it.ID] {
				s.IDs = append(s.IDs, it.ID)
			}
		}
	} else if toggle {
		if !move {
			if k := slices.Index(s.IDs, id); k >= 0 {
				s.IDs = slices.Delete(s.IDs, k, k+1)
			} else {
				s.IDs = append(s.IDs, id)
			}
			s.Anchor = id
		}
	} else {
		s.Set(id)
	}
	s.Cursor = id
}

func (r collectionRows) next(j, cols int, k key) int {
	n := r.len()
	step := 1
	switch k {
	case keyHome:
		j = 0
	case keyEnd:
		j = n - 1
		step = -1
	case keyLeft:
		j--
		step = -1
	case keyRight:
		j++
	case keyUp:
		if j < 0 {
			j = 0
		} else {
			j -= cols
			step = -1
		}
	case keyDown:
		if j < 0 {
			j = 0
		} else if j+cols >= n && j/cols < (n-1)/cols {
			j = n - 1
		} else {
			j += cols
		}
	default:
		return -1
	}
	for ; j >= 0 && j < n; j += step {
		if !r.at(j).item.Disabled {
			return j
		}
	}
	return -1
}

func (r collectionRows) search(v *viewport, text string, from int, now time.Time) int {
	if now.Sub(v.searchAt) > time.Second {
		v.prefix = ""
	}
	v.searchAt = now
	v.prefix += strings.ToLower(text)
	for step := 1; step <= r.len(); step++ {
		j := (from + step) % r.len()
		it := r.at(j).item
		if !it.Disabled && strings.HasPrefix(strings.ToLower(it.Label), v.prefix) {
			return j
		}
	}
	return -1
}

// A horizontal row can be very long. Check the last cursor and the visible
// tiles before scanning for an arbitrary ID. Always validate after a reorder.
func (r collectionRows) eventIndex(id string, x *viewport, width float32) int {
	if x != nil && id != "" && width > 0 {
		if j := x.rowIndex - 1; j >= 0 && j < r.len() && r.at(j).item.ID == id {
			return j
		}
		end := min(r.len(), int((x.offset+x.box.W)/width)+1)
		for j := int(x.offset / width); j < end; j++ {
			if r.at(j).item.ID == id {
				x.rowIndex = j + 1
				return j
			}
		}
	}
	return r.index(id)
}

func (r *collectionRows) events(i *input, events []action, v *viewport, layout collectionLayout, cols int, h float32, s *Selection, o CollectionOptions) CollectionResult {
	var result CollectionResult
	reveal := o.Reveal
	focused := i.focus == v.id
	entry := -1
	grid := layout == gridLayout || layout == horizontalLayout
	if grid && i.gridFocus == v.id && focused {
		entry = r.eventIndex(s.Cursor, v.xAxis, o.CellWidth)
		if entry < 0 || r.at(entry).item.Disabled {
			entry = r.next(-1, cols, keyHome)
			// Merely enabling remote mode should leave the first
			// directional press free to enter the grid.
			if entry >= 0 && !i.gridFocusAutomatic {
				s.Cursor = r.at(entry).item.ID
			}
		}
	}
	var before []string
	// A captured pointer can queue many motions between frames. Ignore
	// them without copying a potentially large selection.
	compare := false
	for _, e := range events {
		if e.dpad && i.focus != v.id {
			continue
		}
		if e.middle {
			result.MiddleClicked = e.item
			continue
		}
		if e.drop != nil {
			if o.DropGroup != "" && e.drop.group == o.DropGroup && r.validDrop(e.drop, v.id) {
				result.Drop = &e.drop.CollectionDrop
			}
			continue
		}
		if e.drag && !e.click {
			continue
		}
		if !compare {
			before = slices.Clone(s.IDs)
			compare = true
		}
		if e.key == keySelectAll && o.Multi {
			s.Set()
			for j := 0; j < r.len(); j++ {
				it := r.at(j).item
				if !it.Disabled {
					s.IDs = append(s.IDs, it.ID)
				}
			}
			if len(s.IDs) > 0 {
				s.Cursor = s.IDs[0]
				s.Anchor = s.Cursor
			}
			continue
		}
		mods := e.mods
		if e.shift {
			mods |= ModShift
		}
		j := -1
		pointer := e.click || e.right
		if pointer {
			if e.item == "" {
				if e.click && mods&(ModShortcut|ModShift) == 0 {
					s.Set()
				}
				continue
			}
			j = r.eventIndex(e.item, v.xAxis, o.CellWidth)
		} else {
			j = r.eventIndex(s.Cursor, v.xAxis, o.CellWidth)
		}
		if j >= 0 {
			row := r.at(j)
			it := row.item
			if it.Disabled && pointer {
				continue
			}
			if e.right {
				if !s.Contains(it.ID) {
					s.Set(it.ID)
				}
				result.Context = it.ID
				continue
			}
			if layout == treeLayout && !it.Disabled {
				branch := it.Branch || len(it.Children) > 0
				if branch && (e.marker || e.key == keyRight && !it.Expanded || e.key == keyLeft && it.Expanded) {
					it.Expanded = !it.Expanded
					result.Toggled = it.ID
					r.flatten()
					v.measure(float32(r.len()) * h)
					continue
				}
				if e.key == keyLeft || e.key == keyRight {
					next := row.parent
					if e.key == keyRight {
						next = -1
						for k := j + 1; k < r.len() && r.at(k).depth > row.depth; k++ {
							if r.at(k).parent == j && !r.at(k).item.Disabled {
								next = k
								break
							}
						}
					}
					if next >= 0 && !r.at(next).item.Disabled {
						r.choose(s, next, o.Multi, mods, true)
						reveal = s.Cursor
					}
					continue
				}
			}
			if e.key == keyEnter && !it.Disabled {
				result.Activated = it.ID
				continue
			}
			if e.click || e.key == keySpace {
				activate := e.double
				if o.ActivateOnSingleClick {
					activate = e.click && !e.double && mods == 0
				}
				if (e.key == keySpace || o.ToggleOnClick && !mods.Shift()) && o.Multi {
					mods |= ModShortcut
				}
				r.choose(s, j, o.Multi, mods, false)
				if activate {
					result.Activated = it.ID
				}
				continue
			}
		}
		if pointer {
			continue
		}
		if e.dpad && e.key != keyEnter {
			j = r.dpadNext(i, v.parent, j, cols, e.key)
		} else if strings.TrimSpace(e.text) != "" && mods&(ModShortcut|ModAlt) == 0 {
			j = r.search(v, e.text, j, i.now())
			mods = 0
		} else {
			j = r.next(j, cols, e.key)
		}
		if j >= 0 {
			if o.Multi && o.ToggleOnClick && !mods.Shift() {
				mods |= ModShortcut
			}
			r.choose(s, j, o.Multi, mods, true)
			if layout == horizontalLayout {
				v.xAxis.rowIndex = j + 1
			}
			reveal = s.Cursor
		}
	}
	j := entry
	if reveal != "" {
		j = r.eventIndex(reveal, v.xAxis, o.CellWidth)
	}
	if j >= 0 && grid {
		v.focusReveal = focused && (reveal == "" || reveal != o.Reveal)
		if v.grid != nil {
			v.grid.reveal = j
			v.grid.revealItem(v)
		} else {
			v.rowIndex = j + 1
			v.revealGridRow(float32(j/cols)*h, h)
		}
	} else if j >= 0 {
		v.reveal(float32(j/cols)*h, h)
	} else if grid && v.grid == nil && v.rowIndex > 0 && v.rowIndex <= r.len() {
		// The parent's new scrollbar may have changed the column count.
		v.revealGridRow(float32((v.rowIndex-1)/cols)*h, h)
	} else {
		v.rowIndex = 0
	}
	if layout == horizontalLayout && v.rowIndex > 0 {
		v.xAxis.rowIndex = v.rowIndex
		v.xAxis.reveal(float32(v.rowIndex-1)*o.CellWidth, o.CellWidth)
	}
	result.Changed = compare && !slices.Equal(before, s.IDs)
	return result
}
