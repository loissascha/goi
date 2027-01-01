package webcli

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/loissascha/goi/internal/appicon"
)

//go:embed sw.js
var worker []byte

func packagePWA(out, name, icon string, routes bool) error {
	src, err := appicon.LoadWeb(icon)
	if err != nil {
		return err
	}
	var icons []map[string]string
	files := []string{"index.html", "wasm_exec.js", "app.wasm", "app.webmanifest"}
	for _, n := range []int{192, 512} {
		filename := fmt.Sprintf("icon-%d.png", n)
		if err := appicon.Write(filepath.Join(out, filename), src, n, false); err != nil {
			return err
		}
		files = append(files, filename)
		icons = append(icons, map[string]string{"src": filename, "sizes": fmt.Sprintf("%dx%d", n, n), "type": "image/png"})
	}
	manifest, err := json.Marshal(map[string]any{"name": name, "short_name": name, "start_url": "./", "scope": "./", "display": "standalone", "theme_color": "#161920", "background_color": "#161920", "icons": icons})
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(out, "app.webmanifest"), manifest, 0644); err != nil {
		return err
	}
	h := sha256.New()
	h.Write(worker)
	for _, file := range files {
		data, err := os.ReadFile(filepath.Join(out, file))
		if err != nil {
			return err
		}
		h.Write(data)
	}
	script := bytes.Replace(worker, []byte("BUILD_VERSION"), []byte(fmt.Sprintf("%x", h.Sum(nil))), 1)
	if routes {
		script = bytes.Replace(script, []byte("const routes = false"), []byte("const routes = true"), 1)
	}
	return os.WriteFile(filepath.Join(out, "sw.js"), script, 0644)
}
