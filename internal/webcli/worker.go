package webcli

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
)

const workerPath = "github.com/loissascha/goi/worker"

//go:embed worker.js
var workerBoot []byte

// workerOverlay uses the application's own build constraints and dependency
// graph. A worker must run every package initializer (including registrations)
// and then stop before application main opens a window or performs I/O.
func workerOverlay(pkg string, env []string) (string, func(), error) {
	cmd := exec.Command("go", "list", "-json=Name,Dir,GoFiles,Deps", "--", pkg)
	cmd.Env = env
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return "", nil, err
	}
	var app struct {
		Dir           string
		GoFiles, Deps []string
	}
	if err := json.Unmarshal(out, &app); err != nil {
		return "", nil, err
	}
	if !slices.Contains(app.Deps, workerPath) {
		return "", func() {}, nil
	}
	for _, file := range app.GoFiles {
		path := filepath.Join(app.Dir, file)
		src, err := os.ReadFile(path)
		if err != nil {
			return "", nil, err
		}
		entry, err := injectWorker(path, src)
		if err != nil {
			return "", nil, err
		}
		if entry == nil {
			continue
		}
		dir, err := os.MkdirTemp("", "goi-worker-")
		if err != nil {
			return "", nil, err
		}
		cleanup := func() { os.RemoveAll(dir) }
		dst := filepath.Join(dir, "main.go")
		overlay := filepath.Join(dir, "overlay.json")
		data, err := json.Marshal(map[string]any{"Replace": map[string]string{path: dst}})
		if err == nil {
			err = os.WriteFile(dst, entry, 0600)
		}
		if err == nil {
			err = os.WriteFile(overlay, data, 0600)
		}
		if err != nil {
			cleanup()
			return "", nil, err
		}
		return overlay, cleanup, nil
	}
	return "", nil, fmt.Errorf("goi-web: no main function for worker-enabled package %s", pkg)
}

func injectWorker(path string, src []byte) ([]byte, error) {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, path, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != "main" || fn.Body == nil {
			continue
		}
		// Preserve line numbers and directives. A distinct alias also works
		// when this file already imports worker under a user-chosen name.
		alias := "_goiWorker"
		for bytes.Contains(src, []byte(alias)) {
			alias += "_"
		}
		i := fs.PositionFor(f.Name.End(), false).Offset
		j := fs.PositionFor(fn.Body.Lbrace, false).Offset + 1
		var buf bytes.Buffer
		buf.Write(src[:i])
		fmt.Fprintf(&buf, "; import %s %q", alias, workerPath)
		buf.Write(src[i:j])
		fmt.Fprintf(&buf, " %s.Serve();", alias)
		buf.Write(src[j:])
		return buf.Bytes(), nil
	}
	return nil, nil
}
