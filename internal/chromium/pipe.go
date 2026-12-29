//go:build (linux || darwin) && !android && !ios && !sdl3

// Package chromium drives a private headless Chromium process for Linux.
// The pipe transport is also testable on macOS without a display server.
package chromium

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/loissascha/goi/internal/webhost"
)

type Params map[string]any
type Call struct {
	Method string
	Params Params
}

type Browser struct {
	mu                sync.Mutex
	state             webhost.State
	frame             image.Image
	queue             []Call
	ready, stop, done chan struct{}
	wake              func()
	writer            *os.File
}

func Start(wake func()) (*Browser, error) {
	path := os.Getenv("GOI_CHROMIUM")
	if path == "" {
		for _, name := range []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "brave-browser"} {
			if p, err := exec.LookPath(name); err == nil {
				path = p
				break
			}
		}
	}
	if path == "" {
		return nil, errors.New("webview: install Chromium or set GOI_CHROMIUM")
	}
	profile, err := os.MkdirTemp("", "goi-webview-*")
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(profile)
		}
	}()
	in, writer, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer in.Close()
	reader, out, err := os.Pipe()
	if err != nil {
		writer.Close()
		return nil, err
	}
	defer out.Close()
	// No network debugging port, shared profile, or sandbox exceptions.
	cmd := exec.Command(path, "--headless", "--remote-debugging-pipe", "--no-first-run",
		"--no-default-browser-check", "--disable-background-networking", "--disable-extensions",
		"--user-data-dir="+profile, "about:blank")
	cmd.ExtraFiles = []*os.File{in, out}
	if err = cmd.Start(); err != nil {
		reader.Close()
		writer.Close()
		return nil, err
	}
	b := &Browser{ready: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{}), wake: wake}
	b.state.Loading = true
	b.writer = writer
	go func() {
		defer close(b.done)
		defer os.RemoveAll(profile)
		defer writer.Close()
		defer reader.Close()
		exit := make(chan error, 1)
		go func() { exit <- cmd.Wait() }()
		err := b.run(reader, writer)
		writer.Close()
		select {
		case <-exit:
		case <-time.After(2 * time.Second):
			cmd.Process.Kill()
			<-exit
		}
		if err != nil {
			b.mu.Lock()
			b.state = webhost.State{Err: fmt.Errorf("webview: Chromium: %w", err)}
			b.mu.Unlock()
			wake()
		}
	}()
	return b, nil
}

func (b *Browser) Close() {
	close(b.stop)
	b.writer.Close()
	<-b.done
}

func (b *Browser) Submit(calls ...Call) {
	if len(calls) == 0 {
		return
	}
	b.mu.Lock()
	select {
	case <-b.done:
	default:
		b.queue = append(b.queue, calls...)
	}
	b.mu.Unlock()
	select {
	case b.ready <- struct{}{}:
	default:
	}
}

func (b *Browser) Snapshot() (webhost.State, image.Image) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state, b.frame
}

type entry struct {
	ID         int
	Title, URL string
}
type packet struct {
	ID     int
	Method string
	Error  *struct{ Message string }
	Result struct {
		TargetID, SessionID, ErrorText string
		CurrentIndex                   int
		Entries                        []entry
		Result                         struct{ Value json.RawMessage }
	}
	Params struct {
		FrameID    string
		SessionID  int
		Data       string
		TargetInfo struct{ TargetID, URL, Title string }
	}
}

// Chromium's debugging pipe carries NUL-delimited JSON on fds 3 and 4.
func readPackets(r *os.File, packets chan<- packet, stop <-chan struct{}) {
	defer close(packets)
	reader := bufio.NewReader(r)
	for {
		raw, err := reader.ReadBytes(0)
		if err != nil {
			return
		}
		var p packet
		if json.Unmarshal(raw[:len(raw)-1], &p) != nil {
			continue
		}
		select {
		case packets <- p:
		case <-stop:
			return
		}
	}
}

