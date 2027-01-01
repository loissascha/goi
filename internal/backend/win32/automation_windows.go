//go:build !sdl3

package win32

import (
	"slices"
	"strings"
	"sync"
	"unsafe"

	"github.com/loissascha/goi/internal/a11y"
	"golang.org/x/sys/windows"
)

// Each COM interface has its own vtable and shares an IUnknown identity.
// The tree owns one reference per current node. Retain detached providers
// until UI Automation releases them, but reject actions on stale elements.
type automationTree struct {
	mu      sync.Mutex
	hwnd    uintptr
	request func(string, string) bool
	root    *provider
	nodes   []*provider
	next    int32
}
type provider struct {
	tree        *automationTree
	node        a11y.Node
	index, refs int
	runtimeID   int32
	interfaces  [5]comInterface
}
type comInterface struct {
	table *uintptr
	p     *provider
}

const (
	simple = iota
	fragment
	fragmentRoot
	invoke
	toggle
	unavailable = 0x80040201
)

var (
	uia            = windows.NewLazySystemDLL("UIAutomationCore.dll")
	returnProvider = uia.NewProc("UiaReturnRawElementProvider")
	hostProvider   = uia.NewProc("UiaHostProviderFromHwnd")
	raiseEvent     = uia.NewProc("UiaRaiseAutomationEvent")
	oleAuto        = windows.NewLazySystemDLL("oleaut32.dll")
	allocString    = oleAuto.NewProc("SysAllocString")
	makeArray      = oleAuto.NewProc("SafeArrayCreateVector")
	putItem        = oleAuto.NewProc("SafeArrayPutElement")
	toScreen       = user.NewProc("ClientToScreen")
	liveProviders  sync.Map
)

func guid(s string) windows.GUID {
	g, err := windows.GUIDFromString("{" + s + "}")
	if err != nil {
		panic(err)
	}
	return g
}

var providerIDs = []windows.GUID{
	guid("d6dd68d1-86fd-4332-8666-9abedea2d24c"),
	guid("f7063da8-8359-439c-9297-bbc5299a7d87"),
	guid("620ce2a5-ab8f-40a9-86cb-de3c75599b58"),
	guid("54fcb24b-e18e-47a2-b4d3-eccbe77599a2"),
	guid("56d00bd0-c4f4-433c-a836-1a52a57e0892"),
}
var unknownID = guid("00000000-0000-0000-c000-000000000046")

func vtable(methods ...any) *uintptr {
	v := []uintptr{windows.NewCallback(queryInterface), windows.NewCallback(addReference), windows.NewCallback(releaseReference)}
	for _, m := range methods {
		v = append(v, windows.NewCallback(m))
	}
	return &v[0]
}

var providerTables = sync.OnceValue(func() [5]*uintptr {
	return [5]*uintptr{
		vtable(providerOptions, patternProvider, propertyValue, hostRaw),
		vtable(navigateProvider, runtimeID, boundingRect, embeddedRoots, focusProvider, rootProvider),
		vtable(fromPoint, focusedProvider),
		vtable(invokeProvider),
		vtable(invokeProvider, toggleState),
	}
})

func (t *automationTree) makeNode() *provider {
	t.next++
	p := &provider{tree: t, refs: 1, runtimeID: t.next}
	for i, table := range providerTables() {
		p.interfaces[i] = comInterface{table, p}
	}
	liveProviders.Store(p, true)
	return p
}
func (p *provider) ref(i int) *comInterface { p.refs++; return &p.interfaces[i] }
func (p *provider) release() uintptr {
	p.refs--
	if p.refs == 0 {
		liveProviders.Delete(p)
	}
	return uintptr(p.refs)
}
func (p *provider) detach() { p.index = -2; p.node = a11y.Node{}; p.release() }
func (p *provider) supports(i int) bool {
	switch i {
	case simple, fragment:
		return true
	case fragmentRoot:
		return p.index == -1
	case invoke:
		return slices.Contains(p.node.Actions, "activate")
	case toggle:
		return (p.node.Role == "checkbox" || p.node.Role == "switch") && slices.Contains(p.node.Actions, "activate")
	}
	return false
}
func queryInterface(c *comInterface, id *windows.GUID, out **comInterface) uintptr {
	p := c.p
	p.tree.mu.Lock()
	defer p.tree.mu.Unlock()
	*out = nil
	i := slices.Index(providerIDs, *id)
	if *id == unknownID {
		i = simple
	}
	if !p.supports(i) {
		return 0x80004002
	}
	*out = p.ref(i)
	return 0
}
func addReference(c *comInterface) uintptr {
	p := c.p
	p.tree.mu.Lock()
	defer p.tree.mu.Unlock()
	p.refs++
	return uintptr(p.refs)
}
func releaseReference(c *comInterface) uintptr {
	p := c.p
	p.tree.mu.Lock()
	defer p.tree.mu.Unlock()
	return p.release()
}
func providerOptions(_ *comInterface, out *int32) uintptr { *out = 2; return 0 } // ServerSideProvider
func patternProvider(c *comInterface, id int32, out **comInterface) uintptr {
	p := c.p
	p.tree.mu.Lock()
	defer p.tree.mu.Unlock()
	*out = nil
	if id == 10000 && p.supports(invoke) {
		*out = p.ref(invoke)
	}
	if id == 10015 && p.supports(toggle) {
		*out = p.ref(toggle)
	}
	return 0
}

