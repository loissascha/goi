//go:build goiwin32 && !gogpu && !sdl3

package desktop

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/loissascha/goi/internal/backend/win32"
	"golang.org/x/sys/windows"
)

var (
	trayUser    = windows.NewLazySystemDLL("user32.dll")
	newPopup    = trayUser.NewProc("CreatePopupMenu")
	appendMenu  = trayUser.NewProc("AppendMenuW")
	destroyMenu = trayUser.NewProc("DestroyMenu")
	checkMenu   = trayUser.NewProc("CheckMenuItem")
	trackPopup  = trayUser.NewProc("TrackPopupMenu")
	trayPost    = trayUser.NewProc("PostMessageW")
	trayNotify  = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
)

const (
	trayCallback = 0x8002
	trayStop     = 0x8003
)

// NOTIFYICONDATAW, version 4 layout. Keep the legacy callback convention:
// wParam is the icon ID and lParam is the mouse message.
type notifyData struct {
	size                uint32
	hwnd                uintptr
	id, flags, callback uint32
	icon                uintptr
	tip                 [128]uint16
	state, stateMask    uint32
	info                [256]uint16
	timeout             uint32
	title               [64]uint16
	infoFlags           uint32
	guid                windows.GUID
	balloonIcon         uintptr
}

type trayCommand struct {
	menu uintptr
	item MenuItem
}

type shellTray struct {
	taskbar  uintptr
	inMenu   bool
	data     notifyData
	menu     uintptr
	commands []trayCommand
	activate chan struct{}
	actions  chan func()
	done     chan struct{}
}

func (t *shellTray) build(items []MenuItem, depth int, disabled bool) (uintptr, error) {
	if depth > 32 {
		return 0, errors.New("tray menu nesting exceeds 32 levels")
	}
	m, _, e := newPopup.Call()
	if m == 0 {
		return 0, e
	}
	for _, item := range items {
		item.Disabled = item.Disabled || disabled
		var flags, id uintptr
		if item.Disabled {
			flags |= 1
		}
		if item.Checkable && item.Checked {
			flags |= 8
		}
		text, err := windows.UTF16PtrFromString(strings.ReplaceAll(item.Label, "&", "&&"))
		if err != nil {
			destroyMenu.Call(m)
			return 0, err
		}
		switch {
		case item.Separator:
			flags = 0x800
		case len(item.Submenu) > 0:
			flags |= 0x10
			id, err = t.build(item.Submenu, depth+1, item.Disabled)
			if err != nil {
				destroyMenu.Call(m)
				return 0, err
			}
		default:
			t.commands = append(t.commands, trayCommand{m, item})
			id = uintptr(len(t.commands))
		}
		if ok, _, e := appendMenu.Call(m, flags, id, uintptr(unsafe.Pointer(text))); ok == 0 {
			if flags&0x10 != 0 {
				destroyMenu.Call(id)
			}
			destroyMenu.Call(m)
			return 0, e
		}
	}
	return m, nil
}

func (t *shellTray) selectCommand(id uintptr) {
	if id == 0 || id > uintptr(len(t.commands)) {
		return
	}
	cmd := &t.commands[id-1]
	if cmd.item.Disabled {
		return
	}
	fn := cmd.item.Action
	if cmd.item.Checkable {
		on := !cmd.item.Checked
		cmd.item.Checked = on
		var flags uintptr
		if on {
			flags = 8
		}
		checkMenu.Call(cmd.menu, id, flags)
		if toggle := cmd.item.OnToggle; toggle != nil {
			fn = func() { toggle(on) }
		}
	}
	if fn != nil {
		select {
		case t.actions <- fn:
		default:
		}
	}
}

func (t *shellTray) popup() {
	if t.menu == 0 || t.inMenu {
		return
	}
	t.inMenu = true
	defer func() { t.inMenu = false }()
	var p [2]int32
	trayUser.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&p)))
	h := t.data.hwnd
	trayUser.NewProc("SetForegroundWindow").Call(h)
	// TPM_RETURNCMD | TPM_NONOTIFY | TPM_RIGHTBUTTON
	id, _, _ := trackPopup.Call(t.menu, 0x182, uintptr(p[0]), uintptr(p[1]), 0, h, 0)
	trayPost.Call(h, 0, 0, 0)
	t.selectCommand(id)
}

