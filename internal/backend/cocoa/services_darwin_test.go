//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/ebitengine/purego/objc"
)

func exerciseDesktop(w *Window, dir string) error {
	if err := exerciseExchange(); err != nil {
		return err
	}
	if err := exercisePaste(w); err != nil {
		return err
	}
	// A save URL can refer to a file which does not exist yet.
	want := filepath.Join(dir, "café #1.txt")
	path, err := panelPath(msg(class("NSURL"), "fileURLWithPath:", str(want)))
	// NSURL may decompose é into e + combining acute for the filesystem.
	if err != nil || (path != want && path != filepath.Join(dir, "cafe\u0301 #1.txt")) {
		return fmt.Errorf("save URL: %q, %v", path, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		return fmt.Errorf("unexpected save file: %v", err)
	}
	if err := exerciseDrop(w); err != nil {
		return err
	}
	for _, o := range []PanelOptions{
		{Parent: w.Parent, Title: "Choose folders", Multiple: true, Directory: true},
		{Parent: w.Parent, Title: "Save as", Save: true, Name: "Goi example.txt", InitialDirectory: dir, Extensions: []string{"txt", "md"}},
	} {
		if err := exercisePanel(w, o); err != nil {
			return err
		}
	}
	return nil
}

func exerciseExchange() error {
	board := msg(class("NSPasteboard"), "pasteboardWithUniqueName")
	defer msg(board, "releaseGlobally")
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(1, 1, color.NRGBA{255, 40, 9, 128})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	ctx := context.Background()
	for _, sample := range []struct {
		mime string
		data []byte
	}{
		{"text/plain;charset=utf-8", bytes.Repeat([]byte("λ 世界\n"), 150000)},
		{"image/png", buf.Bytes()},
		{"text/uri-list", []byte("file:///tmp/a%20b\r\nfile:///tmp/%CE%BB%23%25\r\n")},
	} {
		mime, data := sample.mime, sample.data
		if _, err := exchange(ctx, board, mime, true, data, len(data)); err != nil {
			return fmt.Errorf("publish %s: %w", mime, err)
		}
		if _, err := exchange(ctx, board, mime, false, nil, len(data)-1); err == nil {
			return fmt.Errorf("%s exceeded read limit", mime)
		}
		got, err := exchange(ctx, board, mime, false, nil, len(data))
		if err != nil || !bytes.Equal(got, data) {
			return fmt.Errorf("%s read %d of %d bytes: %v", mime, len(got), len(data), err)
		}
	}
	if paths := dropPaths(board); !slices.Equal(paths, []string{"/tmp/a b", "/tmp/λ#%"}) {
		return fmt.Errorf("native file items: %q", paths)
	}
	if _, err := exchange(ctx, board, "image/png", false, nil, 1024); !errors.Is(err, ErrNoFormat) {
		return fmt.Errorf("replaced PNG still available: %v", err)
	}
	return nil
}

func exercisePaste(w *Window) error {
	p := msg(class("NSPasteboard"), "pasteboardWithUniqueName")
	defer msg(p, "releaseGlobally")
	name := text(msg(p, "name"))
	const sample = "café 世界"
	msg(p, "setString:forType:", str(sample), str("public.utf8-plain-text"))
	for _, expired := range []bool{false, true} {
		until := time.Now().Add(2 * time.Second)
		deadline := until
		if expired {
			deadline = time.Now().Add(-time.Second)
		}
		w.readPasteboard("field", name, deadline)
		var got string
		for w.paste != nil && time.Now().Before(until) {
			pump(w, time.Now().Add(10*time.Millisecond))
			w.frame(func(f Frame) (bool, error) {
				for _, e := range f.Events {
					if e.Kind == Paste && e.Target == "field" {
						got = e.Text
					}
				}
				return false, nil
			}, false)
		}
		if w.paste != nil || expired && got != "" || !expired && got != sample {
			return fmt.Errorf("private pasteboard expired=%v got %q", expired, got)
		}
	}
	return nil
}

func exercisePanel(w *Window, o PanelOptions) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		paths, err := Pick(ctx, o)
		if len(paths) != 0 {
			err = fmt.Errorf("unexpected selection: %q", paths)
		}
		result <- err
	}()
	checked := false
	for {
		pump(w, time.Now().Add(10*time.Millisecond))
		if !checked && activePanel != nil && msg(w.obj, "attachedSheet") != 0 {
			obj := activePanel.obj
			checked = true
			if o.Save {
				dir, err := panelPath(msg(obj, "directoryURL"))
				if err != nil {
					return err
				}
				// AppKit can resolve /var to /private/var.
				got, err := os.Stat(dir)
				if err != nil {
					return err
				}
				want, err := os.Stat(o.InitialDirectory)
				if err != nil || !os.SameFile(got, want) {
					return fmt.Errorf("save directory %q want %q: %v", dir, o.InitialDirectory, err)
				}
				types := msg(obj, "allowedFileTypes")
				if int(msg(types, "count")) != len(o.Extensions) {
					return errors.New("save filters missing")
				}
				for i, ext := range o.Extensions {
					if text(msg(types, "objectAtIndex:", i)) != ext {
						return fmt.Errorf("missing save filter %q", ext)
					}
				}
				if text(msg(obj, "nameFieldStringValue")) != o.Name {
					return errors.New("save suggestion lost")
				}
				cancel()
			} else {
				if !flag(obj, "allowsMultipleSelection") || flag(obj, "canChooseFiles") || !flag(obj, "canChooseDirectories") {
					return errors.New("incorrect open panel options")
				}
				msg(obj, "cancel:", 0)
			}
		}
		select {
		case err := <-result:
			if !checked || (!o.Save && err != nil) || (o.Save && !errors.Is(err, context.Canceled)) {
				return fmt.Errorf("panel checked=%v: %v", checked, err)
			}
			serviceRequests()
			if activePanel != nil {
				return errors.New("canceled panel is still active")
			}
			return nil
		default:
		}
	}
}

