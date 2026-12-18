// Package desktop provides optional desktop services. Calls wait for a result;
// run them outside Goi's frame callback and send results back over a channel.
package desktop

import (
	"context"
	"errors"
	"image"
	"runtime"
	"strings"

	"github.com/loissascha/goi/internal/backend"
)

// ErrUnsupported indicates that this platform has no implementation.
var ErrUnsupported = errors.New("desktop services are unavailable on this platform")

// ErrCanceled means the user dismissed a desktop request.
var ErrCanceled = errors.New("desktop request canceled")

type parentKey struct{}

// WithParent associates pickers and launch requests with a window. Pass the
// DesktopParent snapshot from ui.Window().State() while that window is open.
// An empty handle lets the desktop place the dialog independently.
func WithParent(ctx context.Context, handle string) context.Context {
	return context.WithValue(ctx, parentKey{}, handle)
}

// FileDialog configures the native open picker. The zero value picks one file.
type FileDialog struct {
	Title     string
	Multiple  bool
	Directory bool
}

// OpenFiles prompts for local files or directories and returns absolute paths.
func OpenFiles(ctx context.Context, options FileDialog) ([]string, error) {
	return pick(ctx, options, false, "")
}

// SaveFile suggests a filename and returns the selected path. It writes nothing.
func SaveFile(ctx context.Context, title, name string) (string, error) {
	paths, err := pick(ctx, FileDialog{Title: title}, true, name)
	if err != nil {
		return "", err
	}
	return paths[0], nil
}

// TrayIcon describes a static square image and its application identity.
type TrayIcon struct {
	ID, Title string
	Image     image.Image
	Menu      []MenuItem
}

// MenuItem describes a tray menu entry. Submenus and separators have no
// action. Checkable entries toggle before OnToggle is delivered.
type MenuItem struct {
	Shortcut            Shortcut // Goi window menus only; does not register a system hotkey.
	Label               string
	Separator, Disabled bool
	Checkable, Checked  bool
	Action              func()
	OnToggle            func(bool)
	Submenu             []MenuItem
}

// Shortcut matches a logical character with an exact modifier combination.
type Shortcut struct {
	Key  rune
	Mods backend.Modifiers
}

func (s Shortcut) String() string {
	if s.Key == 0 {
		return ""
	}
	label := ""
	if s.Mods&backend.Control != 0 {
		label += "Ctrl+"
	}
	if s.Mods&backend.Alt != 0 {
		label += "Alt+"
	}
	if s.Mods&backend.Shift != 0 {
		label += "Shift+"
	}
	if s.Mods&backend.Super != 0 {
		if runtime.GOOS == "darwin" {
			label += "Cmd+"
		} else {
			label += "Super+"
		}
	}
	return label + strings.ToUpper(string(s.Key))
}

// Tray is an optional status icon. Activations coalesce while unread.
type Tray struct {
	Activated <-chan struct{}
	// Execute menu callbacks on the application goroutine, never on D-Bus.
	Actions <-chan func()
	Done    <-chan struct{}
	close   func() error
}

// Close removes the icon. Done closes when the connection ends.
func (t *Tray) Close() error { return t.close() }
