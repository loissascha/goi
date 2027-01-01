//go:build !android

package a11y

import (
	"strconv"
	"unicode/utf8"

	"github.com/go-text/typesetting/segmenter"
	"github.com/godbus/dbus/v5"
)

func (o *object) text() bool { return !o.Password && (o.Role == "text" || o.Role == "textarea") }

func (b *bridge) setSelection(m dbus.Message, index, a, z int32) (bool, *dbus.Error) {
	o, err := b.textObject(m)
	if err != nil {
		return false, err
	}
	if index != 0 || min(a, z) < 0 || max(a, z) > o.charOffset(len(o.Value)) || o.Disabled || b.request == nil {
		return false, nil
	}
	return b.request(o.ID, "select:"+strconv.Itoa(charByte(o.Value, a))+":"+strconv.Itoa(charByte(o.Value, z))), nil
}

func (b *bridge) addSelection(m dbus.Message, a, z int32) (bool, *dbus.Error) {
	return b.setSelection(m, 0, a, z)
}

func (b *bridge) setCaret(m dbus.Message, at int32) (bool, *dbus.Error) {
	return b.setSelection(m, 0, at, at)
}

func (b *bridge) removeSelection(m dbus.Message, index int32) (bool, *dbus.Error) {
	o, err := b.textObject(m)
	if err != nil {
		return false, err
	}
	at := o.charOffset(o.Cursor)
	return b.setSelection(m, index, at, at)
}

func (b *bridge) characterExtents(m dbus.Message, offset int32, coords uint32) (int32, int32, int32, int32, *dbus.Error) {
	o, err := b.textObject(m)
	if err != nil {
		return 0, 0, 0, 0, err
	}
	at := charByte(o.Value, offset)
	for _, c := range o.Characters {
		if offset >= 0 && c.Start <= at && at < c.End {
			r, e := o.convert(rect{c.X, c.Y, c.Width, c.Height}, coords)
			return r.X, r.Y, r.Width, r.Height, e
		}
	}
	return 0, 0, 0, 0, nil
}

func (b *bridge) offsetAtPoint(m dbus.Message, x, y int32, coords uint32) (int32, *dbus.Error) {
	o, err := b.textObject(m)
	if err != nil {
		return -1, err
	}
	for _, c := range o.Characters {
		r, e := o.convert(rect{c.X, c.Y, c.Width, c.Height}, coords)
		if e != nil {
			return -1, e
		}
		if x >= r.X && x < r.X+r.Width && y >= r.Y && y < r.Y+r.Height {
			return o.charOffset(c.Start), nil
		}
	}
	return -1, nil
}
func (o *object) charOffset(at int) int32 {
	return int32(utf8.RuneCountInString(o.Value[:max(0, min(at, len(o.Value)))]))
}

func (b *bridge) textObject(m dbus.Message) (*object, *dbus.Error) {
	o, err := b.lookup(m)
	if err != nil {
		return nil, err
	}
	if !o.text() {
		return nil, dbus.NewError("org.freedesktop.DBus.Error.UnknownInterface", nil)
	}
	return o, nil
}

func charByte(s string, n int32) int {
	for i := range s {
		if n <= 0 {
			return i
		}
		n--
	}
	return len(s)
}

func (b *bridge) getText(m dbus.Message, start, end int32) (string, *dbus.Error) {
	o, err := b.textObject(m)
	if err != nil {
		return "", err
	}
	a := charByte(o.Value, start)
	if end < 0 {
		return o.Value[a:], nil
	}
	return o.Value[a:max(a, charByte(o.Value, end))], nil
}

func (b *bridge) getCharacter(m dbus.Message, at int32) (int32, *dbus.Error) {
	o, err := b.textObject(m)
	if err != nil {
		return 0, err
	}
	i := charByte(o.Value, at)
	if at < 0 || i == len(o.Value) {
		return -1, nil
	}
	r, _ := utf8.DecodeRuneInString(o.Value[i:])
	return r, nil
}

func (b *bridge) getSelection(m dbus.Message, index int32) (int32, int32, *dbus.Error) {
	o, err := b.textObject(m)
	if err != nil {
		return 0, 0, err
	}
	if index != 0 || o.Anchor == o.Cursor {
		return -1, -1, nil
	}
	return o.charOffset(min(o.Anchor, o.Cursor)), o.charOffset(max(o.Anchor, o.Cursor)), nil
}

func (b *bridge) stringAt(m dbus.Message, at int32, granularity uint32) (string, int32, int32, *dbus.Error) {
	o, err := b.textObject(m)
	if err != nil {
		return "", 0, 0, err
	}
	r := []rune(o.Value)
	if at < 0 || int(at) >= len(r) {
		return "", -1, -1, nil
	}
	a, z := int(at), int(at)+1
	switch granularity {
	case 0: // character
	case 1:
		var seg segmenter.Segmenter
		seg.Init(r)
		it := seg.WordIterator()
		for it.Next() {
			w := it.Word()
			if w.Offset > a {
				break
			}
			if end := w.Offset + len(w.Text); end > a {
				a, z = w.Offset, end
				break
			}
		}
	case 3, 4: // logical line or paragraph
		for a > 0 && r[a-1] != '\n' {
			a--
		}
		for z < len(r) && r[z-1] != '\n' {
			z++
		}
	default:
		return "", -1, -1, nil
	}
	return string(r[a:z]), int32(a), int32(z), nil
}
