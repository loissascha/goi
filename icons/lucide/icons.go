// Package lucide provides a small set of theme-aware icons from
// https://github.com/lucide-icons/lucide. See LICENSE for attribution.
package lucide

import (
	"embed"

	"github.com/loissascha/goi"
)

//go:embed *.svg
var files embed.FS

func icon(name string) *goi.Icon {
	data, err := files.ReadFile(name + ".svg")
	if err != nil {
		panic(err)
	}
	i, err := goi.NewSVGIcon(data)
	if err != nil {
		panic(err)
	}
	return i
}

var (
	Check    = icon("check")
	Download = icon("download")
	File     = icon("file")
	Folder   = icon("folder")
	Home     = icon("house")
	Menu     = icon("menu")
	Minus    = icon("minus")
	Plus     = icon("plus")
	Save     = icon("save")
	Search   = icon("search")
	Settings = icon("settings")
	Upload   = icon("upload")
	X        = icon("x")
)
