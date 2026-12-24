package icons

import (
	"bytes"
	"image"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/theme"
	"golang.org/x/image/draw"
)

var systemRoots func() []string

func roots() []string {
	var dirs []string
	if dir, err := theme.Dir(); err == nil {
		dirs = append(dirs, filepath.Join(dir, "icons"))
	}
	if systemRoots != nil {
		dirs = append(dirs, systemRoots()...)
	}
	return dirs
}

func validName(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, "/\\:\x00") && filepath.IsLocal(s)
}

func installed(name string, dirs []string) bool {
	if !validName(name) {
		return false
	}
	for _, root := range dirs {
		if regular(filepath.Join(root, name, "index.theme")) {
			return true
		}
	}
	return false
}

// Themes lists installed indexed themes in search order-independent spelling.
func Themes() []string {
	var names []string
	for _, dir := range roots() {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if _, err := os.Stat(filepath.Join(dir, e.Name(), "index.theme")); err == nil {
				names = append(names, e.Name())
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func read(path string, limit int64) []byte {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	return readFile(f, limit)
}

func readFile(f fs.File, limit int64) []byte {
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil
	}
	return data
}

type section map[string]string

func ini(path string) map[string]section {
	return parseINI(read(path, 2<<20))
}

func parseINI(data []byte) map[string]section {
	if data == nil {
		return nil
	}
	all := make(map[string]section)
	var group section
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			group = section{}
			all[line[1:len(line)-1]] = group
		} else if group != nil && !strings.HasPrefix(line, "#") {
			if k, v, ok := strings.Cut(line, "="); ok {
				group[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
		}
	}
	return all
}
func (g section) number(key string, fallback int) int {
	if g[key] == "" {
		return fallback
	}
	n, err := strconv.Atoi(g[key])
	if err != nil || n < 0 || n > 16384 {
		return fallback
	}
	return n
}

type directory struct {
	path      string
	low, high int
}

func (d directory) distance(size int) int { return max(0, d.low-size, size-d.high) }

func (g section) pixels() (int, int) {
	size, scale := g.number("Size", 0), max(1, g.number("Scale", 1))
	if size == 0 {
		return 0, 0
	}
	lo, hi := size, size
	switch g["Type"] {
	case "Fixed":
	case "Scalable":
		lo, hi = g.number("MinSize", size), g.number("MaxSize", size)
	default:
		threshold := g.number("Threshold", 2)
		lo, hi = size-threshold, size+threshold
	}
	return lo * scale, hi * scale
}

type layer struct {
	name string
	dirs []directory
}
type asset struct {
	name string
	size int
}
type diskTheme struct {
	name    string
	roots   []string
	once    sync.Once
	layers  []layer
	assets  cache[asset]
	orderMu sync.Mutex
	ordered []layer
	size    int
}

func newDisk(name string, roots []string) *diskTheme { return &diskTheme{name: name, roots: roots} }

func (d *diskTheme) index() {
	visited := map[string]bool{}
	var visit func(string)
	visit = func(name string) {
		if !validName(name) || visited[name] || len(visited) >= 64 {
			return
		}
		visited[name] = true
		var groups map[string]section
		var bases []string
		for _, root := range d.roots {
			base := filepath.Join(root, name)
			if st, err := os.Stat(base); err != nil || !st.IsDir() {
				continue
			}
			bases = append(bases, base)
			if groups == nil {
				groups = ini(filepath.Join(base, "index.theme"))
			}
		}
		head := groups["Icon Theme"]
		l := layer{name: name}
		for part := range strings.SplitSeq(head["Directories"]+","+head["ScaledDirectories"], ",") {
			part = strings.TrimSpace(part)
			if !filepath.IsLocal(part) || part == "." {
				continue
			}
			lo, hi := groups[part].pixels()
			if hi == 0 {
				continue
			}
			for _, base := range bases {
				path := filepath.Join(base, part)
				if st, err := os.Stat(path); err == nil && st.IsDir() {
					l.dirs = append(l.dirs, directory{path, lo, hi})
				}
			}
		}
		if len(l.dirs) > 0 {
			d.layers = append(d.layers, l)
		}
		for parent := range strings.SplitSeq(head["Inherits"], ",") {
			visit(strings.TrimSpace(parent))
		}
	}
	visit(d.name)
	visit("hicolor")
	loose := layer{name: "unindexed"}
	for _, root := range d.roots {
		loose.dirs = append(loose.dirs, directory{root, 0, 512})
	}
	d.layers = append(d.layers, loose)
}

// Reuse the directory order for a batch of same-size file icons.
func (d *diskTheme) bySize(size int) []layer {
	d.once.Do(d.index)
	d.orderMu.Lock()
	defer d.orderMu.Unlock()
	if d.size != size {
		d.ordered = slices.Clone(d.layers)
		for i, l := range d.ordered {
			dirs := slices.Clone(l.dirs)
			slices.SortStableFunc(dirs, func(a, b directory) int { return a.distance(size) - b.distance(size) })
			d.ordered[i].dirs = dirs
		}
		d.size = size
	}
	return d.ordered
}

func (d *diskTheme) lookup(name string, size int) Result {
	if !validName(name) {
		return Result{}
	}
	key := asset{name, size}
	if v, ok := d.assets.get(key); ok {
		return v
	}
	for _, l := range d.bySize(size) {
		for _, dir := range l.dirs {
			for _, ext := range []string{".png", ".svg"} {
				path := filepath.Join(dir.path, name+ext)
				if icon := loadAsset(path, size); icon != nil {
					if strings.HasSuffix(name, "-symbolic") {
						icon = icon.Symbolic()
					}
					return d.assets.put(key, Result{Icon: icon, Source: l.name})
				}
			}
		}
	}
	return d.assets.put(key, Result{})
}

var complexSVG func([]byte, int) *goi.Icon

func loadAsset(path string, size int) *goi.Icon {
	return decodeAsset(path, size, read(path, 4<<20))
}

func decodeAsset(path string, size int, data []byte) *goi.Icon {
	if len(data) == 0 {
		return nil
	}
	if strings.HasSuffix(path, ".svg") {
		if complexSVG != nil && !bytes.Contains(data, []byte("currentColor")) {
			if i := complexSVG(data, size); i != nil {
				return i
			}
		}
		i, _ := goi.NewSVGIcon(data)
		return i
	}
	c, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || c.Width > 2048 || c.Height > 2048 {
		return nil
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	if side := max(c.Width, c.Height); side > size {
		dst := image.NewNRGBA(image.Rect(0, 0, max(1, c.Width*size/side), max(1, c.Height*size/side)))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
		img = dst
	}
	i, _ := goi.NewImageIcon(img)
	return i
}

func lookupRequest(q Request, lookup func(string) Result, desktop bool) Result {
	if q.App != "" || desktop && strings.HasSuffix(q.Path, ".desktop") && regular(q.Path) {
		id := q.App
		if id == "" {
			id = q.Path
		}
		if desktop && desktopIcon != nil {
			name := desktopIcon(id)
			// Only explicit application requests can load an arbitrary path.
			if q.App != "" && filepath.IsAbs(name) && (filepath.Ext(name) == ".png" || filepath.Ext(name) == ".svg") && regular(name) {
				if icon := loadAsset(name, q.Size); icon != nil {
					return Result{Icon: icon, Source: "desktop entry"}
				}
			}
			if v := lookup(name); v.Icon != nil {
				return v
			}
		}
		if v := lookup(strings.TrimSuffix(filepath.Base(id), ".desktop")); v.Icon != nil {
			return v
		}
	}
	if q.MIME != "" {
		if desktop && mimeIcon != nil {
			if v := lookup(mimeIcon(q.MIME, false)); v.Icon != nil {
				return v
			}
		}
		if v := lookup(strings.ReplaceAll(q.MIME, "/", "-")); v.Icon != nil {
			return v
		}
		if desktop && mimeIcon != nil {
			if v := lookup(mimeIcon(q.MIME, true)); v.Icon != nil {
				return v
			}
		}
	}
	name := string(q.Name)
	if v := lookup(name); v.Icon != nil {
		return v
	}
	if v := lookup(name + "-symbolic"); v.Icon != nil {
		return v
	}
	if q.Directory && q.Name != Folder {
		return lookup(string(Folder))
	}
	if q.Path != "" || q.MIME != "" {
		return lookup(string(File))
	}
	return Result{}
}

var desktopIcon func(string) string

func regular(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Mode().IsRegular()
}

var mimeIcon func(string, bool) string
