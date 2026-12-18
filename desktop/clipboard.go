package desktop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"runtime"
	"unicode/utf8"
)

const clipboardLimit = 64 << 20

// Clipboard operations use the desktop session independently of any window.
// Linux helpers fork a selection owner on write. Do not pipe their stderr:
// an owner can keep that pipe open until another application takes ownership.
func clipboard(ctx context.Context, mime string, write bool, data []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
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
		if mime == "image/png" {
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
		if len(data) > clipboardLimit {
			return nil, errors.New("clipboard exceeds 64 MiB")
		}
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
	if runtime.GOOS != "linux" {
		return ErrUnsupported
	}
	if img == nil || !validClipboardSize(img.Bounds().Dx(), img.Bounds().Dy()) {
		return errors.New("invalid clipboard image size")
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	_, err := clipboard(ctx, "image/png", true, buf.Bytes())
	return err
}
