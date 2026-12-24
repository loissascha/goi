// Package icons resolves platform and freedesktop icons with Lucide fallbacks.
// Construct a Set outside layout. Use Preview in frames and Resolve on workers.
package icons

import (
	"container/list"
	"context"
	"math"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/loissascha/goi"
	"github.com/loissascha/goi/icons/lucide"
	"github.com/loissascha/goi/theme"
)

// Request identifies an icon. Use one of Name, Path, MIME or App.
// A MIME hint can accompany a Path. MIME also accepts a dotted extension.
// Supply Directory for known folders to avoid a stat and get a folder placeholder.
// App is a desktop entry ID, bundle ID, package name or executable path.
type Request struct {
	Name            Name
	Path, MIME, App string
	Directory       bool
	Size            int     // logical pixels, default 24
	Scale           float32 // display scale, default 1
}

// Result describes the actual source, including inherited themes and fallback.
type Result struct {
	Icon    *goi.Icon
	Source  string
	Pending bool
}

// Set is safe for concurrent lookup. Each reload replaces the cache generation.
type Set struct {
	current atomic.Pointer[resolver]
	load    func() *resolver
	sets    []*Set
}

// System uses the desktop icon theme or the native system provider.
func System() *Set { return Open("system") }

// Lucide uses only bundled symbols.
func Lucide() *Set { return Open("lucide") }

// Open selects system, lucide or an installed freedesktop theme.
func Open(name string) *Set { return newSet(func() string { return name }) }

// Global follows appearance.toml. Invalid settings and unavailable theme
// recommendations fall back to System.
func Global() *Set {
	return newSet(func() string {
		name, err := theme.IconTheme()
		if err != nil || (name != "" && name != "system" && name != "lucide" && !installed(name, roots())) {
			return "system"
		}
		return name
	})
}

func newSet(selectTheme func() string) *Set {
	s := &Set{load: func() *resolver {
		name := selectTheme()
		if name == "" {
			name = "system"
		}
		r := &resolver{name: name}
		if name == "system" && desktopTheme != nil {
			name = desktopTheme()
		}
		if name != "system" && name != "lucide" && validName(name) {
			r.disk = newDisk(name, roots())
		}
		return r
	}}
	s.Reload()
	return s
}

// Reload rereads preferences and invalidates positive and negative results.
// Call outside frame layout, e.g. after changing icon themes.
func (s *Set) Reload() {
	for _, child := range s.sets {
		child.Reload()
	}
	s.current.Store(s.load())
}

var watchTheme func(context.Context, func())

// Watch follows Linux desktop icon changes on a worker and requests redraws.
// Call once per window and call the returned stop function when it closes.
// Explicit theme selections and platforms without a watcher are unaffected.
func (s *Set) Watch(w goi.Waker) func() {
	if len(s.sets) > 0 {
		var stops []func()
		for _, child := range s.sets {
			stops = append(stops, child.Watch(w))
		}
		return func() {
			for _, stop := range stops {
				stop()
			}
		}
	}
	if watchTheme == nil || s.Name() != "system" || s.current.Load().custom != nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(context.Background())
	last := s.current.Load()
	go watchTheme(ctx, func() {
		old := s.current.Load()
		if old.name != "system" {
			return
		}
		name := desktopTheme()
		if ctx.Err() != nil {
			return
		}
		if old.disk == nil || old.disk.name != name {
			s.current.CompareAndSwap(old, &resolver{name: "system", disk: newDisk(name, roots())})
		}
		if current := s.current.Load(); current != last {
			last = current
			w.RequestRedraw()
		}
	})
	return cancel
}

// Name returns the selection, including "system" for desktop-managed sets.
// Result.Source identifies the provider that supplied an individual icon.
func (s *Set) Name() string { return s.current.Load().name }

// ThemeName returns the active freedesktop theme for a desktop-managed
// collection, or Name for collections without a disk theme.
func (s *Set) ThemeName() string {
	r := s.current.Load()
	if r.disk != nil {
		return r.disk.name
	}
	return r.name
}

// Lookup resolves a semantic name synchronously at the requested pixel size.
func (s *Set) Lookup(name Name, size int) *goi.Icon {
	return s.Resolve(Request{Name: name, Size: size}).Icon
}

// File resolves an individual file or directory synchronously.
func (s *Set) File(path string, size int) *goi.Icon {
	return s.Resolve(Request{Path: path, Size: size}).Icon
}

