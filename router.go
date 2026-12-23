package goi

import (
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"
)

// Router owns one window's navigation history. Create it once before Run,
// pass it in Options.Router and use it on the window's UI goroutine.
type Router struct {
	// Set these before opening the window. Hash uses #/path on static hosts.
	// Memory keeps navigation private even on the web.
	Hash, Memory bool
	// LinkOrigin opts into native URL delivery from this exact origin,
	// e.g. "myapp://app". The application still authorizes each resource.
	LinkOrigin string
	// Allow can veto an in-app transition. Do not navigate inside the callback.
	Allow func(from, to string) bool

	entries            map[int]*routeEntry
	first, index, last int
	window             *windowState
	web                routeBrowser
	dirty, changed     bool
}

type routeEntry struct {
	location string
	scroll   float32
	focus    string
	state    any
}

type routeBrowser interface {
	link(location string) string
	open(location string)
	write(location string, index int, push bool) bool
	move(delta int) bool
	sync()
	close()
}

// RouteLink draws a button which pushes an application route. With a browser
// router it also supports middle-click, Ctrl/Cmd-click and a link menu.
func (u *UI) RouteLink(id, label, location string, style ...ButtonStyle) bool {
	n := len(u.targets)
	hit := u.Button(id, label, style...)
	if u.window == nil || u.window.router == nil || len(u.targets) <= n {
		return false
	}
	r := u.window.router
	if b := r.web; b != nil {
		loc, ok := routeLocation(location)
		if !ok {
			return false
		}
		u.targets[n].route = loc
		u.ContextMenu(id, []MenuItem{
			{Label: "Open in new tab", Action: func() { b.open(loc) }},
			{Label: "Copy link", Action: func() { u.input.copyText(b.link(loc)) }},
		})
	}
	return hit && r.Push(location)
}

// NewRouter uses initial on native platforms and at the web app's empty
// root. Invalid initial locations fall back to "/".
func NewRouter(initial string) *Router {
	loc, ok := routeLocation(initial)
	if !ok {
		loc = "/"
	}
	return &Router{entries: map[int]*routeEntry{0: {location: loc}}, dirty: true}
}

// Keep paths local and stable across browser URL normalization. Split
// segments before unescaping so an encoded slash stays inside a parameter.
func routeLocation(raw string) (string, bool) {
	if !strings.HasPrefix(raw, "/") ||
		strings.ContainsAny(raw, "\\#\r\n\t") || !utf8.ValidString(raw) {
		return "", false
	}
	u, err := url.ParseRequestURI(raw)
	if err != nil || !utf8.ValidString(u.Path) || strings.Contains(u.EscapedPath(), "//") {
		return "", false
	}
	for part := range strings.SplitSeq(u.EscapedPath(), "/") {
		p, _ := url.PathUnescape(part)
		if p == "." || p == ".." {
			return "", false
		}
	}
	if _, err := url.ParseQuery(u.RawQuery); err != nil {
		return "", false
	}
	// Browsers percent-encode these bytes on assignment. Preserve query
	// order, duplicate keys and existing escapes across reloads.
	const hex = "0123456789ABCDEF"
	var q strings.Builder
	for i := 0; i < len(u.RawQuery); i++ {
		c := u.RawQuery[i]
		if c <= ' ' || c >= 127 || c == '"' || c == '\'' || c == '<' || c == '>' {
			q.WriteByte('%')
			q.WriteByte(hex[c>>4])
			q.WriteByte(hex[c&15])
		} else {
			q.WriteByte(c)
		}
	}
	u.RawQuery = q.String()
	return u.RequestURI(), true
}

// Location returns the escaped application path and query, without a host or mount prefix.
func (r *Router) Location() string { return r.entries[r.index].location }

// Path excludes the query string.
func (r *Router) Path() string {
	path, _, _ := strings.Cut(r.Location(), "?")
	return path
}

// Query returns the first decoded value for key.
func (r *Router) Query(key string) string {
	_, raw, _ := strings.Cut(r.Location(), "?")
	q, _ := url.ParseQuery(raw)
	return q.Get(key)
}

// Match compares whole path segments and captures decoded :name parameters.
func (r *Router) Match(pattern string) (map[string]string, bool) {
	path := r.Path()
	params := make(map[string]string)
	for {
		part, rest, more := strings.Cut(pattern, "/")
		raw, tail, next := strings.Cut(path, "/")
		if more != next {
			return nil, false
		}
		value, _ := url.PathUnescape(raw)
		if name, capture := strings.CutPrefix(part, ":"); capture {
			if _, duplicate := params[name]; name == "" || value == "" || duplicate {
				return nil, false
			}
			params[name] = value
		} else if part != value {
			return nil, false
		}
		if !more {
			return params, true
		}
		pattern, path = rest, tail
	}
}