type variant struct {
	kind     uint16
	reserved [3]uint16
	data     [2]uintptr
}

func (v *variant) text(s string) {
	p, err := windows.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", "�"))
	if err != nil {
		return
	}
	v.kind = 8
	v.data[0], _, _ = allocString.Call(uintptr(unsafe.Pointer(p)))
}
func (v *variant) boolean(b bool) {
	v.kind = 11
	if b {
		v.data[0] = 0xffff
	}
}

var controlTypes = map[string]uintptr{"button": 50000, "checkbox": 50002, "switch": 50002, "text": 50004, "textarea": 50004, "radio": 50013, "slider": 50015, "status": 50017, "tabs": 50018, "label": 50020, "frame": 50032}

func propertyValue(c *comInterface, id int32, out *variant) uintptr {
	p := c.p
	p.tree.mu.Lock()
	defer p.tree.mu.Unlock()
	*out = variant{}
	if p.index < -1 {
		return unavailable
	}
	n := p.node
	switch id {
	case 30003:
		out.kind = 3
		out.data[0] = controlTypes[n.Role]
		if out.data[0] == 0 {
			out.data[0] = 50025
		}
	case 30005:
		out.text(n.Name)
	case 30008:
		out.boolean(n.Focused)
	case 30009:
		out.boolean(slices.Contains(n.Actions, "focus"))
	case 30010:
		out.boolean(!n.Disabled)
	case 30011:
		out.text(n.ID)
	case 30013:
		out.text(n.Description)
	case 30016, 30017:
		out.boolean(true)
	case 30019:
		out.boolean(n.Password)
	case 30022:
		out.boolean(n.Hidden)
	case 30024:
		out.text("Goi")
	case 30026:
		if !n.Password {
			out.text(n.Value)
		}
	}
	return 0
}
func hostRaw(c *comInterface, out **comInterface) uintptr {
	*out = nil
	t := c.p.tree
	t.mu.Lock()
	h := t.hwnd
	root := c.p == t.root
	t.mu.Unlock()
	if h != 0 && root {
		hr, _, _ := hostProvider.Call(h, uintptr(unsafe.Pointer(out)))
		return hr
	}
	return 0
}
func navigateProvider(c *comInterface, direction int32, out **comInterface) uintptr {
	p := c.p
	t := p.tree
	t.mu.Lock()
	defer t.mu.Unlock()
	*out = nil
	if p.index < -1 {
		return unavailable
	}
	i := -1
	if p == t.root {
		switch direction {
		case 3:
			i = 0
		case 4:
			i = len(t.nodes) - 1
		}
	} else {
		switch direction {
		case 0:
			*out = t.root.ref(fragment)
		case 1:
			i = p.index + 1
		case 2:
			i = p.index - 1
		}
	}
	if i >= 0 && i < len(t.nodes) {
		*out = t.nodes[i].ref(fragment)
	}
	return 0
}
func runtimeID(c *comInterface, out *uintptr) uintptr {
	*out = 0
	p := c.p
	if p == p.tree.root {
		return 0
	}
	arr, _, _ := makeArray.Call(3, 0, 2) // VT_I4
	if arr == 0 {
		return 0x8007000e
	}
	for i, v := range [2]int32{3, p.runtimeID} { // UiaAppendRuntimeId
		index := int32(i)
		putItem.Call(arr, uintptr(unsafe.Pointer(&index)), uintptr(unsafe.Pointer(&v)))
	}
	*out = arr
	return 0
}
func boundingRect(c *comInterface, out *[4]float64) uintptr {
	p := c.p
	t := p.tree
	t.mu.Lock()
	n, h := p.node, t.hwnd
	t.mu.Unlock()
	if h == 0 {
		return unavailable
	}
	pt := [2]int32{n.X, n.Y}
	toScreen.Call(h, uintptr(unsafe.Pointer(&pt[0])))
	*out = [4]float64{float64(pt[0]), float64(pt[1]), float64(n.Width), float64(n.Height)}
	return 0
}
func embeddedRoots(_ *comInterface, out *uintptr) uintptr { *out = 0; return 0 }
func (p *provider) action(name string) uintptr {
	t := p.tree
	t.mu.Lock()
	id, request := p.node.ID, t.request
	t.mu.Unlock()
	if request == nil || id == "" || !request(id, name) {
		return unavailable
	}
	return 0
}
func focusProvider(c *comInterface) uintptr  { return c.p.action("focus") }
func invokeProvider(c *comInterface) uintptr { return c.p.action("activate") }
func toggleState(c *comInterface, out *int32) uintptr {
	p := c.p
	p.tree.mu.Lock()
	defer p.tree.mu.Unlock()
	*out = 0
	if p.node.Checked {
		*out = 1
	}
	if p.node.Mixed {
		*out = 2
	}
	return 0
}
func rootProvider(c *comInterface, out **comInterface) uintptr {
	t := c.p.tree
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.hwnd == 0 {
		*out = nil
		return unavailable
	}
	*out = t.root.ref(fragmentRoot)
	return 0
}

