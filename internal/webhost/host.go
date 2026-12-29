// Package webhost defines the contract between webview and native window hosts.
package webhost

import "image"

type Command struct {
	Kind, Data string
}

type Frame struct {
	ID        int64
	Box, Clip image.Rectangle
	Commands  []Command
}

type State struct {
	URL, Title                       string
	Loading, CanGoBack, CanGoForward bool
	Err                              error
}

type Surface interface {
	Hide()
	Detach()
}

// Keep clipped views alive, but dispose of views removed from the layout.
type Registry map[Surface]Visibility
type Visibility uint8

const (
	absent Visibility = iota
	Clipped
	Visible
)

func (r Registry) Finish(closeAll, obstructed bool) {
	for s, visible := range r {
		if closeAll || visible == absent {
			s.Detach()
			delete(r, s)
		} else {
			if visible == Clipped || obstructed {
				s.Hide()
			}
			r[s] = absent
		}
	}
}
