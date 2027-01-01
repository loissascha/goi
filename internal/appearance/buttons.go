package appearance

import (
	"fmt"
	"strings"
)

type Button uint8

const (
	Minimize Button = iota + 1
	Maximize
	Close
)

type Layout struct{ Left, Right []Button }

func defaultLayout() Layout {
	return Layout{Right: []Button{Minimize, Maximize, Close}}
}

func WindowButtons() (Layout, error) {
	c, err := Read()
	if err != nil {
		return defaultLayout(), err
	}
	return resolve(c.WindowButtons)
}

func resolve(value string) (Layout, error) {
	switch value {
	case "", "right":
		return defaultLayout(), nil
	case "left":
		return Layout{Left: []Button{Close, Maximize, Minimize}}, nil
	}
	if l, ok := parse(value); ok {
		return l, nil
	}
	return defaultLayout(), fmt.Errorf("invalid window_buttons %q: expected left, right or a left:right layout with unique close, minimize and maximize buttons", value)
}

func parse(value string) (Layout, bool) {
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
