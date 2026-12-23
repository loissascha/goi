package goi

import (
	"errors"
	"strings"
	"syscall/js"
)

// Only the frame callback commits browser input. In particular popstate
// must not invoke application guards from a JavaScript event callback.
type browserRoutes struct {
	r                 *Router
	history, location js.Value
	base              string
	listener          js.Func
	pending, moving   bool
}

func (r *Router) openBrowser() error {
	g := js.Global()
	b := &browserRoutes{r: r, history: g.Get("history"), location: g.Get("location"), base: "/"}
	if !b.history.Truthy() || !b.location.Truthy() {
		return nil
	}
	if !r.Hash && g.Get("document").Call("querySelector", "base[href]").Truthy() {
		b.base = g.Get("URL").New(g.Get("document").Get("baseURI")).Get("pathname").String()
		if !strings.HasSuffix(b.base, "/") {
			return errors.New("goi: router base must end in /")
		}
	}
	loc, ok := b.read()
	if !ok {
		return errors.New("goi: invalid location or outside router base")
	}
	i, known := b.position()
	if !known && loc == "/" {
		loc = r.Location()
	}
	if !b.write(loc, i, false) {
		return errors.New("goi: cannot initialize browser history")
	}
	r.entries = map[int]*routeEntry{i: {location: loc}}
	r.index, r.last, r.web = i, i, b
	b.listener = js.FuncOf(func(js.Value, []js.Value) any {
		b.pending = true
		if r.window != nil {
			Waker{r.window.redraw}.RequestRedraw()
		}
		return nil
	})
	g.Call("addEventListener", "popstate", b.listener)
	if r.Hash {
		g.Call("addEventListener", "hashchange", b.listener)
	}
	return nil
}

func (b *browserRoutes) close() {
	js.Global().Call("removeEventListener", "popstate", b.listener)
	js.Global().Call("removeEventListener", "hashchange", b.listener)
	b.listener.Release()
}

func (b *browserRoutes) read() (string, bool) {
	if b.r.Hash {
		raw := strings.TrimPrefix(b.location.Get("hash").String(), "#")
		if raw == "" {
			raw = "/"
		}
		return routeLocation(raw)
	}
	path, ok := strings.CutPrefix(b.location.Get("pathname").String(), b.base)
	if !ok {
		return "", false
	}
	if path == "index.html" {
		path = ""
	}
	return routeLocation("/" + path + b.location.Get("search").String())
}

func (b *browserRoutes) position() (int, bool) {
	state := b.history.Get("state")
	if state.Type() == js.TypeObject {
		if n := state.Get("goiIndex"); n.Type() == js.TypeNumber && n.Float() >= 0 &&
			n.Float() < 1<<30 && float64(n.Int()) == n.Float() {
			return n.Int(), true
		}
	}
	return 0, false
}

func (b *browserRoutes) link(loc string) string {
	href := b.base + loc[1:]
	if b.r.Hash {
		href = b.location.Get("pathname").String() + b.location.Get("search").String() + "#" + loc
	}
	return b.location.Get("origin").String() + href
}

func (b *browserRoutes) open(loc string) {
	js.Global().Call("open", b.link(loc), "_blank", "noopener")
}

// History mutations can throw (sandbox, rate limit, disabled APIs).
func (b *browserRoutes) write(loc string, i int, push bool) (ok bool) {
	if b.pending || b.moving {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	method := "replaceState"
	if push {
		method = "pushState"
	}
	b.history.Call(method, map[string]any{"goiIndex": i}, "", b.link(loc))
	// Browsers cap session history (often at 50 visits). Do not issue
	// history.go(-1) for an evicted entry: it would never fire popstate.
	if first := i + 1 - b.history.Get("length").Int(); first > b.r.first {
		b.r.first = first
		for j := range b.r.entries {
			if j < first {
				delete(b.r.entries, j)
			}
		}
	}
	return true
}

func (b *browserRoutes) move(delta int) (ok bool) {
	if b.pending || b.moving {
		return false
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	b.history.Call("go", delta)
	b.moving = true
	return true
}

func (b *browserRoutes) sync() {
	if !b.pending {
		return
	}
	b.pending, b.moving = false, false
	r := b.r
	loc, valid := b.read()
	i, known := b.position()
	if known && i == r.index && loc == r.Location() {
		return
	}
	if !valid || known && i < r.index && r.window.dismissBack() || !r.allowed(loc) {
		if known && i != r.index && b.move(r.index-i) {
			return
		}
		b.write(r.Location(), r.index, false)
		return
	}
	if !known { // e.g. a manually edited fragment
		i = r.index + 1
		if !b.write(loc, i, false) {
			return
		}
		r.branch(i)
	}
	if e := r.entries[i]; e == nil || e.location != loc {
		r.entries[i] = &routeEntry{location: loc}
	}
	r.last = max(i, r.last)
	r.selectEntry(i)
}
