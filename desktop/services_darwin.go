//go:build !ios && !sdl3 && !gogpu

package desktop

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"

	"github.com/loissascha/goi/internal/backend/cocoa"
)

func pick(ctx context.Context, o FileDialog, save bool, name string) ([]string, error) {
	parent, _ := ctx.Value(parentKey{}).(string)
	var extensions []string
	for _, f := range o.Filters {
		extensions = append(extensions, f.Extensions...)
	}
	paths, err := cocoa.Pick(ctx, cocoa.PanelOptions{
		InitialDirectory: o.InitialDirectory,
		Extensions:       extensions,
		Parent:           parent, Title: o.Title, Name: name, Save: save,
		Multiple: o.Multiple, Directory: o.Directory,
	})
	if err == nil && len(paths) == 0 {
		return nil, ErrCanceled
	}
	return paths, err
}

// OpenURL asks the default browser to open an HTTP or HTTPS URL.
func OpenURL(ctx context.Context, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return errors.New("expected an HTTP or HTTPS URL")
	}
	return cocoa.Launch(ctx, u.String(), false)
}

// OpenFile opens an existing regular file with its associated application.
func OpenFile(ctx context.Context, path string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("select a regular file to open")
	}
	return cocoa.Launch(ctx, path, true)
}

// Notify posts a plain-text notification using the system's display settings.
func Notify(ctx context.Context, app, title, body string) error {
	return cocoa.Notify(ctx, app, title, body)
}
