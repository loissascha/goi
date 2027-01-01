//go:build !android && !sdl3 && (goix11 || !goiwayland)

package desktop

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jezek/xgb"
	x "github.com/jezek/xgb/xproto"
)

// Use a disposable X server. This deliberately replaces the selection owner.
func TestClipboardLiveX11(t *testing.T) {
	if os.Getenv("GOI_CLIPBOARD_LIVE") != "1" || os.Getenv("DISPLAY") == "" || os.Getenv("WAYLAND_DISPLAY") != "" {
		t.Skip("requires a disposable X11 clipboard")
	}
	if _, err := exec.LookPath("xclip"); err != nil {
		t.Skip("install xclip for interop")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	text := strings.Repeat("λ canvas\n", 1<<17)
	if err := WriteText(ctx, text); err != nil {
		t.Fatal(err)
	}
	got, err := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-out").Output()
	if err != nil || string(got) != text {
		t.Fatalf("xclip read %d bytes: %v", len(got), err)
	}
	// A real selection owner that never responds to ConvertSelection.
	c, err := xgb.NewConn()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	s := x.Setup(c).DefaultScreen(c)
	win, err := x.NewWindowId(c)
	if err != nil {
		t.Fatal(err)
	}
	if err = x.CreateWindowChecked(c, s.RootDepth, win, s.Root, 0, 0, 1, 1, 0, x.WindowClassInputOutput, s.RootVisual, 0, nil).Check(); err != nil {
		t.Fatal(err)
	}
	atom, err := x.InternAtom(c, false, 9, "CLIPBOARD").Reply()
	if err != nil {
		t.Fatal(err)
	}
	if err = x.SetSelectionOwnerChecked(c, win, atom.Atom, x.TimeCurrentTime).Check(); err != nil {
		t.Fatal(err)
	}
	short, stop := context.WithTimeout(ctx, 200*time.Millisecond)
	defer stop()
	if _, err = ReadText(short); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("blocked provider: %v", err)
	}
	in := exec.CommandContext(ctx, "xclip", "-selection", "clipboard", "-in", "-quiet")
	in.Stdin = strings.NewReader(text)
	if err = in.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { in.Process.Kill(); in.Wait() }()
	for {
		owner, err := x.GetSelectionOwner(c, atom.Atom).Reply()
		if err != nil {
			t.Fatal(err)
		}
		if owner.Owner != win {
			break
		}
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		time.Sleep(10 * time.Millisecond)
	}
	back, err := ReadText(ctx)
	if err != nil || back != text {
		t.Fatalf("Goi read %d bytes: %v", len(back), err)
	}
	if err = WriteText(ctx, "replaced"); err != nil {
		t.Fatal(err)
	}
}
