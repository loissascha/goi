package appearance

import (
	"fmt"
	"runtime"
	"strings"
)

type Button uint8

const (
	Minimize Button = iota + 1
	Maximize
	Close
)

type Layout struct{ Left, Right []Button }

func standard(left bool) Layout {
	if left {
		return Layout{Left: []Button{Close, Minimize, Maximize}}
	}
	return Layout{Right: []Button{Minimize, Maximize, Close}}
}

func WindowButtons() (Layout, error) {
	c, err := Read()
	if err != nil {
		return standard(runtime.GOOS == "darwin"), err
	}
	return resolve(c.WindowButtons, desktopButtons)
}

func resolve(value string, desktop func() Layout) (Layout, error) {
	switch value {
	case "", "auto":
		if l := desktop(); len(l.Left)+len(l.Right) > 0 {
			return l, nil
		}
		return standard(runtime.GOOS == "darwin"), nil
	case "left", "right":
		return standard(value == "left"), nil
	}
	if l, ok := parse(value, false); ok {
		return l, nil
	}
	return standard(runtime.GOOS == "darwin"), fmt.Errorf("invalid window_buttons %q: expected auto, left, right or a left:right layout with unique close, minimize and maximize buttons", value)
}

func parse(value string, native bool) (Layout, bool) {
	left, right, ok := strings.Cut(value, ":")
	if !ok || strings.Contains(right, ":") {
		return Layout{}, false
	}
	var seen [4]bool
	var l Layout
	for i, side := range []string{left, right} {
		if strings.TrimSpace(side) == "" {
			continue
		}
		for token := range strings.SplitSeq(side, ",") {
			var b Button
			switch strings.TrimSpace(token) {
			case "minimize":
				b = Minimize
			case "maximize":
				b = Maximize
			case "close":
				b = Close
			default:
				// Desktop layouts can contain menu, appmenu, spacer, etc.
				if native {
					continue
				}
				return Layout{}, false
			}
			if seen[b] {
				return Layout{}, false
			}
			seen[b] = true
			if i == 0 {
				l.Left = append(l.Left, b)
			} else {
				l.Right = append(l.Right, b)
			}
		}
	}
	return l, len(l.Left)+len(l.Right) > 0
}
