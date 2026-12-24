package icons

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/loissascha/goi"
)

type collection struct {
	fs     fs.FS
	files  map[Name][]directory
	icons  map[Name]*goi.Icon
	assets cache[asset]
}

// NewSet snapshots a map of reusable icons. Nil entries and invalid names
// are ignored. Named previews are immediately available without a worker.
func NewSet(icons map[Name]*goi.Icon) *Set {
	entries := make(map[Name]*goi.Icon, len(icons))
	for n, i := range icons {
		if i != nil && validName(string(n)) {
			entries[n] = i
		}
	}
	s := &Set{load: func() *resolver { return &resolver{name: "custom", custom: &collection{icons: entries}} }}
	s.Reload()
	return s
}

// FromFS indexes SVG and PNG names in a trusted filesystem, including
// embed.FS. Use "." for its root. File contents are decoded on demand.
// With index.theme only listed directories are searched, in size order.
// Otherwise subdirectories are visited lexically and names must be unique.
// Use Chain for inheritance; no other themes or user settings are consulted.
func FromFS(files fs.FS, root string) (*Set, error) {
	if files == nil || !fs.ValidPath(root) {
		return nil, fmt.Errorf("icons: invalid root %q", root)
	}
	sub, err := fs.Sub(files, root)
	if err != nil {
		return nil, err
	}
	return fromFiles(sub, path.Base(root))
}

// FromDir loads a trusted local directory with the same rules as FromFS.
// Symbolic links are followed by os.DirFS when opening files.
func FromDir(dir string) (*Set, error) {
	if dir == "" {
		return nil, errors.New("icons: empty directory")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	return fromFiles(os.DirFS(abs), filepath.Base(abs))
}

func fromFiles(files fs.FS, name string) (*Set, error) {
	if !validName(name) {
		name = "embedded"
	}
	load := func() (*resolver, error) {
		c := &collection{fs: files, files: make(map[Name][]directory)}
		if err := c.index(); err != nil {
			return nil, fmt.Errorf("icons: %s: %w", name, err)
		}
		if len(c.files) == 0 {
			return nil, fmt.Errorf("icons: %s: no SVG or PNG icons", name)
		}
		return &resolver{name: name, custom: c}, nil
	}
	first, err := load()
	if err != nil {
		return nil, err
	}
	s := new(Set)
	s.current.Store(first)
	s.load = func() *resolver {
		r, err := load()
		if err != nil {
			return s.current.Load() // retain the last usable index
		}
		return r
	}
	return s, nil
}

func assetName(filename string) Name {
	ext := path.Ext(filename)
	if ext != ".svg" && ext != ".png" {
		return ""
	}
	name := strings.TrimSuffix(filename, ext)
	if !validName(name) {
		return ""
	}
	return Name(name)
}

func (c *collection) index() error {
	f, err := c.fs.Open("index.theme")
	if errors.Is(err, fs.ErrNotExist) {
		return fs.WalkDir(c.fs, ".", func(file string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			if file == "." {
				return errors.New("expected an icon directory")
			}
			n := assetName(d.Name())
			if n == "" {
				return nil
			}
			if previous := c.files[n]; len(previous) > 0 {
				return fmt.Errorf("duplicate icon %q in %s and %s; use index.theme for variants", n, previous[0].path, file)
			}
			c.files[n] = []directory{{file, 0, 512}}
			return nil
		})
	}
	if err != nil {
		return err
	}
	groups := parseINI(readFile(f, 2<<20))
	head := groups["Icon Theme"]
	if head == nil {
		return errors.New("invalid index.theme")
	}
	for part := range strings.SplitSeq(head["Directories"]+","+head["ScaledDirectories"], ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		lo, hi := groups[part].pixels()
		if !fs.ValidPath(part) || strings.Contains(part, `\`) || hi == 0 {
			return fmt.Errorf("invalid icon directory %q", part)
		}
		entries, err := fs.ReadDir(c.fs, part)
		if err != nil {
			return err
		}
		for _, e := range entries {
			n := assetName(e.Name())
			if e.IsDir() || n == "" {
				continue
			}
			c.files[n] = append(c.files[n], directory{path.Join(part, e.Name()), lo, hi})
		}
	}
	return nil
}

func (c *collection) lookup(source string, n Name, size int) Result {
	if i := c.icons[n]; i != nil {
		return Result{Icon: i, Source: source}
	}
	files := c.files[n]
	if len(files) == 0 {
		return Result{}
	}
	key := asset{string(n), size}
	if v, ok := c.assets.get(key); ok {
		return v
	}
	if len(files) > 1 {
		files = slices.Clone(files)
		slices.SortStableFunc(files, func(a, b directory) int { return a.distance(size) - b.distance(size) })
	}
	for _, file := range files {
		f, err := c.fs.Open(file.path)
		if err != nil {
			continue
		}
		i := decodeAsset(file.path, size, readFile(f, 4<<20))
		if i != nil {
			if strings.HasSuffix(string(n), "-symbolic") {
				i = i.Symbolic()
			}
			return c.assets.put(key, Result{Icon: i, Source: source})
		}
	}
	return c.assets.put(key, Result{})
}

// Chain searches sets in order before applying the usual Lucide fallback.
// Reload refreshes all members. Changes to individual sets also invalidate
// the chain's cached results. Nil members are skipped.
func Chain(sets ...*Set) *Set {
	s := new(Set)
	for _, child := range sets {
		if child == nil {
			continue
		}
		if len(child.sets) > 0 {
			s.sets = append(s.sets, child.sets...)
		} else {
			s.sets = append(s.sets, child)
		}
	}
	s.load = func() *resolver {
		r := &resolver{name: "chain"}
		for _, child := range s.sets {
			r.chain = append(r.chain, child.current.Load())
		}
		return r
	}
	s.current.Store(s.load())
	return s
}

func (s *Set) snapshot() *resolver {
	r := s.current.Load()
	for j, child := range s.sets {
		if r.chain[j] != child.current.Load() {
			s.current.CompareAndSwap(r, s.load())
			return s.current.Load()
		}
	}
	return r
}

// Names returns sorted, distinct names advertised by this collection and
// its parents. This may read directories. Call outside layout. Native
// providers expose the portable catalog; implicit fallbacks are excluded.
func (s *Set) Names() []Name {
	r := s.snapshot()
	if c := r.custom; c != nil {
		// Application sets already have unique keys; avoid a second index.
		out := make([]Name, 0, len(c.icons)+len(c.files))
		for n := range c.icons {
			out = append(out, n)
		}
		for n := range c.files {
			out = append(out, n)
		}
		slices.Sort(out)
		return out
	}
	found := make(map[Name]bool)
	r.names(found)
	out := make([]Name, 0, len(found))
	for n := range found {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

func (r *resolver) names(found map[Name]bool) {
	switch {
	case r.custom != nil:
		for n := range r.custom.icons {
			found[n] = true
		}
		for n := range r.custom.files {
			found[n] = true
		}
	case r.disk != nil:
		d := r.disk
		d.once.Do(d.index)
		for _, l := range d.layers {
			for _, dir := range l.dirs {
				entries, _ := os.ReadDir(dir.path)
				for _, e := range entries {
					if n := assetName(e.Name()); n != "" && !e.IsDir() {
						found[n] = true
					}
				}
			}
		}
	case r.name == "chain":
		for _, child := range r.chain {
			child.names(found)
		}
	default:
		for n := range catalog {
			found[n] = true
		}
	}
}
