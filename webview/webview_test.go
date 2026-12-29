package webview

import (
	"errors"
	"testing"
)

func TestNavigation(t *testing.T) {
	v := New()
	v.LoadHTML("<p>你好\x00</p>")
	for _, bad := range []string{"", "/a", "//example.com", "data:text/html,test", "javascript:alert(1)", "file:///tmp/test.html", "https://", "http://:80"} {
		if v.Navigate(bad) == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if len(v.pending) != 1 || v.pending[0].Data != "<p>你好�</p>" {
		t.Fatal("invalid address replaced local HTML")
	}
	v.Eval("previousDocument()")
	if err := v.Navigate("https://example.com/a?q=b#c"); err != nil {
		t.Fatal(err)
	}
	v.Stop()
	if !v.State().Loading || len(v.pending) != 2 || v.pending[0].Kind != "url" || v.pending[1].Kind != "stop" {
		t.Fatal("navigation must discard stale scripts")
	}
	v.Close()
	v.LoadHTML("late")
	v.Reload()
	if !errors.Is(v.Navigate("https://example.com"), ErrClosed) || v.State().Err != ErrClosed || len(v.pending) > 0 {
		t.Fatal("closed view reopened")
	}
}
