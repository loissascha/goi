package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type runtimeTransport func(*http.Request) (*http.Response, error)

func (fn runtimeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func TestRuntimeDownload(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	for _, token := range []string{"", "test-token"} {
		t.Setenv("GOI_APPIMAGE_TOKEN", token)
		path := filepath.Join(t.TempDir(), "runtime")
		calls := 0
		http.DefaultTransport = runtimeTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			resp := &http.Response{Header: make(http.Header), Body: http.NoBody}
			switch calls {
			case 1:
				want := ""
				if token != "" {
					want = "Bearer " + token
				}
				if r.URL.Host != "api.github.com" || r.Header.Get("Authorization") != want {
					t.Fatal("unexpected API request")
				}
				resp.StatusCode = http.StatusFound
				// Even a same-host redirect must drop Authorization.
				resp.Header.Set("Location", "/download")
			case 2:
				if r.Header.Get("Authorization") != "" {
					t.Fatal("token forwarded to download")
				}
				resp.StatusCode = http.StatusOK
				resp.Body = io.NopCloser(strings.NewReader("wrong runtime"))
			default:
				t.Fatal("unexpected request")
			}
			return resp, nil
		})
		if err := fetchAppImageRuntime(path, "amd64"); err == nil || !strings.Contains(err.Error(), "checksum mismatch") || calls != 2 {
			t.Fatalf("calls=%d, err=%v", calls, err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("published unverified runtime")
		}
	}
}
