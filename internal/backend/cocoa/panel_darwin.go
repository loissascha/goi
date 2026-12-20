//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/ebitengine/purego/objc"
	"github.com/loissascha/goi/internal/fileuri"
)

type PanelOptions struct {
	InitialDirectory          string
	Extensions                []string
	Parent, Title, Name       string
	Save, Multiple, Directory bool
}

type panelResult struct {
	paths []string
	err   error
}

type panel struct {
	parent *Window
	obj    id
	ctx    context.Context
	result chan panelResult
}

// Only the AppKit thread reads or changes the active panel.
var activePanel *panel

func (w *Window) blocked() bool {
	return activePanel != nil && (activePanel.parent == nil || activePanel.parent == w)
}

func Pick(ctx context.Context, o PanelOptions) ([]string, error) {
	for _, s := range []string{o.Title, o.Name} {
		if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
			return nil, errors.New("goicocoa: invalid panel text")
		}
	}
	if current.Load() != nil && flag(class("NSThread"), "isMainThread") {
		return nil, errors.New("goicocoa: start file dialogs from a worker goroutine")
	}
	p := &panel{ctx: ctx, result: make(chan panelResult, 1)}
	if err := onMain(ctx, func() error { return p.begin(o) }); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		Wake()
		return nil, ctx.Err()
	case r := <-p.result:
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return r.paths, r.err
	}
}

func (p *panel) begin(o PanelOptions) error {
	if activePanel != nil {
		return errors.New("goicocoa: a file dialog is already open")
	}
	if o.Parent != "" {
		for _, w := range windows {
			if w.Parent == o.Parent && !w.closed {
				p.parent = w
				break
			}
		}
		if p.parent == nil {
			return errors.New("goicocoa: file dialog parent is no longer available")
		}
	}
	if o.Save {
		p.obj = msg(class("NSSavePanel"), "savePanel")
		if o.Name != "" {
			msg(p.obj, "setNameFieldStringValue:", str(o.Name))
		}
	} else {
		p.obj = msg(class("NSOpenPanel"), "openPanel")
		msg(p.obj, "setAllowsMultipleSelection:", o.Multiple)
		msg(p.obj, "setCanChooseFiles:", !o.Directory)
		msg(p.obj, "setCanChooseDirectories:", o.Directory)
	}
	if p.obj == 0 {
		return errors.New("goicocoa: could not create file dialog")
	}
	if o.Title != "" {
		msg(p.obj, "setMessage:", str(o.Title))
	}
	if o.InitialDirectory != "" {
		msg(p.obj, "setDirectoryURL:", msg(class("NSURL"), "fileURLWithPath:isDirectory:", str(o.InitialDirectory), true))
	}
	if len(o.Extensions) > 0 {
		types := msg(class("NSMutableArray"), "array")
		for _, ext := range o.Extensions {
			msg(types, "addObject:", str(ext))
		}
		msg(p.obj, "setAllowedFileTypes:", types)
	}
	msg(p.obj, "retain")
	activePanel = p
	// AppKit copies this block and calls it on the main thread. A canceled
	// panel can still complete after its parent has been torn down.
	complete := objc.NewBlock(func(_ objc.Block, response int64) {
		if activePanel != p {
			return
		}
		var r panelResult
		if response == 1 { // NSModalResponseOK
			r.paths, r.err = panelPaths(p.obj, o)
		}
		p.finish(r)
	})
	defer complete.Release()
	if o.Parent != "" {
		msg(p.obj, "beginSheetModalForWindow:completionHandler:", p.parent.obj, complete)
	} else {
		msg(p.obj, "beginWithCompletionHandler:", complete)
	}
	return nil
}

func panelPaths(obj id, o PanelOptions) ([]string, error) {
	if o.Save {
		path, err := panelPath(msg(obj, "URL"))
		if err != nil {
			return nil, err
		}
		return []string{path}, nil
	}
	urls := msg(obj, "URLs")
	n := int(msg(urls, "count"))
	if n < 1 || !o.Multiple && n != 1 {
		return nil, errors.New("goicocoa: unexpected file dialog result")
	}
	paths := make([]string, n)
	for i := range n {
		path, err := panelPath(msg(urls, "objectAtIndex:", i))
		if err != nil {
			return nil, err
		}
		paths[i] = path
	}
	return paths, nil
}

func panelPath(u id) (string, error) {
	path, ok := fileuri.Path(text(msg(msg(u, "filePathURL"), "absoluteString")))
	if !ok {
		return "", errors.New("goicocoa: expected a local file URL")
	}
	return path, nil
}

func (p *panel) finish(r panelResult) {
	activePanel = nil
	msg(p.obj, "autorelease")
	p.result <- r
}

func cancelPanel() {
	if p := activePanel; p != nil {
		p.finish(panelResult{err: context.Canceled})
		msg(p.obj, "cancel:", 0)
	}
}
