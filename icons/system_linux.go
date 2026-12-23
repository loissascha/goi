//go:build !android

package icons

import (
	"bytes"
	"context"
	"encoding/xml"
	"os"
	"os/exec"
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
	watchTheme = watchLinux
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

// Plasma installs global theme defaults in kdedefaults, normally the first
// XDG_CONFIG_DIRS entry. A user override in XDG_CONFIG_HOME takes priority.
func configDirs(config string) []string {
	dirs := os.Getenv("XDG_CONFIG_DIRS")
	if dirs == "" {
		dirs = "/etc/xdg"
	}
	out := []string{}
	for _, dir := range append([]string{config}, filepath.SplitList(dirs)...) {
		if filepath.IsAbs(dir) {
			out = append(out, dir)
		}
	}
	return out
}

func kdeTheme(config string) string {
	for _, dir := range configDirs(config) {
		// Avoid building maps for all the unrelated desktop settings.
		data := read(filepath.Join(dir, "kdeglobals"), 2<<20)
		icons := false
		for line := range bytes.SplitSeq(data, []byte("\n")) {
			line = bytes.TrimSpace(line)
			if len(line) > 0 && line[0] == '[' {
				icons = string(line) == "[Icons]"
			} else if icons {
				key, value, ok := bytes.Cut(line, []byte("="))
				if ok && string(bytes.TrimSpace(key)) == "Theme" {
					if name := string(bytes.TrimSpace(value)); validName(name) {
						return name
					}
				}
			}
		}
	}
	return ""
}

// Desktop IDs are ordered, for example "ubuntu:GNOME" or "Budgie:GNOME".
// Consult session aliases only when the primary variable is absent.
func session() string {
	for _, key := range []string{"XDG_CURRENT_DESKTOP", "XDG_SESSION_DESKTOP", "DESKTOP_SESSION"} {
		value := strings.TrimSpace(os.Getenv(key))
		if value == "" {
			continue
		}
		for token := range strings.SplitSeq(strings.ToLower(value), ":") {
			switch filepath.Base(strings.TrimSpace(token)) {
			case "kde", "plasma", "plasmawayland", "plasmax11", "plasma-x11", "plasma-wayland":
				return "kde"
			case "xfce", "xfce4", "xubuntu":
				return "xfce"
			case "lxqt", "lubuntu":
				return "lxqt"
			case "lxde", "lxde-pi":
				return "lxde"
			case "x-cinnamon", "cinnamon", "cinnamon2d", "cinnamon-wayland":
				return "cinnamon"
			case "mate":
				return "mate"
			case "gnome", "gnome-classic", "gnome-xorg", "gnome-wayland", "ubuntu", "ubuntu-xorg", "budgie", "budgie-desktop", "unity", "pantheon", "pop", "zorin":
				return "gnome"
			}
		}
		return ""
	}
	if os.Getenv("KDE_FULL_SESSION") == "true" {
		return "kde"
	}
	return ""
}

func setting(dirs []string, file, group, key string) string {
	for _, dir := range dirs {
		n := strings.Trim(ini(filepath.Join(dir, file))[group][key], `"'`)
		if validName(n) {
			return n
		}
	}
	return ""
}

const xfceFile = "xfce4/xfconf/xfce-perchannel-xml/xsettings.xml"

func xfceTheme(dirs []string) string {
	for _, dir := range dirs {
		dec := xml.NewDecoder(bytes.NewReader(read(filepath.Join(dir, xfceFile), 2<<20)))
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			el, ok := tok.(xml.StartElement)
			if !ok || el.Name.Local != "property" {
				continue
			}
			var key, value string
			for _, attr := range el.Attr {
				switch attr.Name.Local {
				case "name":
					key = attr.Value
				case "value":
					value = attr.Value
				}
			}
			if key == "IconThemeName" && validName(value) {
				return value
			}
		}
	}
	return ""
}

// GSettings understands schema defaults, dconf profiles and settings locks.
// Only query the schema belonging to the active desktop.
func gsettings(ctx context.Context, schema string) string {
	cmd := exec.CommandContext(ctx, "gsettings", "get", schema, "icon-theme")
	cmd.WaitDelay = 50 * time.Millisecond
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	v, err := dbus.ParseVariant(strings.TrimSpace(string(out)), dbus.SignatureOf(""))
	if err != nil {
		return ""
	}
	return themeString(v)
}

