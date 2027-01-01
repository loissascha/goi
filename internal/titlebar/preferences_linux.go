//go:build !android && !sdl3

package titlebar

import (
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/loissascha/goi/internal/appearance"
)

// Watch directories rather than files to handle editors' atomic renames.
// No config directories are created. A failed watch still allows startup.
func watchButtons(changed func(appearance.Layout)) func() {
	dir, err := appearance.Dir()
	if err != nil {
		return nil
	}
	root := filepath.Dir(dir)
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil
	}
	if err = w.Add(root); err != nil {
		w.Close()
		return nil
	}
	config := filepath.Join(dir, "appearance.toml")
	kwin := filepath.Join(root, "kwinrc")
	_ = w.Add(dir)
	done := make(chan struct{})
	go func() {
		defer close(done)
		timer := time.NewTimer(time.Hour)
		timer.Stop()
		defer timer.Stop()
		for {
			select {
			case event, ok := <-w.Events:
				if !ok {
					return
				}
				switch event.Name {
				case dir:
					if event.Has(fsnotify.Create) {
						_ = w.Add(dir)
					}
				case config, kwin:
				default:
					continue
				}
			case _, ok := <-w.Errors:
				if !ok {
					return
				}
			case <-timer.C:
				if layout, err := appearance.WindowButtons(); err == nil {
					changed(layout)
				}
				continue
			}
			timer.Reset(80 * time.Millisecond)
		}
	}()
	return func() { w.Close(); <-done }
}
