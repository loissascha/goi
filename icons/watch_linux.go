//go:build !android

package icons

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/godbus/dbus/v5"
)

// Watch directories so atomic file replacements keep working. Desktop
// sessions often update several files together; debounce before re-reading.
func watchLinux(ctx context.Context, changed func()) {
	config, _ := os.UserConfigDir()
	desktop := session()
	var events chan fsnotify.Event
	var errs chan error
	files := map[string]bool{}
	if watcher, err := fsnotify.NewWatcher(); err == nil {
		defer watcher.Close()
		events, errs = watcher.Events, watcher.Errors
		names := []string{"gtk-3.0/settings.ini", "gtk-4.0/settings.ini", "xsettingsd/xsettingsd.conf"}
		switch desktop {
		case "kde":
			names = []string{"kdeglobals"}
		case "lxqt":
			names = append(names, "lxqt/lxqt.conf")
		case "lxde":
			names = append(names, "lxsession/LXDE/desktop.conf")
		case "xfce":
			names = append(names, xfceFile)
		case "gnome", "mate", "cinnamon", "":
			names = append(names, "dconf/user", "glib-2.0/settings/keyfile")
		}
		for _, dir := range configDirs(config) {
			for _, name := range names {
				path := filepath.Join(dir, name)
				if watcher.Add(filepath.Dir(path)) == nil {
					files[path] = true
				}
			}
		}
	}
	var signals chan *dbus.Signal
	if desktop != "kde" && os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "" {
		if c, err := dbus.ConnectSessionBus(dbus.WithContext(ctx)); err == nil {
			defer c.Close()
			signals = make(chan *dbus.Signal, 8)
			c.Signal(signals)
			defer c.RemoveSignal(signals)
			match, stop := context.WithTimeout(ctx, time.Second)
			_ = c.AddMatchSignalContext(match, dbus.WithMatchInterface("org.freedesktop.portal.Settings"), dbus.WithMatchMember("SettingChanged"), dbus.WithMatchArg(1, "icon-theme"))
			if desktop == "xfce" {
				_ = c.AddMatchSignalContext(match, dbus.WithMatchInterface("org.xfce.Xfconf"), dbus.WithMatchMember("PropertyChanged"), dbus.WithMatchArg(1, "/Net/IconThemeName"))
			}
			stop()
		}
	}
	// Close the gap between creating the set and installing the watches.
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case e, ok := <-events:
			if !ok {
				events = nil
				continue
			}
			if files[e.Name] {
				timer.Reset(120 * time.Millisecond)
			}
		case _, ok := <-errs:
			if !ok {
				errs = nil
				continue
			}
			timer.Reset(120 * time.Millisecond)
		case _, ok := <-signals:
			if !ok {
				signals = nil
				continue
			}
			timer.Reset(120 * time.Millisecond)
		case <-timer.C:
			changed()
		}
	}
}
