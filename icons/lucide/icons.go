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
	Check      = icon("check")
	Download   = icon("download")
	File       = icon("file")
	Folder     = icon("folder")
	Home       = icon("house")
	Menu       = icon("menu")
	Minus      = icon("minus")
	Plus       = icon("plus")
	Save       = icon("save")
	Search     = icon("search")
	Settings   = icon("settings")
	Upload     = icon("upload")
	X          = icon("x")
	Back       = icon("arrow-left")
	Forward    = icon("arrow-right")
	Up         = icon("arrow-up")
	Refresh    = icon("refresh-cw")
	Trash      = icon("trash-2")
	Copy       = icon("copy")
	Paste      = icon("clipboard")
	Cut        = icon("scissors")
	FolderOpen = icon("folder-open")
	NewFolder  = icon("folder-plus")
	NewFile    = icon("file-plus")
	Text       = icon("file-text")
	Picture    = icon("file-image")
	Audio      = icon("file-music")
	Video      = icon("file-video-camera")
	Archive    = icon("file-archive")
	Code       = icon("file-code")
	Drive      = icon("hard-drive")
	Server     = icon("server")
	Network    = icon("network")
	Desktop    = icon("monitor")
	Music      = icon("music")
	Photos     = icon("image")
	Movies     = icon("film")
	Package    = icon("package")
	Print      = icon("printer")
	Star       = icon("star")
	Edit       = icon("pencil")
	Info       = icon("info")
	Grid       = icon("grid-2x2")
	List       = icon("list")
	Preview    = icon("eye")
	Help       = icon("circle-help")
)
