package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// Pinned AppImage/type2-runtime release assets. A replaced continuous release
// must fail closed rather than silently switching executable code.
var runtimes = map[string]struct{ asset, digest string }{
	"amd64": {"657374641", "617aa77314d57c8b8e4fae9c3f0b35af7b30d5529cb69e98f64f92510ed98a46"},
	"arm64": {"657373827", "9a72a744d221576c9347ec074243acc5c3c7568896b12714e0e82e9f0bf47900"},
}

func fetchAppImageRuntime(path, arch string) error {
	pin := runtimes[arch]
	req, err := http.NewRequest("GET", "https://api.github.com/repos/AppImage/type2-runtime/releases/assets/"+pin.asset, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/octet-stream")
	// Hosted runners share the anonymous GitHub API quota. Only use an
	// explicitly supplied token, and never forward it to the asset CDN.
	if token := os.Getenv("GOI_APPIMAGE_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := http.Client{Timeout: 45 * time.Second}
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		next.Header.Del("Authorization")
		if len(via) >= 10 {
			return http.ErrUseLastResponse
		}
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("runtime download failed; provide GOI_APPIMAGE_RUNTIME for an offline build")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("runtime download: HTTP %d; provide GOI_APPIMAGE_RUNTIME instead", resp.StatusCode)
	}
	return output(path, 0644, func(f *os.File) error {
		sum := sha256.New()
		if _, err := io.Copy(io.MultiWriter(sum, f), io.LimitReader(resp.Body, 8<<20)); err != nil {
			return err
		}
		if fmt.Sprintf("%x", sum.Sum(nil)) != pin.digest {
			return fmt.Errorf("AppImage runtime checksum mismatch")
		}
		return nil
	})
}
