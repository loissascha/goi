package goi

import (
	"fmt"
	"slices"
	"time"
)

type DropPosition uint8

const (
	DropInto DropPosition = iota // A folder, or empty space in the view (Target == "").
	DropBefore
	DropAfter
)

// CollectionDrop is a request. Validate the move or copy in application
// code. Source is the local widget ID. IDs is a snapshot in display order.
type CollectionDrop struct {
	Source    string
	IDs       []string
	Target    string
	Position  DropPosition
	Modifiers Modifiers
}

type collectionDrop struct {
	CollectionDrop
	owner, group string
}

// Retain only visible item geometry and selected IDs between draws. Never
// retain callbacks, UI handles, thumbnails or the application's item slice.
type collectionHits struct {
	local, drag, drop string
	grid              bool
	cells             []itemHit
	selected          []string
	treeBuffer        []collectionRow
}
type itemHit struct {
	id               string
	box, marker      Rect
	disabled, branch bool
}

func (c *collectionHits) hit(x, y float32) itemHit {
	for _, h := range c.cells {
		if contains(h.box, x, y) {
			return h
		}
	}
	return itemHit{}
}
func (i *input) collectionAt(id string) *collectionHits {
	if id != "" {
		for j := range i.targets {
			if i.targets[j].id == id {
				return i.targets[j].collection
			}
		}
	}
	return nil
}

type itemDrag struct {
	owner, source, group string
	ids                  []string
	x, y                 float32
	active               bool
	scrollAt             time.Time
}

func (i *input) startItemDrag(id string, x, y float32) {
	i.itemDrag = nil
	c := i.collectionAt(id)
	if c == nil || c.drag == "" {
		return
	}
	h := c.hit(x, y)
	if h.id == "" || h.disabled || contains(h.marker, x, y) {
		return
	}
	ids := c.selected
	if !slices.Contains(ids, h.id) {
		ids = []string{h.id}
	}
	i.itemDrag = &itemDrag{owner: id, source: c.local, group: c.drag, ids: ids, x: x, y: y}
}
func (d *itemDrag) move(x, y float32) {
	dx, dy := x-d.x, y-d.y
	if dx*dx+dy*dy >= 25 {
		d.active = true
	}
}

func (d *itemDrag) destination(c *collectionHits, id string, x, y float32) *collectionDrop {
	if c == nil || c.drop != d.group {
		return nil
	}
	h := c.hit(x, y)
	if h.disabled || id == d.owner && slices.Contains(d.ids, h.id) {
		return nil
	}
	position := DropInto
	if h.id != "" {
		t := (y - h.box.Y) / h.box.H
		if c.grid {
			t = (x - h.box.X) / h.box.W
		}
		if !h.branch || t < .25 || t > .75 {
			position = DropBefore
			if t >= .5 {
				position = DropAfter
			}
		}
	}
	return &collectionDrop{owner: d.owner, group: d.group, CollectionDrop: CollectionDrop{
		Source: d.source, IDs: d.ids, Target: h.id, Position: position,
	}}
}

func (i *input) finishItemDrag(id string, x, y float32) bool {
	d := i.itemDrag
	i.itemDrag = nil
	if d == nil {
		return false
	}
	d.move(x, y)
	if !d.active {
		// A release across an adjacent row boundary isn't a click.
		if id == d.owner {
			c := i.collectionAt(id)
			return c != nil && c.hit(d.x, d.y).id != c.hit(x, y).id
		}
		return false
	}
	if drop := d.destination(i.collectionAt(id), id, x, y); drop != nil {
		drop.Modifiers = i.mods
		i.send(id, action{drop: drop})
	}
	return true
}

func (r collectionRows) validDrop(drop *collectionDrop, id string) bool {
	j := r.index(drop.Target)
	if drop.Target != "" && (j < 0 || r.at(j).item.Disabled) {
		return false
	}
	if j >= 0 && drop.Position == DropInto {
		it := r.at(j).item
		if !it.Branch && len(it.Children) == 0 {
			return false
		}
	}
	if drop.owner == id {
		for ; j >= 0; j = r.at(j).parent {
			if slices.Contains(drop.IDs, r.at(j).item.ID) {
				return false
			}
		}
	}
	return true
}

func (u *UI) dragPreview(d *itemDrag) {
	b := Rect{W: 108, H: u.Theme.Height}
	b.X = max(0, min(u.input.x+14, u.windowWidth-b.W))
	b.Y = max(0, min(u.input.y+14, u.Height-b.H))
	label := "1 item"
	if len(d.ids) > 1 {
		label = fmt.Sprintf("%d items", len(d.ids))
	}
	u.rounded(b, u.Theme.Radius, u.Theme.Surface)
	u.border(b, u.Theme.Radius, 1, u.Theme.Accent)
	u.label(inset(b, 10), label, u.Theme.Text, 0)
}

func (u *UI) collectionIndicator(v *viewport, r collectionRows, c *collectionHits) {
	i := u.input
	d := i.itemDrag
	if d == nil || !d.active || i.hit(i.x, i.y) != v.id || !contains(v.clip, i.x, i.y) || d.group != c.drop {
		return
	}
	now := u.Now()
	axis, pos, start, length := v, i.y, v.clip.Y, v.clip.H
	if v.xAxis != nil && c.grid {
		axis, pos, start, length = v.xAxis, i.x, v.clip.X, v.clip.W
	}
	axis.wheelMotion = wheelMotion{}
	if !now.Before(d.scrollAt) {
		edge := min(float32(20), length/4)
		if pos < start+edge {
			axis.offset = max(0, axis.offset-10)
		} else if pos >= start+length-edge {
			axis.offset = min(axis.limit, axis.offset+10)
		}
		d.scrollAt = now.Add(16 * time.Millisecond)
	}
	u.RequestRedrawAt(d.scrollAt)
	drop := d.destination(c, v.id, i.x, i.y)
	if drop == nil || !r.validDrop(drop, v.id) {
		return
	}
	box := c.hit(i.x, i.y).box
	if drop.Target == "" {
		box = v.clip
	}
	if drop.Position != DropInto {
		if c.grid {
			if drop.Position == DropAfter {
				box.X += box.W - 3
			}
			box.W = 3
		} else {
			if drop.Position == DropAfter {
				box.Y += box.H - 3
			}
			box.H = 3
		}
		u.fill(box, u.Theme.Accent)
	} else {
		u.border(box, 0, 2, u.Theme.Accent)
	}
}