// Changed reports the first frame and the first frame after navigation.
// Navigation during layout schedules another frame.
func (r *Router) Changed() bool { return r.changed }

// State returns application data retained for this visit (nil initially).
// It stays in memory and is never serialized into the URL.
func (r *Router) State() any         { return r.entries[r.index].state }
func (r *Router) SetState(state any) { r.entries[r.index].state = state }

// Push adds a visit and drops forward history. Invalid, duplicate and
// vetoed destinations return false without changing the route.
func (r *Router) Push(location string) bool { return r.navigate(location, true) }

// OpenURL accepts an external deep link from LinkOrigin. Desktop hosts can
// pass an activation URL here on the UI goroutine or before Run.
func (r *Router) OpenURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil || u.Opaque != "" ||
		u.Fragment != "" || u.Scheme+"://"+u.Host != r.LinkOrigin {
		return false
	}
	return r.Push(u.RequestURI())
}

// Replace updates the current visit without adding a Back step.
func (r *Router) Replace(location string) bool { return r.navigate(location, false) }

func (r *Router) allowed(to string) bool {
	return r.Allow == nil || r.Allow(r.Location(), to)
}

func (r *Router) navigate(raw string, push bool) bool {
	loc, ok := routeLocation(raw)
	if !ok || loc == r.Location() || !r.allowed(loc) {
		return false
	}
	i := r.index
	if push {
		i++
	}
	if r.web != nil && !r.web.write(loc, i, push) {
		return false
	}
	if push {
		r.branch(i)
	}
	if path, _, _ := strings.Cut(loc, "?"); !push && path == r.Path() {
		r.entries[i].location = loc
	} else {
		r.entries[i] = &routeEntry{location: loc}
	}
	r.selectEntry(i)
	return true
}

func (r *Router) branch(i int) {
	if i <= r.last {
		for j := range r.entries {
			if j >= i {
				delete(r.entries, j)
			}
		}
	}
	r.last = i
}

func (r *Router) selectEntry(i int) {
	r.index, r.dirty = i, true
	if r.window != nil {
		Waker{r.window.redraw}.RequestRedraw()
	}
}

// CanBack and CanForward only describe known application history.
func (r *Router) CanBack() bool    { return r.index > r.first }
func (r *Router) CanForward() bool { return r.index < r.last }

// Back and Forward request one step. Browser traversal completes on popstate.
func (r *Router) Back() bool    { return r.CanBack() && r.move(-1) }
func (r *Router) Forward() bool { return r.CanForward() && r.move(1) }

func (r *Router) move(delta int) bool {
	if r.web != nil {
		return r.web.move(delta)
	}
	i := r.index + delta
	if !r.allowed(r.entries[i].location) {
		return false
	}
	r.selectEntry(i)
	return true
}

// History returns a copy for application-controlled native persistence.
func (r *Router) History() (locations []string, current int) {
	if r.web != nil {
		return nil, -1 // browsers don't expose the stack
	}
	for i := 0; i <= r.last; i++ {
		locations = append(locations, r.entries[i].location)
	}
	return locations, r.index
}

// Restore validates a saved history before opening the window.
func (r *Router) Restore(locations []string, current int) bool {
	if r.window != nil || current < 0 || current >= len(locations) {
		return false
	}
	entries := make(map[int]*routeEntry, len(locations))
	for i, raw := range locations {
		loc, ok := routeLocation(raw)
		if !ok {
			return false
		}
		entries[i] = &routeEntry{location: loc}
	}
	r.entries, r.index, r.last, r.dirty = entries, current, len(entries)-1, true
	return true
}

func (s *windowState) attachRouter(r *Router, headless bool) error {
	if r == nil {
		return nil
	}
	if r.window != nil || r.entries == nil {
		return errors.New("goi: use a separate NewRouter for each window")
	}
	if !headless && !r.Memory {
		if err := r.openBrowser(); err != nil {
			return err
		}
	}
	s.router, r.window, r.dirty = r, s, true
	return nil
}

func (s *windowState) detachRouter() {
	if r := s.router; r != nil {
		if r.web != nil {
			r.web.close()
			r.web = nil
			r.entries = map[int]*routeEntry{0: r.entries[r.index]}
			r.first, r.index, r.last = 0, 0, 0
		}
		r.window, s.router = nil, nil
	}
}

func (s *windowState) beginRoute() {
	r := s.router
	if r.web != nil {
		r.web.sync()
	}
	r.changed, r.dirty = r.dirty, false
	entry := r.entries[r.index]
	if s.visit == entry {
		return
	}
	if s.visit != nil {
		s.visit.scroll, s.visit.focus = s.scroll, s.focus
		s.cancelDrag()
		s.wheelMotion = wheelMotion{}
	}
	s.scroll, s.focus = entry.scroll, entry.focus
	s.visit = entry
}