// NewCallback cannot receive the floating-point coordinates on Win64.
// Return E_NOTIMPL; keyboard traversal uses Navigate and GetFocus.
func fromPoint(_ *comInterface, _, _ uintptr, _ **comInterface) uintptr { return 0x80004001 }
func focusedProvider(c *comInterface, out **comInterface) uintptr {
	t := c.p.tree
	t.mu.Lock()
	defer t.mu.Unlock()
	*out = nil
	for _, p := range t.nodes {
		if p.node.Focused {
			*out = p.ref(fragment)
			break
		}
	}
	return 0
}
func (t *automationTree) provider(wp, lp uintptr) uintptr {
	v, _, _ := returnProvider.Call(t.hwnd, wp, lp, uintptr(unsafe.Pointer(&t.root.interfaces[simple])))
	return v
}
func (t *automationTree) close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.hwnd, t.request = 0, nil
	for _, p := range t.nodes {
		p.detach()
	}
	t.nodes = nil
	t.root.detach()
}
func (w *Window) updateAutomation(scale float32) {
	if w.readerTree == nil {
		t := &automationTree{hwnd: w.hwnd, request: w.Reader.Request}
		t.root = t.makeNode()
		t.root.index = -1
		w.readerTree = t
	}
	t := w.readerTree
	t.mu.Lock()
	t.root.node = a11y.Node{Name: w.Reader.Latest.Title, Role: "frame"}
	old := make(map[string]*provider, len(t.nodes))
	for _, p := range t.nodes {
		old[p.node.ID] = p
	}
	t.nodes = nil
	var focus *provider
	for _, n := range w.Reader.Latest.Nodes {
		if n.Hidden {
			continue
		}
		p := old[n.ID]
		if p == nil {
			p = t.makeNode()
		} else {
			delete(old, n.ID)
		}
		if n.Focused && !p.node.Focused {
			focus = p
		}
		n.X, n.Y = int32(float32(n.X)*scale), int32(float32(n.Y)*scale)+int32(w.Top())
		n.Width, n.Height = int32(float32(n.Width)*scale), int32(float32(n.Height)*scale)
		p.index, p.node = len(t.nodes), n
		t.nodes = append(t.nodes, p)
	}
	for _, p := range old {
		p.detach()
	}
	t.mu.Unlock()
	if focus != nil {
		raiseEvent.Call(uintptr(unsafe.Pointer(&focus.interfaces[simple])), 20005)
	}
}
