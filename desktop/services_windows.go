//go:build goiwin32 && !gogpu && !sdl3

package desktop

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
)

func owner(ctx context.Context) uintptr {
	s, _ := ctx.Value(parentKey{}).(string)
	if !strings.HasPrefix(s, "win32:") {
		return 0
	}
	h, err := strconv.ParseUint(s[6:], 16, 64)
	if err != nil {
		return 0
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(windows.HWND(h), &pid); err != nil || pid != windows.GetCurrentProcessId() {
		return 0
	}
	return uintptr(h)
}

func launch(ctx context.Context, target string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	verb, _ := windows.UTF16PtrFromString("open")
	return windows.ShellExecute(windows.Handle(owner(ctx)), verb, path, nil, nil, 1)
}

func OpenURL(ctx context.Context, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return errors.New("expected an HTTP or HTTPS URL")
	}
	return launch(ctx, u.String())
}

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
	return launch(ctx, path)
}
