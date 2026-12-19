package fileuri

import (
	"bytes"
	"errors"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"
)

const GNOME = "x-special/gnome-copied-files"

// GNOMECopy is the alternate selection format used by GNOME file managers.
func GNOMECopy(data []byte) []byte {
	list := bytes.ReplaceAll(bytes.TrimSuffix(data, []byte("\r\n")), []byte("\r\n"), []byte("\n"))
	return append([]byte("copy\n"), list...)
}

// Encode snapshots local references in text/uri-list format.
func Encode(paths []string, limit int) ([]byte, error) {
	if len(paths) == 0 || len(paths) > 65536 {
		return nil, errors.New("expected 1 to 65536 paths")
	}
	var b bytes.Buffer
	for _, path := range paths {
		if len(path) > limit-b.Len() || !filepath.IsAbs(path) || strings.ContainsRune(path, 0) || !utf8.ValidString(path) {
			return nil, errors.New("expected absolute local path within transfer limit")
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
		if b.Len() > limit {
			return nil, errors.New("file list exceeds transfer limit")
		}
	}
	return b.Bytes(), nil
}
