//go:build !ios && !sdl3 && !gogpu

package cocoa

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/ebitengine/purego/objc"
)

func exerciseDesktop(w *Window, dir string) error {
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
		{Parent: w.Parent, Title: "Save as", Save: true, Name: "Goi example.txt"},
	} {
		if err := exercisePanel(w, o); err != nil {
			return err
		}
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
