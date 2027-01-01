//go:build !android

package theme

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/loissascha/goi"
)

func TestWatchGlobal(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir, _ := Dir()
	updates := make(chan string, 16)
	stop, err := WatchGlobal(func(th *goi.Theme, err error) {
		switch {
		case err != nil:
			updates <- "error"
		case th == nil:
			updates <- "default"
		default:
			updates <- goi.Hex(th.Accent)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	await := func(want string) {
		t.Helper()
		select {
		case got := <-updates:
			if got != want {
				t.Fatalf("%s, want %s", got, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("missing", want)
		}
	}
	await("default")
	path, _ := Path("Test")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path, text string) {
		if err := os.WriteFile(path+".tmp", []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".tmp", path); err != nil {
			t.Fatal(err)
		}
	}
	config := filepath.Join(dir, "appearance.toml")
	write(config, `theme="Test"`)
	await("error")
	write(path, "[colors]\naccent=\"#abcdef\"")
	await("#ABCDEF")
	write(path, "[colors]\naccent=\"#ff00ff\"")
	await("#FF00FF")
	if err := os.Remove(config); err != nil {
		t.Fatal(err)
	}
	await("default")
	stop()
}
