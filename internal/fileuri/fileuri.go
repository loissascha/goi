// Package fileuri decodes local file references shared by portals and drops.
package fileuri

import (
	"net/url"
	"strings"
	"unicode/utf8"
)

func Path(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" || u.User != nil ||
		(u.Host != "" && !strings.EqualFold(u.Host, "localhost")) ||
		!strings.HasPrefix(u.Path, "/") || strings.ContainsRune(u.Path, 0) ||
		!utf8.ValidString(u.Path) || u.RawQuery != "" || u.Fragment != "" {
		return "", false
	}
	return u.Path, true
}

// List keeps local paths from a text/uri-list drop, ignoring comments,
// remote resources and malformed entries.
func List(data string) []string {
	var paths []string
	for line := range strings.SplitSeq(data, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if path, ok := Path(line); ok {
			paths = append(paths, path)
		}
	}
	return paths
}
