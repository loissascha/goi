//go:build !android

package theme

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/godbus/dbus/v5"
	"github.com/loissascha/goi"
)

// WatchGlobal resolves Global on a worker initially and after config or
// portal color-scheme changes. Apply successful updates on the UI loop.
// Stop cancels future updates; an in-flight callback may finish.
func WatchGlobal(changed func(*goi.Theme, error)) (stop func(), err error) {
	if changed == nil {
		return nil, errors.New("theme: missing change callback")
	}
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	root := filepath.Dir(dir)
	themes := filepath.Join(dir, "themes")
	config := filepath.Join(dir, "appearance.toml")
	// Watch parents for atomic replacements and first-time creation.
	if err = w.Add(root); err != nil {
		w.Close()
		return nil, err
	}
	add := func() error {
		for _, path := range []string{dir, themes} {
			if e := w.Add(path); e != nil && !errors.Is(e, os.ErrNotExist) {
				return e
			}
		}
		return nil
	}
	if err = add(); err != nil {
		w.Close()
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		defer w.Close()
		var signals chan *dbus.Signal
		if os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "" {
			if c, e := dbus.ConnectSessionBus(dbus.WithContext(ctx)); e == nil {
				defer c.Close()
				signals = make(chan *dbus.Signal, 8)
				c.Signal(signals)
				defer c.RemoveSignal(signals)
				match, done := context.WithTimeout(ctx, time.Second)
				_ = c.AddMatchSignalContext(match, dbus.WithMatchInterface("org.freedesktop.portal.Settings"), dbus.WithMatchMember("SettingChanged"), dbus.WithMatchArg(0, "org.freedesktop.appearance"), dbus.WithMatchArg(1, "color-scheme"))
				done()
			}
		}
		timer := time.NewTimer(0)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case e, ok := <-w.Events:
				if !ok {
					return
				}
				if e.Name == dir || e.Name == themes {
					if err := add(); err != nil {
						changed(nil, err)
					}
				} else if e.Name != config && !(filepath.Dir(e.Name) == themes && filepath.Ext(e.Name) == ".toml") {
					continue
				}
			case err, ok := <-w.Errors:
				if !ok {
					return
				}
				changed(nil, err)
			case _, ok := <-signals:
				if !ok {
					signals = nil
					continue
				}
			case <-timer.C:
				t, err := Global()
				if ctx.Err() == nil {
					changed(t, err)
				}
				continue
			}
			timer.Reset(80 * time.Millisecond)
		}
	}()
	return cancel, nil
}
