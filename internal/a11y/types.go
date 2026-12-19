// Package a11y connects immutable, per-window control snapshots to platform
// accessibility services. Adapters only queue actions; the UI owns widgets.
package a11y

type Node struct {
	ID, Role, Name, Description, Value                            string
	X, Y, Width, Height                                           int32
	Focused, Disabled, Checked, Mixed, ReadOnly, Password, Hidden bool
	Actions                                                       []string
}

type Snapshot struct {
	Title string
	Modal bool
	Nodes []Node
}

type Bridge interface {
	Update(Snapshot)
	Close()
}