func themeString(v dbus.Variant) string {
	if inner, ok := v.Value().(dbus.Variant); ok {
		v = inner
	}
	if n, ok := v.Value().(string); ok && validName(n) {
		return n
	}
	return ""
}

func busTheme(ctx context.Context, desktop string) string {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" && os.Getenv("XDG_RUNTIME_DIR") == "" {
		return ""
	}
	c, err := dbus.ConnectSessionBus(dbus.WithContext(ctx))
	if err != nil {
		return ""
	}
	defer c.Close()
	var v dbus.Variant
	if desktop == "xfce" {
		obj := c.Object("org.xfce.Xfconf", "/org/xfce/Xfconf")
		if obj.CallWithContext(ctx, "org.xfce.Xfconf.GetProperty", 0, "xsettings", "/Net/IconThemeName").Store(&v) == nil {
			return themeString(v)
		}
		return ""
	}
	obj := c.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop")
	if obj.CallWithContext(ctx, "org.freedesktop.portal.Settings.Read", 0, "org.gnome.desktop.interface", "icon-theme").Store(&v) == nil {
		return themeString(v)
	}
	return ""
}

func linuxTheme() string {
	name := detectTheme(gsettings, busTheme)
	dirs := roots()
	installed := func(candidate string) bool {
		for _, root := range dirs {
			if regular(filepath.Join(root, candidate, "index.theme")) {
				return true
			}
		}
		return false
	}
	if installed(name) {
		return name
	}
	if session() == "kde" && name != "breeze" && installed("breeze") {
		return "breeze"
	}
	for _, candidate := range []string{"Adwaita", "breeze", "hicolor"} {
		if name != candidate && installed(candidate) {
			return candidate
		}
	}
	return name
}

func detectTheme(get, bus func(context.Context, string) string) string {
	config, _ := os.UserConfigDir()
	desktop := session()
	if desktop == "kde" {
		if n := kdeTheme(config); n != "" {
			return n
		}
		// Plasma's implicit default takes priority over stale GTK preferences.
		return "breeze"
	}
	dirs := configDirs(config)
	ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	defer cancel()
	switch desktop {
	case "gnome", "cinnamon", "mate":
		schema := "org." + desktop + ".desktop.interface"
		if desktop == "mate" {
			schema = "org.mate.interface"
		}
		if n := get(ctx, schema); n != "" {
			return n
		}
	case "xfce":
		if n := bus(ctx, "xfce"); n != "" {
			return n
		}
		if n := xfceTheme(dirs); n != "" {
			return n
		}
	case "lxqt":
		if n := setting(dirs, "lxqt/lxqt.conf", "General", "icon_theme"); n != "" {
			return n
		}
	case "lxde":
		if n := setting(dirs, "lxsession/LXDE/desktop.conf", "GTK", "sNet/IconThemeName"); n != "" {
			return n
		}
	}
	if ctx.Err() == nil {
		if n := bus(ctx, "portal"); n != "" {
			return n
		}
	}
	for _, dir := range dirs {
		for line := range strings.SplitSeq(string(read(filepath.Join(dir, "xsettingsd/xsettingsd.conf"), 2<<20)), "\n") {
			line = strings.TrimSpace(line)
			if i := strings.IndexAny(line, " \t"); i >= 0 && line[:i] == "Net/IconThemeName" {
				if n := strings.Trim(strings.TrimSpace(line[i:]), `"'`); validName(n) {
					return n
				}
			}
		}
		for _, file := range []string{"gtk-4.0/settings.ini", "gtk-3.0/settings.ini"} {
			if n := setting([]string{dir}, file, "Settings", "gtk-icon-theme-name"); n != "" {
				return n
			}
		}
	}
	// Compositors without their own interface schema often use gsettings
	// for GTK applications. Prefer explicit portal and file settings above.
	if desktop == "" && ctx.Err() == nil {
		if name := get(ctx, "org.gnome.desktop.interface"); name != "" {
			return name
		}
	}
	return "Adwaita"
}
