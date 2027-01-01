package webcli

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/loissascha/goi/internal/appicon"
)

func TestPWAIcons(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"index.html", "wasm_exec.js", "app.wasm"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	custom := filepath.Join(dir, "transparent.png")
	if err := appicon.Write(custom, image.NewRGBA(image.Rect(0, 0, 16, 16)), 16, false); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", custom} {
		if err := packagePWA(dir, "Example", path, false); err != nil {
			t.Fatal(err)
		}
		for _, size := range []int{192, 512} {
			icon, err := appicon.Load(filepath.Join(dir, fmt.Sprintf("icon-%d.png", size)))
			if err != nil {
				t.Fatal(err)
			}
			_, _, _, a := icon.At(0, 0).RGBA()
			if icon.Bounds().Dx() != size || (a == 0) != (path == custom) {
				t.Fatal(path, size, a)
			}
		}
	}
}
