// Command exchange demonstrates desktop clipboard formats, file pickers,
// incoming drops and waking an idle window. It never writes to selected files.
package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"path/filepath"
	"slices"
	"time"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/desktop"
)

type result struct {
	folder string
	text   *string
	img    image.Image
	paths  []string
	err    error
}

type exchange struct {
	folder       string
	ctx          context.Context
	pending      chan result
	cancel       context.CancelFunc
	status, text string
	img          image.Image
	view         goi.ImageView
	files        []string
	recent       desktop.RecentPaths
}

func (a *exchange) selectPaths(paths []string) {
	a.files = slices.Clone(paths)
	for _, p := range paths {
		a.recent.Add(p, 8)
	}
	a.status = fmt.Sprintf("%d selected", len(paths))
}

func documentNames(docs []desktop.Document) []string {
	names := make([]string, len(docs))
	for i, d := range docs {
		names[i] = d.DisplayName()
	}
	return names
}

func (a *exchange) start(u *goi.UI, op string) {
	if a.pending != nil {
		return
	}
	ctx := desktop.WithParent(a.ctx, u.Window().State().DesktopParent)
	if op == "Files" || op == "Folder" {
		ctx, a.cancel = context.WithCancel(ctx)
	} else {
		ctx, a.cancel = context.WithTimeout(ctx, 6*time.Second)
	}
	ch := make(chan result, 1)
	a.pending = ch
	wake := u.Waker()
	text, img, paths := a.text, a.img, slices.Clone(a.files)
	folder := a.folder
	go func() {
		var r result
		switch op {
		case "Copy text":
			r.err = desktop.WriteText(ctx, text)
		case "Paste text":
			value, err := desktop.ReadText(ctx)
			r.text, r.err = &value, err
			if err == nil && len(value) > 1<<20 {
				r.err = errors.New("preview limited to 1 MiB of text")
			}
		case "Copy PNG":
			r.err = desktop.WriteImage(ctx, img)
		case "Paste PNG":
			r.img, r.err = desktop.ReadImage(ctx)
			if r.err == nil && (r.img.Bounds().Dx() > 4096 || r.img.Bounds().Dy() > 4096) {
				r.err = errors.New("preview limited to 4096 px per side")
			}
		case "Copy files":
			r.err = desktop.WriteFiles(ctx, paths)
		case "Paste files":
			r.paths, r.err = desktop.ReadFiles(ctx)
		case "Files", "Folder":
			if goi.Backend == "goiweb" {
				docs, err := desktop.OpenDocuments(ctx, desktop.FileDialog{Multiple: op == "Files", Directory: op == "Folder"})
				r.paths, r.err = documentNames(docs), err
				break
			}
			r.paths, r.err = desktop.OpenFiles(ctx, desktop.FileDialog{Title: "Choose " + op, Multiple: op == "Files", Directory: op == "Folder", InitialDirectory: folder})
			if r.err == nil && len(r.paths) > 0 {
				r.folder = r.paths[0]
				if op == "Files" {
					r.folder = filepath.Dir(r.folder)
				}
			}
		}
		ch <- r
		wake.RequestRedraw()
	}()
}

