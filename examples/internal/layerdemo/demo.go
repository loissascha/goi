// Package layerdemo shares only the examples' theme and command-line setup.
package layerdemo

import (
	"flag"
	"log"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/layer"
	"github.com/loissascha/goi/theme"
)

func Check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func Theme(t *goi.Theme, padding, height float32) *goi.Theme {
	if t == nil {
		value := goi.Dark()
		if !goi.PrefersDark() {
			value = goi.Light()
		}
		t = &value
	}
	result := *t
	result.Padding, result.Height, result.Gap = padding, height, 4
	return &result
}

func Options(namespace string, padding, height float32) layer.Options {
	renderer := flag.String("renderer", "software", "software, auto or gles")
	flag.Parse()
	t, err := theme.Global()
	if err != nil {
		log.Print(err)
	}
	return layer.Options{Namespace: namespace, Renderer: *renderer, Layer: layer.Top, Theme: Theme(t, padding, height)}
}
