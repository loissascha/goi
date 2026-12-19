// Command goi-web builds a Go main package into a static browser application.
package main

import (
	_ "embed"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

//go:embed index.html
var index []byte

func main() {
	out := flag.String("o", "dist/web", "output directory")
	serve := flag.Bool("serve", false, "serve the built files at http://127.0.0.1:8080")
	flag.Parse()
	pkg := "."
	if flag.NArg() == 1 {
		pkg = flag.Arg(0)
	} else if flag.NArg() != 0 {
		log.Fatal("usage: goi-web [-o directory] [-serve] [main-package]")
	}
	if err := build(pkg, *out); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Built", filepath.Join(*out, "index.html"))
	if *serve {
		mux := http.NewServeMux()
		for _, name := range []string{"index.html", "wasm_exec.js", "app.wasm"} {
			path := "/" + name
			if name == "index.html" {
				path = "/{$}"
			}
			mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "no-store")
				if name == "app.wasm" {
					w.Header().Set("Content-Type", "application/wasm")
				}
				http.ServeFile(w, r, filepath.Join(*out, name))
			})
		}
		fmt.Println("Serving http://127.0.0.1:8080/")
		log.Fatal(http.ListenAndServe("127.0.0.1:8080", mux))
	}
}

func build(pkg, out string) error {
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
	cmd := exec.Command("go", "build", "-buildmode=exe", "-o", filepath.Join(out, "app.wasm"), "--", pkg)
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "wasm_exec.js"), runtime, 0644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, "index.html"), index, 0644)
}
