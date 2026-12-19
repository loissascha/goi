//go:build !sdl3 && !gogpu

package desktop

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/loissascha/goi/internal/backend/win32"
	"golang.org/x/sys/windows"
)

// COM objects are confined to the apartment that creates them.
var (
	createObject = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	postDialog   = windows.NewLazySystemDLL("user32.dll").NewProc("PostMessageW")
)

type object struct{ methods *[28]uintptr }

const canceledHR = 0x800704c7

func result(hr uintptr) error {
	if uint32(hr) == canceledHR {
		return ErrCanceled
	}
	if int32(hr) < 0 {
		return fmt.Errorf("Windows file dialog: HRESULT %#x", uint32(hr))
	}
	return nil
}

//go:uintptrescapes
func (o *object) call(slot int, args ...uintptr) error {
	hr, _, _ := syscall.SyscallN(o.methods[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return result(hr)
}

func (o *object) release() { syscall.SyscallN(o.methods[2], uintptr(unsafe.Pointer(o))) }

func (o *object) text(slot int, s string) error {
	if s == "" {
		return nil
	}
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return err
	}
	return o.call(slot, uintptr(unsafe.Pointer(p)))
}

func (o *object) path() (string, error) {
	defer o.release()
	var p *uint16
	// IShellItem::GetDisplayName(SIGDN_FILESYSPATH)
	if err := o.call(5, 0x80058000, uintptr(unsafe.Pointer(&p))); err != nil {
		return "", err
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(p))
	return windows.UTF16PtrToString(p), nil
}

// Query IOleWindow on the dialog's own apartment. IFileDialog::Close can
// return success while the shell still has an active modal picker.
func (d *object) cancelPicker() {
	iid, _ := windows.GUIDFromString("{00000114-0000-0000-C000-000000000046}")
	var ole *object
	if err := d.call(0, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&ole))); err != nil {
		d.call(23, canceledHR)
		return
	}
	defer ole.release()
	var hwnd uintptr
	if err := ole.call(3, uintptr(unsafe.Pointer(&hwnd))); err == nil && hwnd != 0 {
		postDialog.Call(hwnd, 0x10, 0, 0) // WM_CLOSE
	}
}

func (d *object) show(ctx context.Context) error {
	if ctx.Done() != nil {
		// Show pumps window messages on this STA. Give this request its own
		// recipient so cancellation cannot dismiss unrelated dialogs.
		const cancelPicker = 0x8004
		h, destroy, err := win32.NewShellWindow("", func(_, msg, _, _ uintptr) bool {
			if msg != cancelPicker {
				return false
			}
			if ctx.Err() != nil {
				d.cancelPicker()
			}
			return true
		})
		if err != nil {
			return err
		}
		defer destroy()
		stop, done := make(chan struct{}), make(chan struct{})
		cancel := context.AfterFunc(ctx, func() {
			defer close(done)
			// Cancellation can race with creation of the modal window.
			tick := time.NewTicker(50 * time.Millisecond)
			defer tick.Stop()
			for {
				postDialog.Call(h, cancelPicker, 0, 0)
				select {
				case <-stop:
					return
				case <-tick.C:
				}
			}
		})
		defer func() {
			if !cancel() {
				close(stop)
				<-done
			}
		}()
	}
	err := d.call(3, owner(ctx)) // IModalWindow::Show
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func pick(ctx context.Context, o FileDialog, save bool, name string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != syscall.Errno(1) {
		return nil, err
	}
	defer windows.CoUninitialize()
	cls, iid := "{DC1C5A9C-E88A-4DDE-A5A1-60F82A20AEF7}", "{D57C7288-D4AD-4768-BE02-9D969532D960}"
	if save {
		cls, iid = "{C0B4E2F3-BA21-4773-8DBA-335EC946EB8B}", "{84BCCD23-5FDE-4CDB-AEA4-AF64B83D78AB}"
	}
	class, _ := windows.GUIDFromString(cls)
	iface, _ := windows.GUIDFromString(iid)
	var d *object
	hr, _, _ := createObject.Call(uintptr(unsafe.Pointer(&class)), 0, 1, uintptr(unsafe.Pointer(&iface)), uintptr(unsafe.Pointer(&d)))
	if err := result(hr); err != nil {
		return nil, err
	}
	defer d.release()
	if o.InitialDirectory != "" {
		path, err := windows.UTF16PtrFromString(o.InitialDirectory)
		if err != nil {
			return nil, err
		}
		itemID, _ := windows.GUIDFromString("{43826D1E-E718-42EE-BC55-A1E261C37BFE}")
		var folder *object
		create := windows.NewLazySystemDLL("shell32.dll").NewProc("SHCreateItemFromParsingName")
		hr, _, _ := create.Call(uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&itemID)), uintptr(unsafe.Pointer(&folder)))
		// A recently used directory may no longer exist. Let the shell
		// choose its usual location if the hint cannot be resolved.
		if result(hr) == nil && folder != nil {
			_ = d.call(12, uintptr(unsafe.Pointer(folder))) // IFileDialog::SetFolder
			folder.release()
		}
	}
	if len(o.Filters) > 0 {
		type spec struct{ name, pattern *uint16 }
		var specs []spec
		for _, f := range o.Filters {
			label, _ := windows.UTF16PtrFromString(f.Name)
			pattern, _ := windows.UTF16PtrFromString("*." + strings.Join(f.Extensions, ";*."))
			specs = append(specs, spec{label, pattern})
		}
		err := d.call(4, uintptr(len(specs)), uintptr(unsafe.Pointer(&specs[0])))
		runtime.KeepAlive(specs)
		if err != nil {
			return nil, err
		}
	}
	var flags uint32
	if err := d.call(10, uintptr(unsafe.Pointer(&flags))); err != nil {
		return nil, err
	}
	flags |= 0x40 | 0x8 // FOS_FORCEFILESYSTEM | FOS_NOCHANGEDIR
	if o.Directory {
		flags |= 0x20
	}
	if o.Multiple {
		flags |= 0x200
	}
	if err := d.call(9, uintptr(flags)); err != nil {
		return nil, err
	}
	if err := d.text(17, o.Title); err != nil {
		return nil, err
	}
	if err := d.text(15, name); err != nil {
		return nil, err
	}
	if err := d.show(ctx); err != nil {
		return nil, err
	}
	var item *object
	if !o.Multiple {
		if err := d.call(20, uintptr(unsafe.Pointer(&item))); err != nil {
			return nil, err
		}
		path, err := item.path()
		if err != nil {
			return nil, err
		}
		return []string{path}, nil
	}
	var items *object
	if err := d.call(27, uintptr(unsafe.Pointer(&items))); err != nil {
		return nil, err
	}
	defer items.release()
	var n uint32
	if err := items.call(7, uintptr(unsafe.Pointer(&n))); err != nil {
		return nil, err
	}
	paths := make([]string, n)
	for i := range n {
		if err := items.call(8, uintptr(i), uintptr(unsafe.Pointer(&item))); err != nil {
			return nil, err
		}
		path, err := item.path()
		if err != nil {
			return nil, err
		}
		paths[i] = path
	}
	return paths, nil
}
