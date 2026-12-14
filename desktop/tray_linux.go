package desktop

import (
	"context"
	"errors"
	"image/color"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

const (
	itemInterface = "org.kde.StatusNotifierItem"
	itemPath      = "/StatusNotifierItem"
	watcher       = "org.kde.StatusNotifierWatcher"
)

type pixmap struct {
	Width, Height int32
	ARGB          []byte
}

type item struct{ clicks chan struct{} }

func (i *item) Activate(x, y int32) *dbus.Error {
	select {
	case i.clicks <- struct{}{}:
	default:
	}
	return nil
}

// NewTray registers a StatusNotifierItem until Close. The context controls
// registration only. Requires a running tray watcher; no window is created.
func NewTray(ctx context.Context, icon TrayIcon) (*Tray, error) {
	if icon.Image == nil || icon.ID == "" {
		return nil, errors.New("tray icon needs an ID and image")
	}
	b := icon.Image.Bounds()
	if b.Empty() || b.Dx() != b.Dy() || b.Dx() > 1024 {
		return nil, errors.New("tray image must be square and 1–1024 pixels wide")
	}
	// IconPixmap uses ARGB32 in network byte order, not wl_shm byte order.
	p := pixmap{int32(b.Dx()), int32(b.Dy()), make([]byte, 0, 4*b.Dx()*b.Dy())}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(icon.Image.At(x, y)).(color.NRGBA)
			p.ARGB = append(p.ARGB, c.A, c.R, c.G, c.B)
		}
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	i := &item{clicks: make(chan struct{}, 1)}
	actions := make(chan func(), 32)
	if err = i.register(ctx, conn, icon, p, actions); err != nil {
		conn.Close()
		return nil, err
	}
	return &Tray{Activated: i.clicks, Actions: actions, Done: conn.Context().Done(), close: conn.Close}, nil
}

func (i *item) register(ctx context.Context, conn *dbus.Conn, icon TrayIcon, p pixmap, actions chan<- func()) error {
	path := dbus.ObjectPath("/NO_DBUSMENU")
	if len(icon.Menu) > 0 {
		if err := exportMenu(conn, icon.Menu, actions); err != nil {
			return err
		}
		path = menuPath
	}
	if err := conn.Export(i, itemPath, itemInterface); err != nil {
		return err
	}
	props, err := prop.Export(conn, itemPath, prop.Map{itemInterface: {
		"Category": {Value: "ApplicationStatus"}, "Id": {Value: icon.ID}, "Title": {Value: icon.Title},
		"Status": {Value: "Active"}, "WindowId": {Value: uint32(0)}, "IconName": {Value: ""},
		"IconPixmap": {Value: []pixmap{p}}, "ItemIsMenu": {Value: false},
		"Menu": {Value: path},
	}})
	if err != nil {
		return err
	}
	node := introspect.Node{Name: itemPath, Interfaces: []introspect.Interface{
		prop.IntrospectData, {Name: itemInterface, Methods: introspect.Methods(i), Properties: props.Introspection(itemInterface)},
	}}
	if err = conn.Export(introspect.NewIntrospectable(&node), itemPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		return err
	}
	// Register by path: the watcher associates it with this private bus
	// connection and removes it automatically when the connection closes.
	return conn.Object(watcher, "/StatusNotifierWatcher").CallWithContext(ctx, watcher+".RegisterStatusNotifierItem", 0, itemPath).Err
}