func (a *exchange) frame(u *goi.UI) {
	select {
	case r := <-a.pending:
		a.cancel()
		a.pending = nil
		switch {
		case errors.Is(r.err, desktop.ErrCanceled), errors.Is(r.err, context.Canceled):
			a.status = "Canceled"
		case errors.Is(r.err, desktop.ErrClipboardFormat):
			a.status = "Clipboard does not contain this format."
		case r.err != nil:
			a.status = r.err.Error()
		case r.text != nil:
			a.text = *r.text
			a.status = "Pasted text"
		case r.img != nil:
			a.img = r.img
			a.view = goi.ImageView{}
			a.status = "Pasted PNG"
		case len(r.paths) > 0:
			if r.folder != "" {
				a.folder = r.folder
			}
			a.selectPaths(r.paths)
		default:
			a.status = "Copied"
			u.Toast("Copied to clipboard", time.Second)
		}
	default:
	}
	title := u.Split(goi.Flex(1), goi.Fixed(132))
	title[0].Label("Desktop exchange", u.HeadingStyle())
	title[1].Label(fmt.Sprintf("Scale %.2f×", u.Scale()), u.CaptionStyle())
	if a.pending != nil {
		row := u.Split(goi.Flex(1), goi.Fixed(110))
		row[0].Spinner("Waiting for desktop…")
		if row[1].Button("cancel", "Cancel") {
			a.cancel()
		}
	} else {
		u.Label(a.status, goi.LabelStyle{Ellipsis: true})
	}
	action := func(v *goi.UI, name string) {
		unavailable := goi.Backend == "goiweb" && (name == "Copy files" || name == "Paste files")
		v.Disabled(a.pending != nil || unavailable || name == "Copy files" && len(a.files) == 0, func(b *goi.UI) {
			if b.Button(name, name) {
				a.start(u, name)
			}
		})
	}
	// A live scale change can temporarily shrink the logical width below
	// the window's minimum while the window manager applies new hints.
	narrow := u.AvailableWidth() < 500
	p := u.Columns(2)
	p[0].TextArea("note", "Paste or type a note", &a.text, 170)
	p[1].ImageViewer("image", a.img, 170, &a.view)
	for j, kind := range []string{"text", "PNG"} {
		if narrow {
			action(p[j], "Copy "+kind)
			action(p[j], "Paste "+kind)
		} else {
			pair := p[j].Columns(2)
			action(pair[0], "Copy "+kind)
			action(pair[1], "Paste "+kind)
		}
	}
	u.Separator()
	u.Label("Files and folders", u.HeadingStyle())
	cols := 4
	if narrow {
		cols = 2
	}
	row := u.Columns(cols)
	for j, name := range []string{"Files", "Folder", "Copy files", "Paste files"} {
		if j == cols {
			row = u.Columns(cols)
		}
		action(row[j%cols], name)
	}
	u.Tooltip("Files", "Choose one or more files (Ctrl/Cmd+O)")
	if u.Shortcut(goi.ModShortcut, 'O') {
		a.start(u, "Files")
	}
	label := "Drop local files here or choose Files or Folder."
	if len(a.files) > 0 {
		label = fmt.Sprintf("%d selected   /   %s", len(a.files), a.files[0])
	}
	if u.Window().State().CanDragFiles {
		row = u.Split(goi.Flex(1), goi.Fixed(150))
		row[0].Label(label, goi.LabelStyle{Ellipsis: true})
		row[1].Disabled(len(a.files) == 0 || a.pending != nil, func(v *goi.UI) {
			v.Button("send", "Drag files out")
			if v.DragFiles("send", a.files) {
				a.status = "Offered files for copying. Check the destination."
			}
		})
	} else {
		u.Label(label, goi.LabelStyle{Ellipsis: true})
	}
	if goi.Backend == "goiweb" {
		for _, name := range a.files {
			u.Label(name, goi.LabelStyle{Ellipsis: true})
		}
		return
	}
	row = u.Split(goi.Flex(1), goi.Fixed(118))
	row[0].Label("Recent paths  ·  this session", u.CaptionStyle())
	if row[1].Button("clear", "Clear list") {
		a.recent = nil
	}
	var selected string
	u.ScrollArea("recent", max(100, u.AvailableHeight()), nil, func(v *goi.UI) {
		for _, path := range a.recent {
			id := "recent/" + path
			if v.Button(id, filepath.Base(path)) {
				selected = path
			}
			v.Tooltip(id, path)
		}
	})
	if selected != "" {
		a.selectPaths([]string{selected})
	}
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	img := image.NewNRGBA(image.Rect(0, 0, 240, 120))
	for y := range 120 {
		for x := range 240 {
			c := goi.HSV(float32(x)*1.5, .7, 1)
			c.A = uint8(255 - y*2)
			img.SetNRGBA(x, y, c)
		}
	}
	a := exchange{ctx: ctx, img: img, text: "Hello, desktop!  λ\nTry copying this note or the transparent PNG.", status: "Copy replaces the system clipboard. Files are references only."}
	o := goi.Options{Title: "Desktop exchange", Width: 780, Height: 694, MinWidth: 560, MinHeight: 420, OnDemand: true, OnDrop: a.selectPaths}
	if goi.Backend == "goiweb" {
		o.ScreenReader = true
		o.OnDropDocuments = func(docs []desktop.Document) { a.selectPaths(documentNames(docs)) }
	}
	err := goi.Run(o, a.frame)
	if err != nil {
		log.Fatal(err)
	}
}
