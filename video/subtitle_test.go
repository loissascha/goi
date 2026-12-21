//go:build !js

package video

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const sample = "WEBVTT\n\n00:00.000 --> 00:01.000\nHello"

func TestSubtitleSources(t *testing.T) {
	path := filepath.Join(t.TempDir(), "example.vtt")
	if err := os.WriteFile(path, []byte(sample), 0600); err != nil {
		t.Fatal(err)
	}
	track, err := loadSubtitle(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := track.At(0); got != "Hello" {
		t.Fatal(got)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") != "sample+token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte(sample))
	}))
	defer srv.Close()
	if _, err := loadSubtitle(context.Background(), srv.URL+"?token=sample%2Btoken"); err != nil {
		t.Fatal(err)
	}
	p := &Player{id: 1, state: State{Playing: true}}
	defer p.Close()
	if err := p.AddSubtitle(Subtitle{ID: "test", Source: srv.URL + "?token=secret"}); err != nil {
		t.Fatal(err)
	}
	if err := p.SelectSubtitle("test"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for p.State().SubtitleLoading && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	s := p.State()
	if s.SubtitleErr == nil || !strings.Contains(s.SubtitleErr.Error(), "401") || strings.Contains(s.SubtitleErr.Error(), "secret") || s.Err != nil || !s.Playing {
		t.Fatal(s)
	}
}

func TestSwitchCancelsSubtitle(t *testing.T) {
	started, stopped := make(chan struct{}), make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(stopped)
	}))
	defer srv.Close()
	p := &Player{id: 1}
	defer p.Close()
	for _, track := range []Subtitle{{ID: "remote", Source: srv.URL}, {ID: "local", Data: []byte(sample)}} {
		if err := p.AddSubtitle(track); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.AddSubtitle(Subtitle{ID: "local", Source: srv.URL}); err == nil {
		t.Fatal("duplicate ID")
	}
	if err := p.SelectSubtitle("remote"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("request did not start")
	}
	if err := p.SelectSubtitle("local"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("request not canceled")
	}
	if err := p.SelectSubtitle("missing"); err == nil || p.State().SubtitleID != "local" {
		t.Fatal(p.State())
	}
	if err := p.SelectSubtitle(""); err != nil || p.State().SubtitleID != "" || p.State().SubtitleLoading {
		t.Fatal(p.State())
	}
	p.Close()
	if !errors.Is(p.SelectSubtitle("local"), os.ErrClosed) {
		t.Fatal("closed player accepted selection")
	}
}
