//go:build !sdl3

package mobile

import (
	"encoding/json"
	"errors"
	"image"

	"github.com/loissascha/goi/internal/webhost"
)

// All state changes run on the Go layout goroutine. Send a snapshot to
// the native thread only when geometry, membership or commands change.
type Browser struct {
	ID       int64
	Bounds   [8]int
	Commands []webhost.Command
	source   webhost.Command
	state    webhost.State
}

func (b *Browser) Update(f webhost.Frame) webhost.State {
	w := active.Load()
	if w == nil {
		return webhost.State{}
	}
	if w.browsers == nil {
		w.browsers = make(map[int64]*Browser)
	}
	if w.browsers[b.ID] != b || len(f.Commands) > 0 {
		w.browserDirty = true
	}
	w.browsers[b.ID] = b
	b.move(f.Box, f.Clip)
	for _, cmd := range f.Commands {
		if cmd.Kind == "url" || cmd.Kind == "html" {
			b.source = cmd
			b.state = webhost.State{Loading: true}
		}
	}
	b.Commands = append(b.Commands, f.Commands...)
	return b.state
}

func (b *Browser) move(r, c image.Rectangle) {
	bounds := [8]int{r.Min.X, r.Min.Y, r.Dx(), r.Dy(), c.Min.X, c.Min.Y, c.Dx(), c.Dy()}
	if b.Bounds != bounds {
		b.Bounds = bounds
		if w := active.Load(); w != nil {
			w.browserDirty = true
		}
	}
}
func (b *Browser) Hide() { b.move(image.Rectangle{}, image.Rectangle{}) }
func (b *Browser) Close() {
	if w := active.Load(); w != nil {
		delete(w.browsers, b.ID)
		w.browserDirty = true
	}
}

func browserFrames(reset bool) []byte {
	var data []byte
	dispatch(func(w *Window) (bool, error) {
		list := make([]*Browser, 0, len(w.browsers))
		for _, b := range w.browsers {
			if reset && len(b.Commands) == 0 && b.source.Kind != "" {
				b.Commands = []webhost.Command{b.source}
			}
			list = append(list, b)
		}
		data, _ = json.Marshal(list)
		for _, b := range list {
			b.Commands = nil
		}
		w.browserDirty = false
		return false, nil
	})
	return data
}

func browserReport(data []byte) {
	var s struct {
		ID                               int64
		URL, Title, Error                string
		Loading, CanGoBack, CanGoForward bool
	}
	if json.Unmarshal(data, &s) != nil {
		return
	}
	dispatch(func(w *Window) (bool, error) {
		if b := w.browsers[s.ID]; b != nil {
			b.state = webhost.State{URL: s.URL, Title: s.Title, Loading: s.Loading, CanGoBack: s.CanGoBack, CanGoForward: s.CanGoForward}
			if s.Error != "" {
				b.state.Err = errors.New(s.Error)
			}
			wake()
		}
		return false, nil
	})
}
