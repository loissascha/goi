//go:build arm64 && !ios

package ioscli

import (
	"os"
	"path/filepath"
	"testing"
)

// Exercise the exported ABI with a macOS C caller. This uses the iOS Go
// sources but host C objects, and deliberately does not test UIKit or signing.
func TestBridge(t *testing.T) {
	if os.Getenv("GOI_TEST_IOS_BRIDGE") != "1" {
		t.Skip("set GOI_TEST_IOS_BRIDGE=1 to build and run the native bridge probe")
	}
	for _, example := range []string{"starterchecklist", "startertext", "accessibility"} {
		t.Run(example, func(t *testing.T) { probeExample(t, example) })
	}
}

func probeExample(t *testing.T, example string) {
	dir := t.TempDir()
	env := append(os.Environ(), "GOOS=ios", "GOARCH=arm64", "CGO_ENABLED=1", "CC=clang")
	if err := archive(dir, "../../examples/"+example, env); err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(dir, "probe")
	if err := run(nil, "clang", "-I", dir, "../../cmd/goi-ios/testdata/probe.c", filepath.Join(dir, "app.a"),
		"-framework", "CoreFoundation", "-framework", "CoreText", "-framework", "CoreGraphics", "-framework", "Security", "-o", probe); err != nil {
		t.Fatal(err)
	}
	if err := run(nil, probe, example); err != nil {
		t.Fatal(err)
	}
}
