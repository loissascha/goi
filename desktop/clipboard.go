package desktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/loissascha/goi/internal/fileuri"
)

const clipboardLimit = 64 << 20

// ErrClipboardFormat means that the requested clipboard format is absent.
var ErrClipboardFormat = errors.New("clipboard format unavailable")

// Wayland needs the active window's seat and serial. Other native services
// and the external helper fallback can operate independently of a window.
func clipboard(ctx context.Context, mime string, write bool, data []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(data) > clipboardLimit {
		return nil, errors.New("clipboard exceeds 64 MiB")
	}
	if windowClipboard != nil {
		if b, err, active := windowClipboard(ctx, mime, write, data); active {
			return b, err
		}
	}
	if nativeClipboard != nil {
		return nativeClipboard(ctx, mime, write, data)
	}
	return helperClipboard(ctx, mime, write, data)
}

var nativeClipboard func(context.Context, string, bool, []byte) ([]byte, error)
var windowClipboard func(context.Context, string, bool, []byte) ([]byte, error, bool)

func helperClipboard(ctx context.Context, mime string, write bool, data []byte) ([]byte, error) {
	// Linux helpers fork a selection owner on write. Do not pipe their
	// stderr: it can stay open until another app claims the clipboard.
	var name string
	var args []string
	switch runtime.GOOS {
	case "linux":
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			name = "wl-paste"
			args = []string{"--no-newline", "--type", mime}
			if write {
				name = "wl-copy"
				args = []string{"--type", mime}
			}
		} else {
			if os.Getenv("DISPLAY") == "" {
				return nil, ErrUnavailable
			}
			name = "xclip"
			if mime == "text/plain;charset=utf-8" {
				mime = "UTF8_STRING"
			}
			mode := "-out"
			if write {
				mode = "-in"
			}
			args = []string{"-selection", "clipboard", "-target", mime, mode}
		}
	case "darwin":
		if mime != "text/plain;charset=utf-8" {
			return nil, ErrUnsupported
		}
		name = "/usr/bin/pbpaste"
		if write {
			name = "/usr/bin/pbcopy"
		}
	default:
		return nil, ErrUnsupported
	}
	cmd := exec.CommandContext(ctx, name, args...)
	if cmd.Err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, cmd.Err)
	}
	if write {
		cmd.Stdin = bytes.NewReader(data)
		err := cmd.Run()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(out, clipboardLimit+1))
	if len(b) > clipboardLimit {
		err = errors.New("clipboard exceeds 64 MiB")
	}
	if err != nil {
		_ = cmd.Process.Kill()
	}
	wait := cmd.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	if wait != nil {
		return nil, fmt.Errorf("read clipboard %s: %w", mime, wait)
	}
	return b, nil
}

// ReadText requests UTF-8 text. Run from a worker with a context deadline.
func ReadText(ctx context.Context) (string, error) {
	b, err := clipboard(ctx, "text/plain;charset=utf-8", false, nil)
	if err == nil && !utf8.Valid(b) {
		return "", errors.New("invalid UTF-8 clipboard text")
	}
	return string(b), err
}

// WriteText replaces the clipboard with UTF-8 text.
func WriteText(ctx context.Context, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(text) > clipboardLimit {
		return errors.New("clipboard exceeds 64 MiB")
	}
	if !utf8.ValidString(text) {
		return errors.New("invalid UTF-8 clipboard text")
	}
	_, err := clipboard(ctx, "text/plain;charset=utf-8", true, []byte(text))
	return err
}

// ReadImage requests lossless image/png. Limit untrusted input before decoding.
func ReadImage(ctx context.Context) (image.Image, error) {
	b, err := clipboard(ctx, "image/png", false, nil)
	if err != nil {
		return nil, err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if !validClipboardSize(cfg.Width, cfg.Height) {
		return nil, errors.New("clipboard image too large")
	}
	img, err := png.Decode(bytes.NewReader(b))
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return img, err
}

func validClipboardSize(w, h int) bool {
	return w > 0 && h > 0 && w <= 16384 && h <= 16384 && w*h <= 32<<20
}

// WriteImage publishes image/png. Keep img stable until the call returns.
func WriteImage(ctx context.Context, img image.Image) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if runtime.GOOS != "linux" && nativeClipboard == nil {
		return ErrUnsupported
	}
	if img == nil || !validClipboardSize(img.Bounds().Dx(), img.Bounds().Dy()) {
		return errors.New("invalid clipboard image size")
	}
	var buf clipboardBuffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	_, err := clipboard(ctx, "image/png", true, buf.Bytes())
	return err
}

type clipboardBuffer struct{ bytes.Buffer }

func (b *clipboardBuffer) Write(p []byte) (int, error) {
	if len(p) > clipboardLimit-b.Len() {
		return 0, errors.New("clipboard exceeds 64 MiB")
	}
	return b.Buffer.Write(p)
}

// WriteFiles publishes absolute local file and directory references for copy.
// It never opens, moves or deletes the named files.
func WriteFiles(ctx context.Context, paths []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := fileList(paths)
	if err != nil {
		return err
	}
	_, err = clipboard(ctx, "text/uri-list", true, data)
	return err
}

func fileList(paths []string) ([]byte, error) {
	if len(paths) == 0 || len(paths) > 65536 {
		return nil, errors.New("expected 1 to 65536 clipboard paths")
	}
	var b bytes.Buffer
	for _, path := range paths {
		if !filepath.IsAbs(path) || strings.ContainsRune(path, 0) || !utf8.ValidString(path) {
			return nil, errors.New("expected absolute local path")
		}
		p := filepath.ToSlash(path)
		if runtime.GOOS == "windows" {
			if strings.HasPrefix(p, "//") {
				return nil, errors.New("expected local drive path")
			}
			p = "/" + p
		}
		u := url.URL{Scheme: "file", Path: p}
		b.WriteString(u.String())
		b.WriteString("\r\n")
		if b.Len() > clipboardLimit {
			return nil, errors.New("clipboard exceeds 64 MiB")
		}
	}
	return b.Bytes(), nil
}

// ReadFiles returns local paths from a clipboard file list. Remote or
// malformed entries are ignored. Validate paths before acting on them.
func ReadFiles(ctx context.Context) ([]string, error) {
	b, err := clipboard(ctx, "text/uri-list", false, nil)
	if err != nil {
		return nil, err
	}
	paths := localPaths(b)
	if len(paths) == 0 {
		return nil, ErrClipboardFormat
	}
	return paths, nil
}

func localPaths(data []byte) []string {
	if bytes.Count(data, []byte{'\n'}) > 65536 {
		return nil
	}
	paths := fileuri.List(string(data))
	if runtime.GOOS != "windows" {
		return paths
	}
	out := paths[:0]
	for _, p := range paths {
		if len(p) >= 4 && p[2] == ':' && p[3] == '/' && filepath.IsAbs(p[1:]) {
			out = append(out, filepath.FromSlash(p[1:]))
		}
	}
	return out
}
