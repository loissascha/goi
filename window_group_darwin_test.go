//go:build !ios && !sdl3 && !gogpu

package goi

import (
	"os"
	"strings"
	"testing"
)

// AppKit requires the original thread, including under go test.
var cocoaMain = make(chan func())

func TestMain(m *testing.M) {
	go func() { os.Exit(m.Run()) }()
	for fn := range cocoaMain {
		fn()
	}
}

func runCocoaGroup(t *testing.T, g *WindowGroup) error {
	t.Helper()
	if os.Getenv("GOI_TEST_COCOA") != "1" {
		t.Skip("requires a logged-in macOS desktop")
	}
	result := make(chan error)
	cocoaMain <- func() { result <- g.Run() }
	return <-result
}

func TestWindowGroupCocoa(t *testing.T) {
	g := NewWindowGroup()
	var opens, requests, closes int
	var host, peer string
	o := Options{Title: "Host", Width: 320, Height: 200, OnDemand: true}
	tool := o
	tool.Title = "Tool"
	tool.Decorations = DecorationsClient
	if os.Getenv("GOI_TEST_METAL") == "1" {
		tool.Renderer = "metal"
	}
	tool.OnCloseRequest = func() bool { requests++; return requests != 1 }
	tool.OnClose = func(*Renderer) { closes++ }
	open := func() {
		opens++
		first := true
		if !g.Open("peer", tool, func(u *UI) {
			u.Button("same", "Peer")
			state := u.Window().State()
			if first {
				first = false
				if peer == state.DesktopParent || !state.ClientDecorated {
					t.Error("missing independent tool state", state)
				}
				peer = state.DesktopParent
				go g.Close("peer")
			} else if requests == 1 && closes == 0 {
				u.ConfirmClose()
			}
		}) {
			t.Error("peer rejected")
		}
	}
	g.Open("main", o, func(u *UI) {
		u.Button("same", "Main")
		host = u.Window().State().DesktopParent
		if !g.IsOpen("peer") {
			if opens == 3 {
				g.Quit()
			} else {
				open()
			}
		}
	})
	open()
	if err := runCocoaGroup(t, g); err != nil {
		t.Fatal(err)
	}
	if host == "" || host == peer || requests != 3 || closes != 3 || g.IsOpen("main") || g.IsOpen("peer") {
		t.Fatal(host, peer, requests, closes)
	}

	g = NewWindowGroup()
	o.OnCloseRequest = func() bool { return false }
	g.Open("main", o, func(*UI) {
		g.Open("failed", Options{Renderer: "invalid"}, func(*UI) { t.Error("invalid frame ran") })
	})
	if err := runCocoaGroup(t, g); err == nil || !strings.Contains(err.Error(), `window "failed"`) || g.IsOpen("main") {
		t.Fatal("peer cleanup", err)
	}
}

func TestDockWindowsCocoa(t *testing.T) {
	g := NewWindowGroup()
	d := Dock{Group: g}
	if os.Getenv("GOI_TEST_METAL") == "1" {
		d.Renderer = "metal"
	}
	d.Layout.Panes = []DockPlacement{{ID: "tool", Side: DockLeft, Floating: true}}
	var titles []string
	panes := []DockPane{{ID: "tool", Title: "Tool", Draw: func(u *UI) {
		title := u.Window().State().Title
		if len(titles) != 0 && title == titles[len(titles)-1] {
			return
		}
		titles = append(titles, title)
		switch len(titles) {
		case 1:
			u.Close()
		case 2:
			d.Layout.Panes[0].Floating = true
		case 3:
			g.Close("host")
		}
	}}}
	g.Open("host", Options{Title: "Host", OnCloseRequest: func() bool {
		d.CloseTools()
		return true
	}}, func(u *UI) { u.DockSpace("dock", &d, panes, u.AvailableHeight()) })
	if err := runCocoaGroup(t, g); err != nil {
		t.Fatal(err)
	}
	if strings.Join(titles, ",") != "Tool,Host,Tool" || !d.Layout.Panes[0].Floating {
		t.Fatal(titles, d.Layout)
	}
}