// NSMenuItem gives the test sender a retained representedObject without
// capturing a per-test pasteboard in a process-wide class definition.
var dragSenderClass = sync.OnceValues(func() (objc.Class, error) {
	return objc.RegisterClass("GoiTestDrag", objc.GetClass("NSMenuItem"), nil, nil, []objc.MethodDef{
		{Cmd: sel("draggingSourceOperationMask"), Fn: func(id, objc.SEL) uintptr { return 1 }},
		{Cmd: sel("draggingPasteboard"), Fn: func(sender id, _ objc.SEL) id { return msg(sender, "representedObject") }},
	})
})

func exerciseDrop(w *Window) error {
	if msg(msg(w.view, "registeredDraggedTypes"), "containsObject:", str("public.file-url"))&1 == 0 {
		return errors.New("window did not register file drops")
	}
	board := msg(class("NSPasteboard"), "pasteboardWithUniqueName")
	defer msg(board, "releaseGlobally")
	items := msg(class("NSMutableArray"), "array")
	for _, raw := range []string{"file:///tmp/a%20b", "file://remote/not-local", "file:///tmp/%C3%A9/"} {
		item := msg(class("NSPasteboardItem"), "new")
		msg(item, "setString:forType:", str(raw), str("public.file-url"))
		msg(items, "addObject:", item)
		msg(item, "release")
	}
	msg(board, "writeObjects:", items)
	c, err := dragSenderClass()
	if err != nil {
		return err
	}
	sender := msg(id(c), "new")
	defer msg(sender, "release")
	msg(sender, "setRepresentedObject:", board)
	if !objc.Send[bool](w.view, sel("performDragOperation:"), sender) || len(w.events) != 1 || !slices.Equal(w.events[0].Paths, []string{"/tmp/a b", "/tmp/é/"}) {
		return fmt.Errorf("unexpected drop: %+v", w.events)
	}
	return nil
}
