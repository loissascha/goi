package desktop

import (
	"context"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

func TestClipboardCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ReadImage(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := WriteText(ctx, "x"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestClipboardLive(t *testing.T) {
	if os.Getenv("GOI_CLIPBOARD_LIVE") != "1" {
		t.Skip("requires a disposable desktop clipboard")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.SetNRGBA(1, 1, color.NRGBA{255, 40, 9, 128})
	if err := WriteImage(ctx, img); err != nil {
		t.Fatal(err)
	}
	got, err := ReadImage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds() != img.Bounds() {
		t.Fatal(got.Bounds())
	}
	for y := range 2 {
		for x := range 2 {
			if color.NRGBAModel.Convert(got.At(x, y)) != img.NRGBAAt(x, y) {
				t.Fatal(x, y, got.At(x, y))
			}
		}
	}
	const text = "λ canvas\n"
	if err := WriteText(ctx, text); err != nil {
		t.Fatal(err)
	}
	if v, err := ReadText(ctx); err != nil || v != text {
		t.Fatal(v, err)
	}
	dir := t.TempDir()
	files := []string{filepath.Join(dir, "λ space #%.png"), dir}
	if err := WriteFiles(ctx, files); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadFiles(ctx); err != nil || !slices.Equal(got, files) {
		t.Fatal(got, err)
	}
}

func TestFileClipboardAndRecents(t *testing.T) {
	dir := t.TempDir()
	a, b, c := filepath.Join(dir, "a #λ%"), filepath.Join(dir, "b"), filepath.Join(dir, "c")
	for _, bad := range [][]string{nil, {"relative"}, {a + "\x00"}, {a + "\xff"}} {
		if _, err := fileList(bad); err == nil {
			t.Fatal(bad)
		}
	}
	data, err := fileList([]string{a, b})
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, []byte("# comment\r\nfile://remote/home/name\r\nhttps://example.org/\nfile:///bad%00path")...)
	if got := localPaths(data); !slices.Equal(got, []string{a, b}) {
		t.Fatal(got)
	}
	var r RecentPaths
	if !r.Add(a, 2) || r.Add(a, 2) || r.Add("relative", 2) || !r.Add(b, 2) || !r.Add(a, 2) || !r.Add(c, 2) || !slices.Equal(r, []string{c, a}) {
		t.Fatal(r)
	}
	if !r.Remove(a) || r.Remove(a) || len(r) != 1 {
		t.Fatal(r)
	}
	if runtime.GOOS != "windows" {
		raw, err := fileList([]string{a + "\nfile:///another"})
		if err != nil || !slices.Equal(localPaths(raw), []string{a + "\nfile:///another"}) {
			t.Fatal(string(raw), err)
		}
	}
}

func TestDropFilesEncoding(t *testing.T) {
	paths := []string{`C:\photos\λ 🐦.png`, `D:\work`}
	buf, err := encodeDropFiles(paths)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := decodeDropFiles(buf); err != nil || !slices.Equal(got, paths) {
		t.Fatal(got, err)
	}
	for i := range buf {
		if _, err := decodeDropFiles(buf[:i]); err == nil {
			t.Fatal("accepted truncated data", i)
		}
	}
	buf[0] = 255
	if _, err := decodeDropFiles(buf); err == nil {
		t.Fatal("accepted bad offset")
	}
}

func TestFileFilters(t *testing.T) {
	for _, bad := range []string{"relative", t.TempDir() + "\x00", t.TempDir() + "\xff"} {
		if (FileDialog{InitialDirectory: bad}).validate() == nil {
			t.Fatal(bad)
		}
	}
	for _, ext := range []string{"", "*.png", "png;*", "p/ng", ".jpg"} {
		o := FileDialog{Filters: []FileFilter{{"Images", []string{ext}}}}
		if o.validate() == nil {
			t.Fatal(ext)
		}
	}
	if err := (FileDialog{Filters: []FileFilter{{"Images", []string{"png", "jpg"}}}}).validate(); err != nil {
		t.Fatal(err)
	}
}