func (t *shellTray) notify(op uintptr) bool {
	ok, _, _ := trayNotify.Call(op, uintptr(unsafe.Pointer(&t.data)))
	return ok != 0
}

func fill(dst []uint16, s string) error {
	text, err := windows.UTF16FromString(s)
	if err != nil {
		return err
	}
	n := copy(dst[:len(dst)-1], text)
	if n > 0 && dst[n-1] >= 0xd800 && dst[n-1] <= 0xdbff {
		dst[n-1] = 0
	}
	return nil
}

// A hidden top-level window receives shell callbacks even when the app has
// no visible window. The thread and its menus never outlive Tray.Done.
func (t *shellTray) run(icon TrayIcon, title, body string, ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(t.done)
	h, destroy, err := win32.NewShellWindow(icon.Title, t.message)
	if err != nil {
		ready <- err
		return
	}
	defer destroy()
	d := &t.data
	d.hwnd, d.id, d.flags, d.callback = h, 1, 7, trayCallback
	d.size = uint32(unsafe.Sizeof(*d))
	if err := fill(d.tip[:], icon.Title); err != nil {
		ready <- err
		return
	}
	if icon.Image != nil {
		d.icon, err = win32.NewIcon(icon.Image)
		if err != nil {
			ready <- err
			return
		}
		defer trayUser.NewProc("DestroyIcon").Call(d.icon)
	} else {
		d.icon, _, _ = trayUser.NewProc("LoadIconW").Call(0, 32512)
	}
	if len(icon.Menu) > 0 {
		t.menu, err = t.build(icon.Menu, 0, false)
		if err != nil {
			ready <- err
			return
		}
		defer destroyMenu.Call(t.menu)
	}
	if !t.notify(0) {
		ready <- errors.New("Shell_NotifyIcon: registration failed")
		return
	}
	defer t.notify(2)
	if title != "" || body != "" {
		d.flags |= 0x10
		d.infoFlags = 1
		if fill(d.title[:], title) != nil || fill(d.info[:], body) != nil || !t.notify(1) {
			ready <- errors.New("Shell_NotifyIcon: notification failed")
			return
		}
	}
	restart, _ := windows.UTF16PtrFromString("TaskbarCreated")
	t.taskbar, _, _ = trayUser.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(restart)))
	ready <- nil
	win32.PumpShell()
}

func (t *shellTray) message(h, id, wp, lp uintptr) bool {
	switch id {
	case trayStop, 0x10:
		if t.inMenu {
			trayUser.NewProc("EndMenu").Call()
		}
		trayUser.NewProc("PostQuitMessage").Call(0)
	case t.taskbar:
		if t.taskbar != 0 && !t.notify(0) {
			trayPost.Call(h, trayStop, 0, 0)
		}
	case trayCallback:
		if wp != 1 {
			return true
		}
		switch lp {
		case 0x202:
			select {
			case t.activate <- struct{}{}:
			default:
			}
		case 0x205:
			t.popup()
		}
	default:
		return false
	}
	return true
}

func newShellTray(ctx context.Context, icon TrayIcon, title, body string) (*Tray, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	t := &shellTray{activate: make(chan struct{}, 1), actions: make(chan func(), 32), done: make(chan struct{})}
	ready := make(chan error, 1)
	go t.run(icon, title, body, ready)
	if err := <-ready; err != nil {
		<-t.done
		return nil, err
	}
	stop := sync.OnceFunc(func() {
		select {
		case <-t.done:
			return
		default:
		}
		trayPost.Call(t.data.hwnd, 0x1f, 0, 0) // WM_CANCELMODE dismisses an active menu
		trayPost.Call(t.data.hwnd, trayStop, 0, 0)
	})
	cancel := context.AfterFunc(ctx, stop)
	return &Tray{Activated: t.activate, Actions: t.actions, Done: t.done, close: func() error { cancel(); stop(); <-t.done; return nil }}, nil
}

func NewTray(ctx context.Context, icon TrayIcon) (*Tray, error) {
	return newShellTray(ctx, icon, "", "")
}

func Notify(ctx context.Context, app, title, body string) error {
	if body == "" {
		body, title = title, app
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	t, err := newShellTray(context.WithoutCancel(ctx), TrayIcon{Title: app}, title, body)
	if err != nil {
		return err
	}
	// The shell owns banner timing. Keep its temporary icon alive until
	// it has had time to present the notification.
	time.AfterFunc(15*time.Second, func() { t.Close() })
	return nil
}
