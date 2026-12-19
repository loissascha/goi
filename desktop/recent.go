package desktop

import (
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// RecentPaths is an application-owned, newest-first list of files or
// directories. The zero value is ready to use. It performs no filesystem IO.
type RecentPaths []string

// Add moves an absolute path to the front, keeping at most limit entries.
// A nonpositive limit uses ten. Comparison is lexical and case sensitive.
func (r *RecentPaths) Add(path string, limit int) bool {
	if !filepath.IsAbs(path) || strings.ContainsRune(path, 0) || !utf8.ValidString(path) {
		return false
	}
	if limit <= 0 {
		limit = 10
	}
	path = filepath.Clean(path)
	if len(*r) > 0 && (*r)[0] == path && len(*r) <= limit {
		return false
	}
	r.Remove(path)
	*r = slices.Insert(*r, 0, path)
	if len(*r) > limit {
		*r = slices.Delete(*r, limit, len(*r))
	}
	return true
}

// Remove forgets a path without touching its contents.
func (r *RecentPaths) Remove(path string) bool {
	old := len(*r)
	path = filepath.Clean(path)
	*r = slices.DeleteFunc(*r, func(p string) bool { return p == path })
	return len(*r) != old
}
