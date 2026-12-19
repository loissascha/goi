//go:build !android && !sdl3 && !gogpu && (goix11 || !goiwayland)

package x11

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jezek/xgb"
	x "github.com/jezek/xgb/xproto"
	ui "github.com/loissascha/goi/internal/backend/linuxui"
	"github.com/loissascha/goi/internal/fileuri"
)

func TestDesktopSelection(t *testing.T) {
	xvfb(t, true)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	const limit = 64 << 20
	large := bytes.Repeat([]byte{0, 255, 1, 7, 9}, 300000)
	if _, err := Clipboard(ctx, "image/png", true, large, limit); err != nil {
		t.Fatal(err)
	}
	if _, err := Clipboard(ctx, "text/uri-list", false, nil, limit); !errors.Is(err, ErrNoFormat) {
		t.Fatal(err)
	}
	if got, err := Clipboard(ctx, "image/png", false, nil, limit); err != nil || !bytes.Equal(got, large) {
		t.Fatal(len(got), err)
	}
	if _, err := exec.LookPath("xclip"); err == nil {
		for _, mime := range []string{"TARGETS", "image/png"} {
			got, err := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-out", "-target", mime).Output()
			if err != nil || mime == "TARGETS" && !bytes.Contains(got, []byte("image/png")) || mime == "image/png" && !bytes.Equal(got, large) {
				t.Fatal(mime, len(got), err)
			}
		}
	}
	files := []byte("file:///tmp/a%20b\r\n")
	if _, err := Clipboard(ctx, "text/uri-list", true, files, limit); err != nil {
		t.Fatal(err)
	}
	if got, err := Clipboard(ctx, fileuri.GNOME, false, nil, limit); err != nil || string(got) != "copy\nfile:///tmp/a%20b" {
		t.Fatal(string(got), err)
	}
	if _, err := Clipboard(ctx, "text/uri-list", false, nil, 4); !errors.Is(err, errSelectionData) {
		t.Fatal(err)
	}
	if got, err := Clipboard(ctx, "text/uri-list", false, nil, limit); err != nil || !bytes.Equal(got, files) {
		t.Fatal(got, err)
	}
	// A new window can open while the previous clipboard owner is still
	// handling selection requests. It must not re-register XGB decoders.
	if err := Run(ui.Options{Width: 160, Height: 100}, func(f ui.Frame) (*image.RGBA, bool, error) {
		if f.Window.(*client).buffer.shared {
			t.Fatal("registered MIT-SHM with live clipboard owner")
		}
		return nil, true, nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestXClip(t *testing.T) {
	if _, err := exec.LookPath("xclip"); err != nil {
		t.Skip("requires xclip")
	}
	xvfb(t, true)
	// Force multiple INCR chunks. Include non-ASCII text across boundaries.
	text := strings.Repeat("α🚀z", 160000)
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	done := make(chan error, 1)
	var writer *exec.Cmd
	defer func() {
		cancel()
		if writer != nil {
			writer.Wait()
		}
	}()
	stage := 0
	p := image.NewRGBA(image.Rect(0, 0, 180, 100))
	err := Run(ui.Options{Width: 180, Height: 100, FrameInterval: time.Millisecond}, func(f ui.Frame) (*image.RGBA, bool, error) {
		c := f.Window.(*client)
		if ctx.Err() != nil {
			t.Fatalf("xclip timed out at stage %d", stage)
		}
		switch stage {
		case 0:
			if !f.Copy(text) {
				t.Fatal("failed to copy")
			}
			go func() {
				out, err := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-out").Output()
				if err == nil && string(out) != text {
					err = fmt.Errorf("xclip read %d of %d bytes", len(out), len(text))
				}
				done <- err
			}()
			stage++
		case 1:
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
				writer = exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-in", "-quiet", "-loops", "1")
				writer.Stdin = strings.NewReader("external:" + text)
				if err := writer.Start(); err != nil {
					t.Fatal(err)
				}
				stage++
			default:
			}
		case 2:
			if c.clipboard == "" {
				f.Paste("field")
				stage++
			}
		case 3:
			for _, e := range f.Events {
				if e.Kind == ui.Paste {
					if e.Target != "field" || e.Text != "external:"+text {
						t.Fatalf("paste target=%s size=%d", e.Target, len(e.Text))
					}
					stage++
					return nil, true, nil
				}
			}
		}
		f.Damage(image.Rectangle{})
		return p, false, nil
	})
	if err != nil || stage != 4 {
		t.Fatalf("stage %d: %v", stage, err)
	}
}

func TestXdndSource(t *testing.T) {
	xvfb(t, true)
	err := Run(ui.Options{Width: 160, Height: 100}, func(f ui.Frame) (*image.RGBA, bool, error) {
		c := f.Window.(*client)
		target, err := x.NewWindowId(c.conn)
		if err != nil {
			t.Fatal(err)
		}
		x.CreateWindow(c.conn, 0, target, c.screen.Root, 200, 0, 100, 100, 0, x.WindowClassInputOnly, 0, 0, nil)
		x.ChangeProperty(c.conn, x.PropModeReplace, target, c.atoms["XdndAware"], x.AtomAtom, 32, 1, []byte{5, 0, 0, 0})
		x.MapWindow(c.conn, target)
		c.rootX, c.rootY = 210, 10
		c.pressTime = 1
		data := []byte("file:///tmp/one%20two\r\n")
		for _, action := range []string{"reject", "accept", "cancel", "timeout", "replace"} {
			if !f.DragFiles(data) || c.source.target != target || !c.source.waiting {
				t.Fatal(action, "missing target")
			}
			status := []uint32{uint32(target), 1, 0, 0, c.atom("XdndActionCopy")}
			reply := func(kind string) {
				c.dragReply(x.ClientMessageEvent{Type: c.atoms[kind], Data: x.ClientMessageDataUnionData32New(status)})
			}
			switch action {
			case "reject", "accept":
				c.source.released = true
				c.advanceDrag()
				if c.source.dropped {
					t.Fatal("dropped before acknowledgement")
				}
				if action == "reject" {
					status[4] = 0
				}
				reply("XdndStatus")
				if action == "accept" {
					if !c.source.dropped {
						t.Fatal("accepted copy lost")
					}
					c.serve(x.SelectionRequestEvent{Selection: c.atoms["XdndSelection"], Target: c.atoms["text/uri-list"], Property: c.atoms["GOI_DROP"], Requestor: target})
					p, err := x.GetProperty(c.conn, true, target, c.atoms["GOI_DROP"], c.atoms["text/uri-list"], 0, 100).Reply()
					if err != nil || !bytes.Equal(p.Value, data) {
						t.Fatal("wrong payload", err)
					}
					reply("XdndFinished")
				}
			case "cancel":
				c.endDrag()
			case "timeout":
				c.source.deadline = time.Now()
				c.expireTransfers(time.Now())
			case "replace":
				c.event(x.SelectionClearEvent{Selection: c.atoms["XdndSelection"]})
			}
			if c.source.data != nil {
				t.Fatal(action, "retained selection")
			}
		}
		return nil, true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestXdndPeer(t *testing.T) {
	xvfb(t, true)
	var peer *xgb.Conn
	defer func() {
		if peer != nil {
			peer.Close()
			for {
				if e, err := peer.WaitForEvent(); e == nil && err == nil {
					break
				}
			}
		}
	}()
	var src x.Window
	var delivered bool
	finished := 0
	p := image.NewRGBA(image.Rect(0, 0, 180, 100))
	err := Run(ui.Options{Width: 180, Height: 100, FileDrops: true, FrameInterval: time.Millisecond}, func(f ui.Frame) (*image.RGBA, bool, error) {
		c := f.Window.(*client)
		send := func(kind string, flags, third uint32) {
			data := []uint32{uint32(src), flags, third, 0, 0}
			msg := x.ClientMessageEvent{Window: c.win, Format: 32, Type: c.atoms[kind], Data: x.ClientMessageDataUnionData32New(data)}
			x.SendEvent(peer, false, c.win, 0, string(msg.Bytes()))
		}
		enter := func() {
			send("XdndEnter", 5<<24|1, 0)
			send("XdndPosition", 0, 0)
		}
		if peer == nil {
			var err error
			peer, err = xgb.NewConn()
			if err != nil {
				t.Fatal(err)
			}
			src, err = x.NewWindowId(peer)
			if err != nil {
				t.Fatal(err)
			}
			x.CreateWindow(peer, 0, src, c.screen.Root, 0, 0, 1, 1, 0, x.WindowClassInputOnly, 0, 0, nil)
			data := make([]byte, 4)
			xgb.Put32(data, c.atom("text/uri-list"))
			x.ChangeProperty(peer, x.PropModeReplace, src, c.atoms["XdndTypeList"], x.AtomAtom, 32, 1, data)
			x.SetSelectionOwner(peer, src, c.atoms["XdndSelection"], 0)
			enter()
		}
		for _, e := range f.Events {
			if e.Kind == ui.Drop {
				if delivered || !slices.Equal(fileuri.List(e.Text), []string{"/tmp/a b", "/tmp/é"}) {
					t.Fatalf("bad drop: %q", e.Text)
				}
				delivered = true
			}
		}
		event, err := peer.PollForEvent()
		if err != nil {
			t.Fatal(err)
		}
		switch e := event.(type) {
		case x.ClientMessageEvent:
			switch e.Type {
			case c.atoms["XdndStatus"]:
				if e.Data.Data32[1]&1 == 0 {
					t.Fatal("URI list rejected")
				}
				send("XdndDrop", 0, 0)
			case c.atoms["XdndFinished"]:
				if (e.Data.Data32[1]&1 != 0) != (finished == 0) {
					t.Fatalf("unexpected result: %v", e.Data.Data32)
				}
				finished++
				if finished == 1 {
					enter()
				}
			}
		case x.SelectionRequestEvent:
			data := "file://remote/tmp/ignored\r\n"
			if finished == 0 {
				data += "file:///tmp/a%20b\r\nfile:///tmp/%C3%A9\r\n"
			}
			x.ChangeProperty(peer, x.PropModeReplace, e.Requestor, e.Property, e.Target, 8, uint32(len(data)), []byte(data))
			reply := x.SelectionNotifyEvent{Requestor: e.Requestor, Selection: e.Selection, Property: e.Property, Target: e.Target, Time: e.Time}
			x.SendEvent(peer, false, e.Requestor, 0, string(reply.Bytes()))
		}
		f.Damage(image.Rectangle{})
		return p, finished == 2 && delivered, nil
	})
	if err != nil || !delivered || finished != 2 {
		t.Fatalf("delivered=%v finished=%d: %v", delivered, finished, err)
	}
}
