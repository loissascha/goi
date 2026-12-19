package desktop

import (
	"bufio"
	"context"
	"errors"
	"image"
	"image/color"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// Never claim service names or launch applications on the user's session.
func privateBus(t *testing.T) *dbus.Conn {
	t.Helper()
	path, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("no dbus-daemon for private session")
	}
	cmd := exec.Command(path, "--session", "--nofork", "--nopidfile", "--print-address=1")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	address, err := bufio.NewReader(out).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", strings.TrimSpace(address))
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func TestPrefersDark(t *testing.T) {
	conn := privateBus(t)
	if reply, err := conn.RequestName(portal, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatalf("request portal: %v %v", reply, err)
	}
	if !PrefersDark() {
		t.Fatal("missing Settings interface should default to dark")
	}
	for _, scheme := range []uint32{0, 1, 2, 99} {
		read := func(namespace, key string) (dbus.Variant, *dbus.Error) {
			if namespace != "org.freedesktop.appearance" || key != "color-scheme" {
				return dbus.Variant{}, dbus.MakeFailedError(errors.New("unexpected setting"))
			}
			return dbus.MakeVariant(dbus.MakeVariant(scheme)), nil
		}
		if err := conn.ExportMethodTable(map[string]any{"Read": read}, portalPath, "org.freedesktop.portal.Settings"); err != nil {
			t.Fatal(err)
		}
		if got := PrefersDark(); got != (scheme != 2) {
			t.Errorf("color-scheme %d: PrefersDark() = %t", scheme, got)
		}
	}
}

type fakeDesktop struct {
	conn       *dbus.Conn
	registered chan dbus.Sender
}

const responsePath = dbus.ObjectPath(portalPath + "/request/test/123")

func (s *fakeDesktop) reply(code uint32, paths ...string) (dbus.ObjectPath, *dbus.Error) {
	// Deliberately signal before returning the request path.
	err := s.conn.Emit(responsePath, requestInterface+".Response", code, map[string]dbus.Variant{"uris": dbus.MakeVariant(paths)})
	if err != nil {
		return "", dbus.MakeFailedError(err)
	}
	return responsePath, nil
}

func (s *fakeDesktop) OpenFile(parent, title string, o map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	if o["directory"].Value() == true {
		folder, _ := o["current_folder"].Value().([]byte)
		if parent != "wayland:test" || !slices.Equal(folder, []byte("/tmp/Start here\x00")) {
			return s.reply(2)
		}
		return s.reply(0, "file:///tmp/Folder")
	}
	if o["multiple"].Value() == true {
		return s.reply(0, "file:///tmp/a%20b", "file:///tmp/c")
	}
	return s.reply(1)
}

func (s *fakeDesktop) SaveFile(parent, title string, o map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	if o["current_name"].Value() != "test.txt" {
		return s.reply(2)
	}
	return s.reply(0, "file:///tmp/test.txt")
}

func (s *fakeDesktop) RegisterStatusNotifierItem(path string, sender dbus.Sender) *dbus.Error {
	if path != itemPath {
		return dbus.MakeFailedError(errors.New("wrong tray path"))
	}
	s.registered <- sender
	return nil
}

func (s *fakeDesktop) Notify(app string, id uint32, icon, title, body string, actions []string, hints map[string]dbus.Variant, timeout int32) (uint32, *dbus.Error) {
	if body != "&lt;plain&gt;" || timeout != -1 {
		return 0, dbus.MakeFailedError(errors.New("bad notification"))
	}
	return 1, nil
}

type fakeLauncher struct{ *fakeDesktop }

func (s *fakeLauncher) OpenURI(parent, uri string, o map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	if uri != "https://go.dev/" {
		return s.reply(2)
	}
	return s.reply(0)
}

func (s *fakeLauncher) OpenFile(parent string, fd dbus.UnixFD, o map[string]dbus.Variant) (dbus.ObjectPath, *dbus.Error) {
	f := os.NewFile(uintptr(fd), "received")
	defer f.Close()
	var buf [4]byte
	if _, err := f.Read(buf[:]); err != nil || string(buf[:]) != "test" {
		return s.reply(2)
	}
	return s.reply(0)
}

func TestDesktopServices(t *testing.T) {
	conn := privateBus(t)
	mock := &fakeDesktop{conn, make(chan dbus.Sender, 1)}
	const notifications = "org.freedesktop.Notifications"
	for _, name := range []string{portal, watcher, notifications} {
		if reply, err := conn.RequestName(name, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
			t.Fatalf("request %s: %v %v", name, reply, err)
		}
	}
	for _, err := range []error{
		conn.Export(mock, portalPath, "org.freedesktop.portal.FileChooser"),
		conn.Export(&fakeLauncher{mock}, portalPath, "org.freedesktop.portal.OpenURI"),
		conn.Export(mock, "/StatusNotifierWatcher", watcher),
		conn.Export(mock, "/org/freedesktop/Notifications", notifications),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	paths, err := OpenFiles(ctx, FileDialog{Multiple: true})
	if err != nil || !slices.Equal(paths, []string{"/tmp/a b", "/tmp/c"}) {
		t.Fatalf("multiple: %q %v", paths, err)
	}
	if paths, err = OpenFiles(WithParent(ctx, "wayland:test"), FileDialog{Directory: true, InitialDirectory: "/tmp/Start here"}); err != nil || !slices.Equal(paths, []string{"/tmp/Folder"}) {
		t.Fatalf("folder: %q %v", paths, err)
	}
	if _, err = OpenFiles(ctx, FileDialog{}); !errors.Is(err, ErrCanceled) {
		t.Fatalf("cancel: %v", err)
	}
	if path, err := SaveFile(ctx, "Save", "test.txt"); err != nil || path != "/tmp/test.txt" {
		t.Fatalf("save: %q %v", path, err)
	}
	if err = OpenURL(ctx, "https://go.dev/"); err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/sample"
	if err = os.WriteFile(path, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = OpenFile(ctx, path); err != nil {
		t.Fatal(err)
	}
	if err = Notify(ctx, "Test", "Title", "<plain>"); err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(3, 3, 4, 4))
	img.SetNRGBA(3, 3, color.NRGBA{1, 2, 3, 255})
	tray, err := NewTray(ctx, TrayIcon{ID: "test", Title: "Test", Image: img})
	if err != nil {
		t.Fatal(err)
	}
	defer tray.Close()
	obj := conn.Object(string(<-mock.registered), itemPath)
	var icons []pixmap
	if err = obj.StoreProperty(itemInterface+".IconPixmap", &icons); err != nil || len(icons) != 1 || !slices.Equal(icons[0].ARGB, []byte{255, 1, 2, 3}) {
		t.Fatalf("tray pixels: %v %v", icons, err)
	}
	if err = obj.CallWithContext(ctx, itemInterface+".Activate", 0, int32(1), int32(2)).Err; err != nil {
		t.Fatal(err)
	}
	select {
	case <-tray.Activated:
	case <-ctx.Done():
		t.Fatal("no tray activation")
	}
	if err = tray.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-tray.Done:
	case <-ctx.Done():
		t.Fatal("tray not removed")
	}
}

func TestTrayMenuProtocol(t *testing.T) {
	conn := privateBus(t)
	mock := &fakeDesktop{conn, make(chan dbus.Sender, 1)}
	if _, err := conn.RequestName(watcher, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	if err := conn.Export(mock, "/StatusNotifierWatcher", watcher); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var checked bool
	tray, err := NewTray(ctx, TrayIcon{
		ID: "test", Image: image.NewRGBA(image.Rect(0, 0, 2, 2)),
		Menu: []MenuItem{
			{Label: "Views", Submenu: []MenuItem{{Label: "Details", Checkable: true, OnToggle: func(on bool) { checked = on }}}},
			{Separator: true},
			{Label: "Disabled", Disabled: true, Action: func() { t.Error("disabled action executed") }},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer tray.Close()
	sender := string(<-mock.registered)
	var path dbus.ObjectPath
	if err := conn.Object(sender, itemPath).StoreProperty(itemInterface+".Menu", &path); err != nil {
		t.Fatal(err)
	}
	obj := conn.Object(sender, path)
	call := func(method string, args ...any) *dbus.Call {
		return obj.CallWithContext(ctx, menuInterface+"."+method, 0, args...)
	}
	var rev uint32
	var root, sub, check, divider, disabled layout
	if err := call("GetLayout", int32(0), int32(-1), []string{}).Store(&rev, &root); err != nil {
		t.Fatal(err)
	}
	if len(root.Children) != 3 {
		t.Fatalf("root children: %v", root.Children)
	}
	for i, node := range []*layout{&sub, &divider, &disabled} {
		if err := root.Children[i].Store(node); err != nil {
			t.Fatal(err)
		}
	}
	if divider.Properties["type"].Value() != "separator" || disabled.Properties["enabled"].Value() != false || len(sub.Children) != 1 {
		t.Fatal("menu structure lost")
	}
	if err := sub.Children[0].Store(&check); err != nil {
		t.Fatal(err)
	}
	if check.Properties["toggle-state"].Value() != int32(0) {
		t.Fatal("wrong initial state")
	}
	for _, id := range []int32{disabled.ID, check.ID} {
		if err := call("Event", id, "clicked", dbus.MakeVariant(int32(0)), uint32(0)).Err; err != nil {
			t.Fatal(err)
		}
	}
	select {
	case run := <-tray.Actions:
		run()
	case <-ctx.Done():
		t.Fatal("missing menu callback")
	}
	var state dbus.Variant
	if err := call("GetProperty", check.ID, "toggle-state").Store(&state); err != nil || state.Value() != int32(1) || !checked {
		t.Fatalf("toggle: %v %v %v", state, checked, err)
	}
}