func (b *Browser) run(reader, writer *os.File) error {
	packets := make(chan packet, 4)
	stop := make(chan struct{})
	defer close(stop)
	go readPackets(reader, packets, stop)
	var target, session string
	var sequence int
	var writeErr error
	send := func(method string, params Params) int {
		sequence++
		data := Params{"id": sequence, "method": method}
		if params != nil {
			data["params"] = params
		}
		if session != "" {
			data["sessionId"] = session
		}
		buf, err := json.Marshal(data)
		if err == nil {
			_, err = writer.Write(append(buf, 0))
		}
		if err != nil {
			writeErr = err
		}
		return sequence
	}
	send("Browser.setDownloadBehavior", Params{"behavior": "deny"})
	send("Target.setDiscoverTargets", Params{"discover": true})
	create := send("Target.createTarget", Params{"url": "about:blank"})
	attach, history, nav, title := -1, -1, -1, -1
	refresh := time.NewTicker(400 * time.Millisecond)
	defer refresh.Stop()
	var entries []entry
	var index int
	var ready <-chan struct{}
	var timeout <-chan time.Time = time.After(15 * time.Second)
	for writeErr == nil {
		select {
		case <-timeout:
			return errors.New("startup timed out")
		case <-b.stop:
			return nil
		case <-refresh.C:
			// Some Chromium builds only send targetInfoChanged on navigation.
			if session != "" && title < 0 {
				title = send("Runtime.evaluate", Params{"expression": "document.title", "returnByValue": true})
			}
		case <-ready:
			b.mu.Lock()
			q := b.queue
			b.queue = nil
			b.mu.Unlock()
			for _, cmd := range q {
				switch cmd.Method {
				case "back", "forward":
					i := index - 1
					if cmd.Method == "forward" {
						i = index + 1
					}
					if i >= 0 && i < len(entries) {
						send("Page.navigateToHistoryEntry", Params{"entryId": entries[i].ID})
					}
				case "Page.navigate":
					b.mu.Lock()
					b.state.Loading, b.state.Err = true, nil
					b.mu.Unlock()
					nav = send(cmd.Method, cmd.Params)
				default:
					send(cmd.Method, cmd.Params)
				}
			}
		case p, ok := <-packets:
			if !ok {
				return errors.New("browser exited or debugging pipe closed")
			}
			if p.Error != nil && (p.ID == create || p.ID == attach || p.ID == nav) {
				return errors.New(p.Error.Message)
			}
			switch p.ID {
			case create:
				target = p.Result.TargetID
				attach = send("Target.attachToTarget", Params{"targetId": target, "flatten": true})
			case attach:
				session = p.Result.SessionID
				timeout = nil
				send("Page.enable", nil)
				send("Page.startScreencast", Params{"format": "jpeg", "quality": 90})
				ready = b.ready
			case history:
				index, entries = p.Result.CurrentIndex, p.Result.Entries
				b.mu.Lock()
				b.state.CanGoBack, b.state.CanGoForward = index > 0, index+1 < len(entries)
				if index >= 0 && index < len(entries) {
					b.state.Title = entries[index].Title
				}
				b.mu.Unlock()
				b.wake()
			case title:
				title = -1
				var value string
				if json.Unmarshal(p.Result.Result.Value, &value) == nil {
					b.mu.Lock()
					changed := value != b.state.Title
					b.state.Title = value
					b.mu.Unlock()
					if changed {
						b.wake()
					}
				}
			case nav:
				if p.Result.ErrorText != "" {
					b.mu.Lock()
					b.state.Err = errors.New(p.Result.ErrorText)
					b.state.Loading = false
					b.mu.Unlock()
					b.wake()
				}
			}
			switch p.Method {
			case "Page.screencastFrame":
				raw, err := base64.StdEncoding.DecodeString(p.Params.Data)
				if err != nil {
					return err
				}
				img, err := jpeg.Decode(bytes.NewReader(raw))
				if err != nil {
					return err
				}
				send("Page.screencastFrameAck", Params{"sessionId": p.Params.SessionID})
				b.mu.Lock()
				b.frame = img
				b.mu.Unlock()
				b.wake()
			case "Page.frameStartedLoading", "Page.frameStoppedLoading":
				if p.Params.FrameID != target {
					continue
				}
				loading := p.Method == "Page.frameStartedLoading"
				if !loading {
					history = send("Page.getNavigationHistory", nil)
				}
				b.mu.Lock()
				b.state.Loading = loading
				b.mu.Unlock()
				b.wake()
			case "Target.targetInfoChanged":
				t := p.Params.TargetInfo
				if target == "" || t.TargetID != target {
					continue
				}
				if strings.HasPrefix(t.URL, "data:") {
					t.URL = "about:blank"
				}
				if strings.HasPrefix(t.Title, "data:") {
					t.Title = ""
				}
				b.mu.Lock()
				b.state.Title, b.state.URL = t.Title, t.URL
				b.mu.Unlock()
				b.wake()
			}
		}
	}
	return writeErr
}
