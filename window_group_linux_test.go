//go:build !android && !sdl3 && !gogpu && (goix11 || !goiwayland)

package goi

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestWindowGroupX11(t *testing.T) {
	if _, err := exec.LookPath("Xvfb"); err != nil {
		t.Skip("requires Xvfb")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "Xvfb", "-displayfd", "1", "-screen", "0", "1024x768x24", "-nolisten", "tcp", "-noreset")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); cmd.Wait() }()
	n, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DISPLAY", ":"+strings.TrimSpace(n))
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("XAUTHORITY", os.DevNull)
	g := NewWindowGroup()
	// Deliberately share unsynchronized application state under -race.
	var draws, opens, closes, requests int
	o := Options{Width: 250, Height: 160, OnDemand: true, Renderer: "software"}
	if os.Getenv("GOI_GLES_LIVE") == "1" {
		o.Renderer = "gles"
	}
	peer := o
	peer.OnCloseRequest = func() bool { requests++; return requests != 1 }
	peer.OnClose = func(*Renderer) { closes++ }
	openPeer := func() {
		opens++
		first := true
		if !g.Open("peer", peer, func(u *UI) {
			u.Button("same", "Peer")
			draws++
			if first {
				first = false
				g.Close("peer")
			} else if requests == 1 && closes == 0 {
				u.ConfirmClose()
			}
		}) {
			t.Error("peer rejected")
		}
	}
	g.Open("main", o, func(u *UI) {
		draws++
		u.Button("same", "Main")
		if !g.IsOpen("peer") {
			if opens == 3 {
				g.Quit()
			} else {
				openPeer()
			}
		}
	})
	openPeer()
	if err := g.Run(); err != nil {
		t.Fatal(err)
	}
	if requests != 3 || closes != 3 || draws < 6 || g.IsOpen("main") || g.IsOpen("peer") {
		t.Fatal(requests, closes, draws)
	}

	// A late startup error must wake even a vetoing, on-demand peer.
	g = NewWindowGroup()
	o.OnCloseRequest = func() bool { return false }
	g.Open("main", o, func(*UI) {
		g.Open("failed", Options{Title: "\x00"}, func(*UI) { t.Error("invalid frame ran") })
	})
	if err := g.Run(); err == nil || !strings.Contains(err.Error(), `window "failed"`) || g.IsOpen("main") {
		t.Fatal("peer cleanup", err)
	}
}
