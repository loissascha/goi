// Package desktop provides optional desktop services. Calls wait for a result;
// run them outside Goi's frame callback and send results back over a channel.
package desktop

import (
	"context"
	"errors"
	"image"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/loissascha/goi/internal/backend"
)

// ErrUnsupported indicates that this platform has no implementation.
var ErrUnsupported = errors.New("desktop services are unavailable on this platform")

// ErrCanceled means the user dismissed a desktop request.
var ErrCanceled = errors.New("desktop request canceled")

// ErrUnavailable means a required desktop service or helper is missing.
var ErrUnavailable = errors.New("desktop service unavailable")

// FileFilter groups filename extensions without dots or wildcards.
type FileFilter struct {
	Name       string
	Extensions []string
}

type parentKey struct{}

// WithParent associates pickers and launch requests with a window. Pass the
// DesktopParent snapshot from ui.Window().State() while that window is open.
// An empty handle lets the desktop place the dialog independently.
func WithParent(ctx context.Context, handle string) context.Context {
	return context.WithValue(ctx, parentKey{}, handle)
}

// FileDialog configures the native open picker. The zero value picks one file.
type FileDialog struct {
	Filters          []FileFilter
	Title            string
	Multiple         bool
	Directory        bool
	InitialDirectory string // Optional absolute starting folder for open and save.
}

func (o FileDialog) validate() error {
	if dir := o.InitialDirectory; dir != "" && (!filepath.IsAbs(dir) || strings.ContainsRune(dir, 0) || !utf8.ValidString(dir)) {
		return errors.New("expected an absolute initial directory")
	}
	for _, f := range o.Filters {
		if o.Directory || f.Name == "" || strings.ContainsRune(f.Name, 0) || len(f.Extensions) == 0 {
			return errors.New("invalid file filter")
		}
		for _, ext := range f.Extensions {
			if ext == "" || strings.IndexFunc(ext, func(r rune) bool {
				return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_')
			}) >= 0 {
				return errors.New("expected a file extension without dots or wildcards")
			}
		}
	}
	return nil
}

// OpenFiles prompts for local files or directories and returns absolute paths.
func OpenFiles(ctx context.Context, options FileDialog) ([]string, error) {
	if err := options.validate(); err != nil {
		return nil, err
	}
	return pick(ctx, options, false, "")
}

// SaveFile suggests a filename and returns the selected path. It writes nothing.
func SaveFile(ctx context.Context, title, name string) (string, error) {
	return SaveFileWithOptions(ctx, FileDialog{Title: title}, name)
}

// SaveFileWithOptions opens a single-file save picker with optional filters.
func SaveFileWithOptions(ctx context.Context, o FileDialog, name string) (string, error) {
	if o.Multiple || o.Directory {
		return "", errors.New("save requires a single file")
	}
	if err := o.validate(); err != nil {
		return "", err
	}
	paths, err := pick(ctx, o, true, name)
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
	switch s.Key {
	case backend.Space:
		return label + "Space"
	case backend.Escape:
		return label + "Esc"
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
