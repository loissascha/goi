package a11y

// Desktop is owned by a single native window. Only the window thread
// reads Latest. Native actions go through the validated request queue.
type Desktop struct {
	Latest  Snapshot
	Request func(string, string) bool
}

func (d *Desktop) Update(s Snapshot) { d.Latest = s }
func (d *Desktop) Close()            { d.Latest = Snapshot{} }