// FileType resolves a MIME type or dotted extension without opening a file.
func (s *Set) FileType(mimeType string, size int) *goi.Icon {
	return s.Resolve(Request{MIME: mimeType, Size: size}).Icon
}

// Application resolves a platform application identifier synchronously.
func (s *Set) Application(id string, size int) *goi.Icon {
	return s.Resolve(Request{App: id, Size: size}).Icon
}

// Volume resolves a mounted volume synchronously.
func (s *Set) Volume(path string, size int) *goi.Icon {
	return s.Resolve(Request{Name: Drive, Path: path, Directory: true, Size: size}).Icon
}

// SpecialFolder resolves known user directories and ordinary folders.
func (s *Set) SpecialFolder(path string, size int) *goi.Icon {
	return s.Resolve(Request{Path: path, Directory: true, Size: size}).Icon
}

func (q Request) normalized() Request {
	if q.Size <= 0 {
		q.Size = 24
	}
	if !(q.Scale > 0) {
		q.Scale = 1
	}
	q.Size = int(math.Ceil(min(512, float64(q.Size)*float64(q.Scale))))
	q.Scale = 1
	return q
}

func (q Request) fallback() Result {
	name := q.Name
	if name == "" {
		switch {
		case q.App != "":
			name = Application
		case q.Directory:
			name = Folder
		case q.MIME != "":
			name = generic(q.MIME)
		}
	}
	i := catalog[name].icon
	if i == nil {
		i = lucide.File
	}
	return Result{Icon: i, Source: "lucide"}
}

// Resolve may access files or native services on a cache miss.
func (s *Set) Resolve(q Request) Result {
	r := s.snapshot()
	q = q.normalized()
	if v, ok := r.cache.get(q); ok {
		return v
	}
	return r.cache.put(q, r.resolve(q))
}

// Preview never performs I/O on the calling thread. On a miss it returns
// a placeholder and wakes the window after resolution. Requery on redraw.
func (s *Set) Preview(q Request, w goi.Waker) Result {
	r := s.snapshot()
	q = q.normalized()
	if v, ok := r.cache.get(q); ok {
		return v
	}
	if q.Path == "" && q.MIME == "" && q.App == "" {
		if r.custom != nil && r.custom.fs == nil || r.custom == nil && r.name == "lucide" {
			return r.resolve(q)
		}
	}
	r.mu.Lock()
	if r.pending == nil {
		r.pending = make(map[Request][]goi.Waker)
	}
	ws, exists := r.pending[q]
	if !exists && len(r.pending) >= 128 {
		// The next completion frees a slot; retry visible requests then.
		q0 := r.queue[0]
		r.pending[q0] = addWaker(r.pending[q0], w)
	} else {
		r.pending[q] = addWaker(ws, w)
		if !exists {
			r.queue = append(r.queue, q)
			if len(r.pending) == 1 {
				go r.run()
			}
		}
	}
	r.mu.Unlock()
	v := q.fallback()
	v.Pending = true
	return v
}

func addWaker(ws []goi.Waker, w goi.Waker) []goi.Waker {
	for _, old := range ws {
		if old == w {
			return ws
		}
	}
	return append(ws, w)
}

type resolver struct {
	name    string
	disk    *diskTheme
	custom  *collection
	chain   []*resolver
	cache   cache[Request]
	mu      sync.Mutex
	queue   []Request
	pending map[Request][]goi.Waker
}

func (r *resolver) run() {
	for {
		r.mu.Lock()
		q := r.queue[0]
		r.mu.Unlock()
		if _, ok := r.cache.get(q); !ok {
			r.cache.put(q, r.resolve(q))
		}
		r.mu.Lock()
		ws := r.pending[q]
		delete(r.pending, q)
		r.queue[0] = Request{}
		r.queue = r.queue[1:]
		done := len(r.queue) == 0
		r.mu.Unlock()
		for _, w := range ws {
			w.RequestRedraw()
		}
		if done {
			return
		}
	}
}

// Platform files register only the services available in this build.
var desktopTheme func() string
var native func(Request) *goi.Icon

func (r *resolver) resolve(q Request) Result {
	if q.Path != "" && !q.Directory && !strings.Contains(q.Path, "://") {
		if info, err := os.Stat(q.Path); err == nil {
			q.Directory = info.IsDir()
		}
	}
	if q.App != "" {
		q.Name = Application
	} else if q.Directory {
		if q.Name == "" {
			q.Name = specialFolder(q.Path)
		}
	} else {
		if q.MIME == "" && q.Path != "" {
			q.MIME = filepath.Ext(q.Path)
		}
		if strings.HasPrefix(q.MIME, ".") {
			q.MIME = mediaType(q.MIME)
		}
		q.MIME, _, _ = strings.Cut(q.MIME, ";")
		q.MIME = strings.ToLower(strings.TrimSpace(q.MIME))
		if q.Name == "" {
			q.Name = generic(q.MIME)
		}
	}
	if result := r.find(q); result.Icon != nil {
		return result
	}
	return q.fallback()
}

