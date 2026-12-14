package fileuri

import (
	"slices"
	"testing"
)

func TestLocalDrop(t *testing.T) {
	raw := "# comment\r\nfile:///tmp/a%20b%23c\r\nfile://localhost/tmp/caf%C3%A9+1\n" +
		"file://remote/data\nfile:///bad%00path\nhttps://example.com/\nfile:relative\nfile:///bad%XX\n"
	if got := List(raw); !slices.Equal(got, []string{"/tmp/a b#c", "/tmp/café+1"}) {
		t.Fatalf("got %q", got)
	}
}
