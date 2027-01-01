//go:build !sdl3 && !android

package titlebar

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func BenchmarkFollowingButtons(b *testing.B) {
	b.Setenv("XDG_CONFIG_HOME", b.TempDir())
	b.Setenv("XDG_CURRENT_DESKTOP", "sway")
	bar := Bar{style: Style{Height: 40, Padding: 8, ButtonWidth: 32, ButtonHeight: 28, ButtonGap: 4}}
	stop := bar.FollowButtons(func() {})
	defer stop()
	bar.Layout(640, 40, true, false)
	for b.Loop() {
		bar.Layout(640, 40, true, false)
	}
}

func TestFollowButtons(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("XDG_CURRENT_DESKTOP", "sway")
	dir := filepath.Join(root, "goi")
	path := filepath.Join(dir, "appearance.toml")
	write := func(value string) {
		t.Helper()
		if err := os.WriteFile(path+".tmp", []byte(`window_buttons="`+value+`"`), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".tmp", path); err != nil {
			t.Fatal(err)
		}
	}
	b := Bar{style: Style{Padding: 8, ButtonWidth: 32, ButtonHeight: 28, ButtonGap: 4}}
	wake := make(chan struct{}, 1)
	stop := b.FollowButtons(func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	})
	defer stop()
	b.Layout(400, 0, true, false)
	if len(b.style.Right) != 0 {
		t.Fatal("loaded for server decorations")
	}
	b.Layout(400, 40, true, false)
	check := func(left, right Button) {
		t.Helper()
		if b.buttonAt(24, 20) != left || b.buttonAt(376, 20) != right {
			t.Fatal(b.Buttons, b.Content)
		}
	}
	check(0, CloseButton)
	await := func() {
		t.Helper()
		select {
		case <-wake:
		case <-time.After(3 * time.Second):
			t.Fatal("missing change")
		}
		b.Layout(400, 40, true, false)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write("left")
	await()
	check(CloseButton, 0)
	if b.buttonAt(60, 20) != MaximizeButton || b.buttonAt(96, 20) != MinimizeButton {
		t.Fatal("left controls should mirror the right controls")
	}
	b.Pressed = CloseButton
	write("maximize:close")
	await()
	check(MaximizeButton, CloseButton)
	if b.Pressed != 0 {
		t.Fatal("retained button capture")
	}
	b.Layout(400, 40, false, false)
	check(0, CloseButton)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	await()
	check(0, CloseButton)
	if b.Count != 3 {
		t.Fatal("did not return to right-hand defaults")
	}
}