// Only report genuine hits here. A placeholder must never hide an icon
// supplied by a later member of a chain.
func (r *resolver) find(q Request) Result {
	if r.custom != nil {
		return lookupRequest(q, func(name string) Result { return r.custom.lookup(r.name, Name(name), q.Size) }, false)
	}
	for _, child := range r.chain {
		if result := child.find(q); result.Icon != nil {
			return result
		}
	}
	if r.name == "lucide" && catalog[q.Name].icon != nil {
		return q.fallback()
	}
	if r.name == "system" && native != nil {
		if i := native(q); i != nil {
			return Result{Icon: i, Source: "system"}
		}
	}
	if r.disk != nil {
		return lookupRequest(q, func(name string) Result { return r.disk.lookup(name, q.Size) }, true)
	}
	return Result{}
}

func mediaType(ext string) string {
	if m := mime.TypeByExtension(ext); m != "" {
		return m
	}
	// Platforms without a system MIME database.
	switch strings.ToLower(ext) {
	case ".pdf":
		return "application/pdf"
	case ".mp3":
		return "audio/mpeg"
	case ".flac":
		return "audio/flac"
	case ".wav":
		return "audio/wav"
	case ".mp4":
		return "video/mp4"
	case ".mkv":
		return "video/x-matroska"
	case ".zip":
		return "application/zip"
	case ".gz":
		return "application/gzip"
	case ".go":
		return "text/x-go"
	case ".py":
		return "text/x-python"
	case ".exe":
		return "application/x-msdownload"
	}
	return ""
}

func specialFolder(path string) Name {
	if path != "" {
		if path == filepath.Dir(path) {
			return Drive
		}
		if home, err := os.UserHomeDir(); err == nil {
			if path == home {
				return Home
			}
			if filepath.Dir(path) == home {
				switch filepath.Base(path) {
				case "Downloads":
					return Downloads
				case "Pictures":
					return Pictures
				case "Music":
					return Music
				case "Videos":
					return Videos
				case "Desktop":
					return Desktop
				case "Documents":
					return Documents
				}
			}
		}
	}
	return Folder
}

// Keep both request and theme asset caches bounded. No I/O under cache locks.
type cache[K comparable] struct {
	mu    sync.Mutex
	index map[K]*list.Element
	order list.List
	cost  int
	// Many file paths can reference one decoded theme asset. Charge its
	// pixels once, until the last path leaves this cache.
	refs map[*goi.Icon]reference
}
type reference struct{ count, cost int }
type entry[K comparable] struct {
	key    K
	result Result
	cost   int
}

func (c *cache[K]) get(k K) (Result, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.index[k]; e != nil {
		c.order.MoveToFront(e)
		return e.Value.(entry[K]).result, true
	}
	return Result{}, false
}
func (c *cache[K]) put(k K, v Result) Result {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.index[k]; e != nil {
		return e.Value.(entry[K]).result
	}
	if c.index == nil {
		c.index = make(map[K]*list.Element)
	}
	cost := 0
	if v.Icon != nil && v.Source != "lucide" {
		switch key := any(k).(type) {
		case Request:
			cost = key.Size * key.Size * 8
			if c.refs == nil {
				c.refs = make(map[*goi.Icon]reference)
			}
			ref := c.refs[v.Icon]
			if ref.count == 0 {
				ref.cost = cost
			}
			ref.count++
			c.refs[v.Icon] = ref
			cost = ref.cost
		case asset:
			cost = key.size * key.size * 8
		}
	}
	c.index[k] = c.order.PushFront(entry[K]{k, v, cost})
	if c.refs[v.Icon].count <= 1 {
		c.cost += cost
	}
	for c.order.Len() > 512 || c.cost > 32<<20 {
		last := c.order.Remove(c.order.Back()).(entry[K])
		delete(c.index, last.key)
		if ref := c.refs[last.result.Icon]; ref.count > 1 {
			ref.count--
			c.refs[last.result.Icon] = ref
		} else {
			delete(c.refs, last.result.Icon)
			c.cost -= last.cost
		}
	}
	return v
}
