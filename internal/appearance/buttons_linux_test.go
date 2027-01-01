//go:build !android

package appearance

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestIgnoreDesktopButtons(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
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
	write("gtk-4.0/settings.ini", "[Settings]\ngtk-decoration-layout=close,maximize,minimize:icon\n")
	for _, desktop := range []string{"Goi", "KDE"} {
		t.Setenv("XDG_CURRENT_DESKTOP", desktop)
		l, err := WindowButtons()
		if err != nil || len(l.Left) != 0 || !slices.Equal(l.Right, []Button{Minimize, Maximize, Close}) {
			t.Fatal(desktop, l, err)
		}
	}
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
