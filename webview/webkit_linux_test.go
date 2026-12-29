//go:build !android && !sdl3

package webview

import (
	"fmt"
	"image"
	"image/color"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/internal/webhost"
)

func TestCairoRows(t *testing.T) {
	dst := image.NewNRGBA(image.Rect(0, 0, 1, 2))
	copyCairo(dst, []byte{1, 2, 3, 0, 0, 0, 0, 0, 4, 5, 6, 255, 0, 0, 0, 0}, 8)
	if dst.NRGBAAt(0, 0) != (color.NRGBA{3, 2, 1, 255}) || dst.NRGBAAt(0, 1) != (color.NRGBA{6, 5, 4, 255}) {
		t.Fatal(dst.Pix)
	}
}

func BenchmarkCairoFrame(b *testing.B) {
	for _, s := range []image.Point{{900, 500}, {1920, 1080}} {
		b.Run(fmt.Sprint(s), func(b *testing.B) {
			dst := image.NewNRGBA(image.Rectangle{Max: s})
			src := make([]byte, len(dst.Pix))
			b.SetBytes(int64(len(src)))
			b.ReportAllocs()
			for b.Loop() {
				copyCairo(dst, src, dst.Stride)
			}
		})
	}
}

func TestWebKitGTK(t *testing.T) {
	if os.Getenv("GOI_TEST_WEBKIT") != "1" {
		t.Skip("requires GTK3 display and WebKitGTK 4.1")
	}
	if err := startGTK(); err != nil {
		t.Fatal(err)
	}
	start := func() *webkit {
		b := &webkit{wake: func() {}}
		post(func() {
			b.create()
			gtk.size(b.view, 320, 200)
			gtk.show(b.win)
			b.command(webhost.Command{Kind: "html", Data: `<title>start</title>
			<body style="margin:0;background:#2468ab;height:1500px" onscroll="document.title='scroll'">
			<input style="width:200px;height:60px" onclick="document.title='click'" oninput="document.title=this.value">`})
		})
		t.Cleanup(b.close)
		return b
	}
	a, b := start(), start()
	wait := func(b *webkit, title string, pixels bool) State {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			b.mu.Lock()
			s, size, c := b.state, b.back.Rect.Size(), b.back.NRGBAAt(250, 150)
			b.mu.Unlock()
			if s.Title == title && !s.Loading && (!pixels || c == (color.NRGBA{36, 104, 171, 255})) {
				return s
			}
			if time.Now().After(deadline) || s.Err != nil {
				t.Fatalf("want %q got %+v %v %v", title, s, size, c)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	wait(a, "start", true)
	wait(b, "start", true)
	post(func() {
		a.setFocus(true)
		a.mouse(gdkMotion, 0, 30, 30, 0)
		a.mouse(gdkPress, 1, 30, 30, 0)
		a.mouse(gdkRelease, 1, 30, 30, 256)
	})
	wait(a, "click", true)
	post(func() {
		a.key(goi.KeyEvent{Key: 'B', Down: true})
		a.key(goi.KeyEvent{Key: 'B'})
	})
	wait(a, "b", true)
	post(func() {
		a.key(goi.KeyEvent{Key: 'C', Down: true})
		a.key(goi.KeyEvent{Key: 'C'})
	})
	wait(a, "bc", true)
	post(func() {
		a.key(goi.KeyEvent{Key: goi.KeyBackspace, Down: true})
		a.key(goi.KeyEvent{Key: goi.KeyBackspace})
	})
	wait(a, "b", true)
	send := func(kind, data string) { post(func() { a.command(webhost.Command{Kind: kind, Data: data}) }) }
	send("eval", `document.title="evaluated"`)
	wait(a, "evaluated", true)
	started := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			started <- struct{}{}
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
			return
		}
		fmt.Fprintf(w, "<title>%s</title>", r.URL.Path)
	}))
	defer server.Close()
	send("url", server.URL+"/one")
	wait(a, "/one", false)
	send("url", server.URL+"/two")
	if s := wait(a, "/two", false); !s.CanGoBack || s.URL != server.URL+"/two" {
		t.Fatal(s)
	}
	send("back", "")
	if !wait(a, "/one", false).CanGoForward {
		t.Fatal("missing forward history")
	}
	send("forward", "")
	wait(a, "/two", false)
	send("eval", `document.title="changed"`)
	wait(a, "changed", false)
	send("reload", "")
	wait(a, "/two", false)
	send("url", server.URL+"/slow")
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("request did not start")
	}
	a.mu.Lock()
	loading := a.state.Loading
	a.mu.Unlock()
	if !loading {
		t.Fatal("missing loading state")
	}
	send("stop", "")
	wait(a, "/two", false)
	server.Close()
	send("url", server.URL+"/closed")
	for deadline := time.Now().Add(5 * time.Second); ; {
		a.mu.Lock()
		s := a.state
		a.mu.Unlock()
		if s.Err != nil && !s.Loading {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("missing connection error: %+v", s)
		}
		time.Sleep(10 * time.Millisecond)
	}
	send("html", "<title>recovered</title>")
	// Wait for the worker to accept the replacement load.
	done := make(chan struct{})
	post(func() { close(done) })
	<-done
	wait(a, "recovered", false)
	wait(b, "start", true)
}
