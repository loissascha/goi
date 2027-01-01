package main

import (
	"github.com/loissascha/goi/examples/internal/layerdemo"
	"github.com/loissascha/goi/layer"
)

func main() {
	layerdemo.Check(layer.Run(layerdemo.Dock(layerdemo.Options("goi-dock", 8, 44), nil)))
}
