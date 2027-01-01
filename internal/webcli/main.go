// Command goi-web builds a Go main package into a static browser application.
package webcli

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

//go:embed index.html
var index []byte

func Main() {
	out := flag.String("o", "dist/web", "output directory")
	serve := flag.Bool("serve", false, "serve the built files at http://127.0.0.1:8080")
	routes := flag.String("routes", "", "mount path for clean URLs, e.g. / or /app/ (also enables HTML navigation fallback)")
	pwa := flag.Bool("pwa", false, "include an installable manifest and offline worker")
	name := flag.String("name", "Goi", "installed application name")
	icon := flag.String("icon", "", "square PNG for installed application icons")
	renderer := flag.String("renderer", "", "webgl2 with automatic fallback (default), or software to force Canvas 2D")
	flag.Parse()
	pkg := "."
	if flag.NArg() == 1 {
		pkg = flag.Arg(0)
	} else if flag.NArg() != 0 {
		log.Fatal("usage: goi-web [-o directory] [-serve] [main-package]")
	}
	if *renderer != "" && *renderer != "software" && *renderer != "webgl2" {
		log.Fatal("expected software or webgl2")
	}
	page := bytes.Replace(index, []byte(`data-renderer=""`), []byte(`data-renderer="`+*renderer+`"`), 1)
	base := "/"
	if *routes != "" {
		base = *routes
		if !regexp.MustCompile(`^/([a-zA-Z0-9._~-]+/)*$`).MatchString(base) || path.Clean(base+"/index.html") != base+"index.html" {
			log.Fatal("-routes requires an absolute directory path such as / or /app/")
		}
		page = bytes.Replace(page, []byte("<head>"), []byte(`<head><base href="`+base+`">`), 1)
	}
	if *pwa {
		page = bytes.Replace(page, []byte("<!-- manifest -->"), []byte(`<link rel="manifest" href="app.webmanifest"><link rel="apple-touch-icon" href="icon-192.png"><meta name="theme-color" content="#161920">`), 1)
	}
	if err := build(pkg, *out, page); err != nil {
		log.Fatal(err)
	}
	files := []string{"index.html", "wasm_exec.js", "app.wasm"}
	if *pwa {
		if err := packagePWA(*out, *name, *icon, *routes != ""); err != nil {
			log.Fatal(err)
		}
		files = append(files, "app.webmanifest", "icon-192.png", "icon-512.png", "sw.js")
	}
	fmt.Println("Built", filepath.Join(*out, "index.html"))
	if *serve {
		mux := http.NewServeMux()
		for _, name := range files {
			path := base + name
			if name == "index.html" {
				path = base + "{$}"
			}
			mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "no-store")
				if name == "app.wasm" {
					w.Header().Set("Content-Type", "application/wasm")
					w.Header().Set("Vary", "Accept-Encoding")
					if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
						w.Header().Set("Content-Encoding", "gzip")
						http.ServeFile(w, r, filepath.Join(*out, "app.wasm.gz"))
						return
					}
				}
				http.ServeFile(w, r, filepath.Join(*out, name))
			})
		}
		if *routes != "" {
			mux.HandleFunc("GET "+base, func(w http.ResponseWriter, r *http.Request) {
				if !strings.Contains(r.Header.Get("Accept"), "text/html") {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Cache-Control", "no-store")
				http.ServeFile(w, r, filepath.Join(*out, "index.html"))
			})
		}
		fmt.Println("Serving http://127.0.0.1:8080" + base)
		log.Fatal(http.ListenAndServe("127.0.0.1:8080", mux))
	}
}

func build(pkg, out string, page []byte) error {
	if err := os.MkdirAll(out, 0755); err != nil {
		return err
	}
	// Use the runtime of the toolchain selected in the application module.
	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return err
	}
	runtime, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(root)), "lib", "wasm", "wasm_exec.js"))
	if err != nil {
		return err
	}
	env := append(os.Environ(), "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0")
	overlay, cleanup, err := workerOverlay(pkg, env)
	if err != nil {
		return err
	}
	defer cleanup()
	args := []string{"build", "-trimpath", "-ldflags=-s -w", "-buildmode=exe", "-o", filepath.Join(out, "app.wasm")}
	if overlay != "" {
		args = append(args, "-overlay="+overlay)
		runtime = append(append(runtime, '\n'), workerBoot...)
		page = bytes.Replace(page, []byte("// worker bootstrap"), []byte(`globalThis.__goiWorker = {module: result.module, url: new URL("wasm_exec.js", document.baseURI).href, active: new Set()};`), 1)
		page = bytes.Replace(page, []byte("await go.run(result.instance);"), []byte(`try {
        await go.run(result.instance);
      } finally {
        for (const w of globalThis.__goiWorker.active) w.terminate();
        delete globalThis.__goiWorker;
      }`), 1)
	}
	cmd := exec.Command("go", append(args, "--", pkg)...)
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "wasm_exec.js"), runtime, 0644); err != nil {
		return err
	}
	wasm, err := os.ReadFile(filepath.Join(out, "app.wasm"))
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	if _, err = z.Write(wasm); err != nil {
		return err
	}
	if err = z.Close(); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(out, "app.wasm.gz"), buf.Bytes(), 0644); err != nil {
		return err
	}
	fmt.Printf("Wasm: %d bytes (%d gzip)\n", len(wasm), buf.Len())
	return os.WriteFile(filepath.Join(out, "index.html"), page, 0644)
}
