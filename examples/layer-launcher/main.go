package main

import (
	"fmt"

	"github.com/loissascha/goi/examples/internal/layerdemo"
	"github.com/loissascha/goi/layer"
)

func main() {
	layerdemo.Check(layer.Run(layerdemo.Launcher(layerdemo.Options("goi-launcher", 14, 38), func(name string) { fmt.Println("Selected:", name) })))
}
