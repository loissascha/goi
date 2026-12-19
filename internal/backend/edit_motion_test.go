package backend

import (
	"runtime"
	"testing"
)

func TestEditMotion(t *testing.T) {
	word := Control
	if runtime.GOOS == "darwin" {
		word = Alt
	}
	var got Key
	var shift bool
	in := Input{Key: func(k Key, s bool) { got, shift = k, s }}
	for from, to := range map[Key]Key{KeyLeft: KeyWordLeft, KeyRight: KeyWordRight, KeyBackspace: KeyDeleteWordLeft, KeyDelete: KeyDeleteWordRight} {
		if !in.EditMotion(from, word|Shift) || got != to || !shift {
			t.Fatal(from, got, shift)
		}
		if in.EditMotion(from, Control|Alt) || in.EditMotion(from, 0) {
			t.Fatal("unexpected chord")
		}
	}
}
