//go:build !android

package appearance

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDesktopButtons(t *testing.T) {
	root := t.TempDir()
	noQuery := func(string, ...string) string { t.Fatal("unexpected subprocess"); return "" }
	check := func(l Layout, left, right []Button) {
		t.Helper()
		if !slices.Equal(l.Left, left) || !slices.Equal(l.Right, right) {
			t.Fatal(l)
		}
	}
	for desktop, schema := range map[string]string{"ubuntu:GNOME": "org.gnome.desktop.wm.preferences", "X-Cinnamon": "org.cinnamon.desktop.wm.preferences", "MATE": "org.mate.Marco.general"} {
		l := detect(root, desktop, func(program string, args ...string) string {
			if program != "gsettings" || !slices.Equal(args, []string{"get", schema, "button-layout"}) {
				t.Fatal(program, args)
			}
			return "appmenu,close:spacer,minimize,maximize"
		})
		check(l, []Button{Close}, []Button{Minimize, Maximize})
	}
	check(detect(root, "XFCE", func(string, ...string) string { return "OC|HM" }), []Button{Close}, []Button{Minimize, Maximize})
	write := func(file, data string) {
		path := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("kwinrc", "[org.kde.kdecoration2]\nButtonsOnLeft=MXIA\nButtonsOnRight=\n[Other]\nButtonsOnRight=X")
	check(detect(root, "KDE", noQuery), []Button{Close, Minimize, Maximize}, nil)
	write("gtk-3.0/settings.ini", "[Settings]\ngtk-decoration-layout=menu:close\n")
	check(detect(root, "sway", noQuery), nil, []Button{Close})
	write("gtk-4.0/settings.ini", "[Settings]\ngtk-decoration-layout=close:\n")
	check(detect(root, "GNOME", func(string, ...string) string { return "" }), []Button{Close}, nil)
}

func BenchmarkWindowButtons(b *testing.B) {
	root := b.TempDir()
	b.Setenv("XDG_CONFIG_HOME", root)
	b.Setenv("XDG_CURRENT_DESKTOP", "sway")
	dir, _ := Dir()
	if err := os.Mkdir(dir, 0700); err != nil {
		b.Fatal(err)
	}
	path := filepath.Join(dir, "appearance.toml")
	for _, name := range []string{"missing", "left", "close:minimize,maximize"} {
		b.Run(name, func(b *testing.B) {
			if name != "missing" {
				if err := os.WriteFile(path, []byte(`window_buttons="`+name+`"`), 0600); err != nil {
					b.Fatal(err)
				}
			}
			for b.Loop() {
				if _, err := WindowButtons(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
