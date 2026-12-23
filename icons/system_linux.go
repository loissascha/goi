//go:build !android

package icons

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/godbus/dbus/v5"
)

func dataDirs() []string {
	home, _ := os.UserHomeDir()
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		data = filepath.Join(home, ".local", "share")
	}
	dirs := os.Getenv("XDG_DATA_DIRS")
	if dirs == "" {
		dirs = "/usr/local/share:/usr/share"
	}
	out := []string{data}
	for _, d := range filepath.SplitList(dirs) {
		if filepath.IsAbs(d) {
			out = append(out, d)
		}
	}
	return out
}

func init() {
	systemRoots = func() []string {
		home, _ := os.UserHomeDir()
		out := []string{filepath.Join(home, ".icons")}
		for _, dir := range dataDirs() {
			out = append(out, filepath.Join(dir, "icons"))
		}
		return append(out, "/usr/share/pixmaps")
	}
	desktopTheme = linuxTheme
	mimeIcon = linuxMimeIcon()
	desktopIcon = func(id string) string {
		if filepath.IsAbs(id) && strings.HasSuffix(id, ".desktop") {
			return ini(id)["Desktop Entry"]["Icon"]
		}
		if !validName(id) {
			return ""
		}
		for _, dir := range dataDirs() {
			path := filepath.Join(dir, "applications", strings.TrimSuffix(id, ".desktop")+".desktop")
			if name := ini(path)["Desktop Entry"]["Icon"]; name != "" {
				return name
			}
		}
		return ""
	}
}

func linuxMimeIcon() func(string, bool) string {
	load := sync.OnceValue(func() [2]map[string]string {
		db := [2]map[string]string{{}, {}}
		for _, dir := range dataDirs() {
			for i, file := range []string{"icons", "generic-icons"} {
				for line := range strings.SplitSeq(string(read(filepath.Join(dir, "mime", file), 2<<20)), "\n") {
					if m, n, ok := strings.Cut(line, ":"); ok && db[i][m] == "" {
						db[i][m] = n
					}
				}
			}
		}
		return db
	})
	return func(m string, generic bool) string {
		if generic {
			return load()[1][m]
		}
		return load()[0][m]
	}
}

func linuxTheme() string {
	config, _ := os.UserConfigDir()
	if strings.Contains(strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP")), "kde") {
		if n := ini(filepath.Join(config, "kdeglobals"))["Icons"]["Theme"]; validName(n) {
			return n
		}
		return "breeze"
	}
	for _, dir := range []string{"gtk-4.0", "gtk-3.0"} {
		n := strings.Trim(ini(filepath.Join(config, dir, "settings.ini"))["Settings"]["gtk-icon-theme-name"], `"'`)
		if validName(n) {
			return n
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	defer cancel()
	if c, err := dbus.ConnectSessionBus(dbus.WithContext(ctx)); err == nil {
		defer c.Close()
		var v dbus.Variant
		obj := c.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop")
		if obj.CallWithContext(ctx, "org.freedesktop.portal.Settings.Read", 0, "org.gnome.desktop.interface", "icon-theme").Store(&v) == nil {
			if inner, ok := v.Value().(dbus.Variant); ok {
				v = inner
			}
			if n, ok := v.Value().(string); ok && validName(n) {
				return n
			}
		}
	}
	return "Adwaita"
}
