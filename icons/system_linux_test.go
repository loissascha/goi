//go:build !android

package icons

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/loissascha/goi"
)

func TestKDEIconTheme(t *testing.T) {
	dir := t.TempDir()
	defaults := filepath.Join(dir, "kdedefaults")
	system := filepath.Join(dir, "xdg")
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	for _, name := range []string{"WhiteSur-dark", "Personal"} {
		write(t, filepath.Join(dir, "icons", name, "index.theme"), "[Icon Theme]\n")
	}
	t.Setenv("XDG_CONFIG_DIRS", defaults+":"+system)
	write(t, filepath.Join(dir, "kdeglobals"), "[KDE]\nLookAndFeelPackage=example\n")
	write(t, filepath.Join(system, "kdeglobals"), "[Icons]\nTheme=Distribution\n")
	write(t, filepath.Join(defaults, "kdeglobals"), "[Icons]\nTheme=WhiteSur-dark\n")
	set := System()
	if got := set.current.Load().disk.name; got != "WhiteSur-dark" {
		t.Fatal(got)
	}
	write(t, filepath.Join(dir, "kdeglobals"), "[Icons]\nTheme=Personal\n")
	set.Reload()
	if got := set.current.Load().disk.name; got != "Personal" {
		t.Fatal(got)
	}
}

func BenchmarkDesktopTheme(b *testing.B) {
	if os.Getenv("GOI_BENCH_ICONS") == "" {
		b.Skip("requires a local desktop session")
	}
	for b.Loop() {
		linuxTheme()
	}
}

func TestDesktopSources(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_CONFIG_DIRS", filepath.Join(dir, "xdg"))
	t.Setenv("DESKTOP_SESSION", "plasma")
	write(t, filepath.Join(dir, "kdeglobals"), "[Icons]\nTheme=Plasma")
	write(t, filepath.Join(dir, "gtk-3.0/settings.ini"), "[Settings]\ngtk-icon-theme-name=GTK")
	write(t, filepath.Join(dir, "lxqt/lxqt.conf"), "[General]\nicon_theme=LXQt")
	write(t, filepath.Join(dir, "lxsession/LXDE/desktop.conf"), "[GTK]\nsNet/IconThemeName=LXDE")
	write(t, filepath.Join(dir, xfceFile), `<channel><property name="Net"><property name="IconThemeName" type="string" value="Saved"/></property></channel>`)
	for _, tt := range []struct{ id, want string }{
		{"KDE", "Plasma"}, {"", "Plasma"}, {"ubuntu:GNOME", "org.gnome.desktop.interface"},
		{"X-Cinnamon:GNOME", "org.cinnamon.desktop.interface"}, {"MATE", "org.mate.interface"},
		{"XFCE", "xfce"}, {"LXQt", "LXQt"}, {"LXDE", "LXDE"}, {"Hyprland", "portal"}, {"notkde", "portal"},
	} {
		t.Setenv("XDG_CURRENT_DESKTOP", tt.id)
		t.Setenv("XDG_SESSION_DESKTOP", "")
		source := func(_ context.Context, key string) string { return key }
		if got := detectTheme(source, source); got != tt.want {
			t.Errorf("%s: got %q want %q", tt.id, got, tt.want)
		}
	}
	offline := func(context.Context, string) string { return "" }
	t.Setenv("XDG_CURRENT_DESKTOP", "xfce")
	if got := detectTheme(offline, offline); got != "Saved" {
		t.Fatal(got)
	}
	t.Setenv("XDG_CURRENT_DESKTOP", "sway")
	if got := detectTheme(offline, offline); got != "GTK" {
		t.Fatal(got)
	}
	write(t, filepath.Join(dir, "xsettingsd/xsettingsd.conf"), "Net/IconThemeName\t\"Custom Icons\"")
	if got := detectTheme(offline, offline); got != "Custom Icons" {
		t.Fatal(got)
	}
}

func TestMissingDesktopTheme(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	write(t, filepath.Join(dir, "kdeglobals"), "[Icons]\nTheme=MissingThemeForTest")
	write(t, filepath.Join(dir, "icons/breeze/index.theme"), "[Icon Theme]\n")
	if got := linuxTheme(); got != "breeze" {
		t.Fatal(got)
	}
	write(t, filepath.Join(dir, "goi/appearance.toml"), `theme="Ocean"`)
	path := filepath.Join(dir, "goi/themes/Ocean.toml")
	write(t, path, `icons="MissingThemeForTest"`)
	set := Global()
	if set.Name() != "system" {
		t.Fatal("missing recommendation", set.Name())
	}
	write(t, path, `icons="breeze"`)
	set.Reload()
	if set.Name() != "breeze" {
		t.Fatal("available recommendation", set.Name())
	}
	write(t, filepath.Join(dir, "goi/appearance.toml"), "theme=\"Ocean\"\nicons=\"lucide\"")
	set.Reload()
	if set.Name() != "lucide" {
		t.Fatal("user override", set.Name())
	}
}

func TestDesktopWatch(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("XDG_CONFIG_DIRS", dir)
	for _, name := range []string{"First", "Second"} {
		write(t, filepath.Join(dir, "icons", name, "index.theme"), "[Icon Theme]\n")
	}
	path := filepath.Join(dir, "kdeglobals")
	write(t, path, "[Icons]\nTheme=First")
	set := System()
	stop := set.Watch(goi.Waker{})
	defer stop()
	write(t, filepath.Join(dir, "goi/appearance.toml"), `icons="lucide"`)
	explicit := Global()
	defer explicit.Watch(goi.Waker{})()
	write(t, path+".new", "[Icons]\nTheme=Second")
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for set.current.Load().disk.name != "Second" {
		if time.Now().After(deadline) {
			t.Fatal("did not follow desktop change")
		}
		time.Sleep(time.Millisecond)
	}
	if explicit.Name() != "lucide" {
		t.Fatal(explicit.Name())
	}
}

func TestWatchAfterStartup(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_CONFIG_DIRS", dir)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	changes := make(chan struct{}, 2)
	go watchLinux(ctx, func() { changes <- struct{}{} })
	wait := func() {
		select {
		case <-changes:
		case <-time.After(2 * time.Second):
			t.Fatal("missing change notification")
		}
	}
	wait()
	write(t, filepath.Join(dir, "kdeglobals.new"), "[Icons]\nTheme=Later")
	if err := os.Rename(filepath.Join(dir, "kdeglobals.new"), filepath.Join(dir, "kdeglobals")); err != nil {
		t.Fatal(err)
	}
	wait()
}
