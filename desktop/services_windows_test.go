//go:build goiwin32 && !gogpu && !sdl3

package desktop

import (
	"context"
	"errors"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWindowsLaunchValidation(t *testing.T) {
	if OpenURL(t.Context(), "file:///C:/") == nil || OpenFile(t.Context(), t.TempDir()) == nil {
		t.Fatal("unexpected launch")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := OpenFiles(ctx, FileDialog{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestWindowsTray(t *testing.T) {
	if os.Getenv("GOI_TEST_WIN32") != "1" {
		t.Skip("requires an interactive desktop")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	on := false
	menu := []MenuItem{{Label: "More", Submenu: []MenuItem{
		{Label: "Toggle", Checkable: true, OnToggle: func(v bool) { on = v }},
		{Separator: true}, {Label: "Disabled", Disabled: true, Action: func() { t.Error("disabled") }},
	}}}
	s := &shellTray{actions: make(chan func(), 4)}
	m, err := s.build(menu, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	defer destroyMenu.Call(m)
	s.selectCommand(2)
	s.selectCommand(1)
	if len(s.actions) != 1 || on {
		t.Fatal("menu callback must be deferred")
	}
	(<-s.actions)()
	if !on {
		t.Fatal("toggle failed")
	}
	tray, err := NewTray(ctx, TrayIcon{Title: "Goi shell test", Menu: menu})
	if err != nil {
		t.Fatal(err)
	}
	defer tray.Close()
	name, _ := windows.UTF16PtrFromString("Goi shell test")
	class, _ := windows.UTF16PtrFromString("Goi.Win32.Window")
	h, _, _ := trayUser.NewProc("FindWindowW").Call(uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(name)))
	if h == 0 {
		t.Fatal("missing tray window")
	}
	trayPost.Call(h, trayCallback, 1, 0x202)
	select {
	case <-tray.Activated:
	case <-time.After(2 * time.Second):
		t.Fatal("no activation")
	}
	cancel()
	select {
	case <-tray.Done:
	case <-time.After(2 * time.Second):
		t.Fatal("tray did not stop")
	}
}

func TestWindowsDialogs(t *testing.T) {
	if os.Getenv("GOI_TEST_WIN32") != "1" {
		t.Skip("requires an interactive desktop")
	}
	// A second dialog on the STA must survive cancellation of the picker.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	user := windows.NewLazySystemDLL("user32.dll")
	h, _, e := user.NewProc("CreateWindowExW").Call(0, 32770, 0, 0x80000000, 0, 0, 0, 0, 0, 0, 0, 0)
	if h == 0 {
		t.Fatal(e)
	}
	defer user.NewProc("DestroyWindow").Call(h)
	for _, save := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(t.Context(), 750*time.Millisecond)
		var err error
		if save {
			_, err = SaveFile(ctx, "Goi save test", "draft.txt")
		} else {
			_, err = OpenFiles(ctx, FileDialog{Title: "Goi open test", Directory: true, Multiple: true})
		}
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("save=%v: %v", save, err)
		}
		if ok, _, _ := user.NewProc("IsWindow").Call(h); ok == 0 {
			t.Fatal("unrelated dialog closed")
		}
	}
}
