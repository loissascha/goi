package desktop

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/url"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/loissascha/goi/internal/fileuri"
)

const (
	portal           = "org.freedesktop.portal.Desktop"
	portalPath       = "/org/freedesktop/portal/desktop"
	requestInterface = "org.freedesktop.portal.Request"
)

// PrefersDark defaults to dark unless the desktop explicitly prefers light.
func PrefersDark() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	conn, err := dbus.SessionBusPrivateNoAutoStartup(dbus.WithContext(ctx))
	if err != nil {
		return true
	}
	defer conn.Close()
	if conn.Auth(nil) != nil || conn.Hello() != nil {
		return true
	}
	// Read works on older portals too, but wraps the setting in an extra variant.
	var value dbus.Variant
	call := conn.Object(portal, portalPath).CallWithContext(ctx, "org.freedesktop.portal.Settings.Read", 0,
		"org.freedesktop.appearance", "color-scheme")
	if call.Store(&value) != nil {
		return true
	}
	if inner, ok := value.Value().(dbus.Variant); ok {
		value = inner
	}
	return value.Value() != uint32(2)
}

// Use a private connection per request. Subscribe before calling: a fast
// portal can signal completion before the method reply reaches us.
func request(ctx context.Context, method string, target any, opts map[string]dbus.Variant) (map[string]dbus.Variant, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer conn.Close()
	signals := make(chan *dbus.Signal, 8)
	conn.Signal(signals)
	defer conn.RemoveSignal(signals)
	if err = conn.AddMatchSignalContext(ctx, dbus.WithMatchSender(portal), dbus.WithMatchInterface(requestInterface), dbus.WithMatchMember("Response")); err != nil {
		return nil, err
	}
	var path dbus.ObjectPath
	parent, _ := ctx.Value(parentKey{}).(string)
	call := conn.Object(portal, portalPath).CallWithContext(ctx, "org.freedesktop.portal."+method, 0, parent, target, opts)
	if err = call.Store(&path); err != nil {
		var e dbus.Error
		if errors.As(err, &e) {
			switch e.Name {
			case "org.freedesktop.DBus.Error.ServiceUnknown", "org.freedesktop.DBus.Error.NameHasNoOwner", "org.freedesktop.DBus.Error.UnknownMethod", "org.freedesktop.DBus.Error.UnknownInterface":
				return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
			}
		}
		return nil, err
	}
	var owner string
	if err = conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, portal).Store(&owner); err != nil {
		return nil, err
	}
	for {
		select {
		case <-ctx.Done():
			conn.Object(owner, path).Call(requestInterface+".Close", dbus.FlagNoReplyExpected)
			return nil, ctx.Err()
		case <-conn.Context().Done():
			return nil, errors.New("desktop bus disconnected")
		case sig := <-signals:
			if sig == nil {
				return nil, errors.New("desktop bus disconnected")
			}
			if sig.Sender != owner || sig.Path != path || sig.Name != requestInterface+".Response" {
				continue
			}
			var status uint32
			var results map[string]dbus.Variant
			if err = dbus.Store(sig.Body, &status, &results); err != nil {
				return nil, err
			}
			switch status {
			case 0:
				return results, nil
			case 1:
				return nil, ErrCanceled
			default:
				return nil, fmt.Errorf("%s failed (portal response %d)", method, status)
			}
		}
	}
}

func pick(ctx context.Context, o FileDialog, save bool, name string) ([]string, error) {
	method := "FileChooser.OpenFile"
	opts := map[string]dbus.Variant{}
	if o.InitialDirectory != "" {
		opts["current_folder"] = dbus.MakeVariant([]byte(o.InitialDirectory + "\x00"))
	}
	if len(o.Filters) > 0 {
		type pattern struct {
			Kind uint32
			Glob string
		}
		type filter struct {
			Name     string
			Patterns []pattern
		}
		var filters []filter
		for _, f := range o.Filters {
			v := filter{Name: f.Name}
			for _, ext := range f.Extensions {
				glob := "*."
				for _, r := range strings.ToLower(ext) {
					if r >= 'a' && r <= 'z' {
						glob += fmt.Sprintf("[%c%c]", r, r-32)
					} else {
						glob += string(r)
					}
				}
				v.Patterns = append(v.Patterns, pattern{0, glob})
			}
			filters = append(filters, v)
		}
		opts["filters"] = dbus.MakeVariant(filters)
	}
	if save {
		method = "FileChooser.SaveFile"
		if name != "" {
			opts["current_name"] = dbus.MakeVariant(name)
		}
	} else {
		opts["multiple"] = dbus.MakeVariant(o.Multiple)
		opts["directory"] = dbus.MakeVariant(o.Directory)
	}
	result, err := request(ctx, method, o.Title, opts)
	if err != nil {
		return nil, err
	}
	uris, ok := result["uris"].Value().([]string)
	if !ok || len(uris) == 0 || (!o.Multiple && len(uris) != 1) {
		return nil, errors.New("unexpected file chooser result")
	}
	paths := make([]string, len(uris))
	for i, uri := range uris {
		path, ok := fileuri.Path(uri)
		if !ok {
			return nil, fmt.Errorf("expected a local file URI, got %q", uri)
		}
		paths[i] = path
	}
	return paths, nil
}

// OpenURL asks the desktop to open an HTTP or HTTPS URL.
func OpenURL(ctx context.Context, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return errors.New("expected an HTTP or HTTPS URL")
	}
	_, err = request(ctx, "OpenURI.OpenURI", raw, map[string]dbus.Variant{})
	return err
}

// OpenFile asks the desktop to open a local file with its associated application.
func OpenFile(ctx context.Context, path string) error {
	// A picked path may be a FIFO. Never block waiting for a writer.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("select a regular file to open")
	}
	_, err = request(ctx, "OpenURI.OpenFile", dbus.UnixFD(f.Fd()), map[string]dbus.Variant{})
	return err
}

// Notify posts a plain-text notification with the desktop's default timeout.
func Notify(ctx context.Context, app, title, body string) error {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return err
	}
	defer conn.Close()
	const service = "org.freedesktop.Notifications"
	return conn.Object(service, "/org/freedesktop/Notifications").CallWithContext(ctx, service+".Notify", 0,
		app, uint32(0), "", title, html.EscapeString(strings.ToValidUTF8(body, "�")), []string{}, map[string]dbus.Variant{}, int32(-1)).Err
}
