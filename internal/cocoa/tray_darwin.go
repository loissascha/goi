//go:build goicocoa && !sdl3

package cocoa

import (
	"context"
	"errors"
	"image"
	"image/draw"
)

// The target is process-wide. Only the AppKit thread accesses this table.
var actions = make(map[id]func())

type Tray struct {
	bar, item id
	senders   []id
}
type Menu struct {
	obj  id
	tray *Tray
}

func (t *Tray) bind(sender id, fn func()) {
	t.senders = append(t.senders, sender)
	actions[sender] = fn
	msg(sender, "setTarget:", target)
	msg(sender, "setAction:", sel("goiAction:"))
}

func NewTray(ctx context.Context, title string, icon image.Image, activate func(), build func(Menu)) (*Tray, error) {
	var t *Tray
	err := onMain(ctx, func() error {
		var err error
		t, err = newTray(title, icon, activate, build)
		if err == nil {
			current.Load().trays[t] = true
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return t, nil
}

func newTray(title string, icon image.Image, activate func(), build func(Menu)) (*Tray, error) {
	defer pool()()
	bar := msg(class("NSStatusBar"), "systemStatusBar")
	item := msg(bar, "statusItemWithLength:", float64(-1))
	if item == 0 {
		return nil, errors.New("goicocoa: cannot create status item")
	}
	t := &Tray{bar: bar, item: msg(item, "retain")}
	button := msg(item, "button")
	msg(button, "setToolTip:", str(title))
	if icon != nil {
		b := icon.Bounds()
		if b.Empty() || b.Dx() != b.Dy() || b.Dx() > 1024 {
			t.remove()
			return nil, errors.New("goicocoa: invalid tray icon size")
		}
		rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(rgba, rgba.Bounds(), icon, b.Min, draw.Src)
		img := bitmap(rgba, point{18, 18})
		if img == 0 {
			t.remove()
			return nil, errors.New("goicocoa: cannot create tray image")
		}
		msg(button, "setImage:", img)
		msg(img, "release")
	} else {
		if title == "" {
			title = "Goi"
		}
		msg(button, "setTitle:", str(title))
	}
	if build == nil {
		t.bind(button, activate)
	} else {
		t.menu(item, "setMenu:", build)
	}
	return t, nil
}

func (t *Tray) menu(parent id, setter string, build func(Menu)) {
	m := msg(class("NSMenu"), "new")
	msg(m, "setAutoenablesItems:", false)
	build(Menu{m, t})
	msg(parent, setter, m)
	msg(m, "release")
}

func (m Menu) Separator() { msg(m.obj, "addItem:", msg(class("NSMenuItem"), "separatorItem")) }

func (m Menu) Add(label string, disabled, checkable, checked bool, action func(bool), submenu func(Menu)) {
	item := msg(m.obj, "addItemWithTitle:action:keyEquivalent:", str(label), 0, str(""))
	msg(item, "setEnabled:", !disabled)
	if submenu != nil {
		m.tray.menu(item, "setSubmenu:", submenu)
		return
	}
	if checkable {
		msg(item, "setState:", checked)
	}
	m.tray.bind(item, func() {
		if checkable {
			checked = !checked
			msg(item, "setState:", checked)
		}
		action(checked)
	})
}

func (t *Tray) Close() {
	onMain(context.Background(), func() error {
		trays := current.Load().trays
		if trays[t] {
			delete(trays, t)
			t.remove()
		}
		return nil
	})
}

func (t *Tray) remove() {
	defer pool()()
	for _, s := range t.senders {
		delete(actions, s)
	}
	msg(t.bar, "removeStatusItem:", t.item)
	msg(t.item, "release")
}
