package webcli

import (
	"bytes"
	"go/parser"
	"go/token"
	"testing"
)

func TestWorkerOverlay(t *testing.T) {
	for _, src := range []string{
		"package main; func main(){println(42)}",
		"//go:build js\npackage main // package doc\nimport w \"" + workerPath + "\"\nvar _goiWorker = 1\nfunc init(){}\nfunc main() /* comment */ {\nprintln(w.Status())\n}",
		"package main\n//line other:100\nfunc main(){}",
	} {
		out, err := injectWorker("example.go", []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := parser.ParseFile(token.NewFileSet(), "example.go", out, 0); err != nil {
			t.Fatalf("generated invalid Go: %s: %v", out, err)
		}
		if bytes.Count(out, []byte(".Serve();")) != 1 || bytes.Count(out, []byte("\n")) != bytes.Count([]byte(src), []byte("\n")) {
			t.Fatalf("bad entry: %s", out)
		}
	}
	if out, err := injectWorker("other.go", []byte("package main; type T int; func (T) main() {}")); err != nil || out != nil {
		t.Fatal("rewrote a method")
	}
}
