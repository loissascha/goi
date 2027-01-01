// Package a11y connects immutable, per-window control snapshots to platform
// accessibility services. Adapters only queue actions; the UI owns widgets.
package a11y

type Node struct {
	Characters []Character `json:"-"`
	// Anchor and Cursor are UTF-8 byte offsets, never populated for passwords.
	Anchor, Cursor                                                int
	Minimum, Maximum, Current, Step                               float64
	ID, Role, Name, Description, Value                            string
	X, Y, Width, Height                                           int32
	Focused, Disabled, Checked, Mixed, ReadOnly, Password, Hidden bool
	Actions                                                       []string
}

// Character bounds are in logical window units, indexed by UTF-8 bytes.
type Character struct {
	Start, End          int
	X, Y, Width, Height int32
}
type Origin struct {
	X, Y  int32
	Scale float32
}

type Snapshot struct {
	Origin Origin `json:"-"`
	Title  string
	Modal  bool
	Nodes  []Node
}

type Bridge interface {
	Update(Snapshot)
	Close()
}
