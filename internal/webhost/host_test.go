package webhost

import "testing"

type child struct{ hidden, closed int }

func (c *child) Hide()   { c.hidden++ }
func (c *child) Detach() { c.closed++ }

func TestSurfaceLifetime(t *testing.T) {
	a, b := &child{}, &child{}
	r := Registry{a: Visible, b: Clipped}
	r.Finish(false, false)
	if a.hidden != 0 || b.hidden != 1 || b.closed != 0 {
		t.Fatal("clipped child must stay attached")
	}
	r[b] = Visible
	r.Finish(false, true)
	if a.closed != 1 || b.hidden != 2 || len(r) != 1 {
		t.Fatal("removed or obscured child")
	}
	r[b] = Visible
	r.Finish(true, false)
	if b.closed != 1 || len(r) != 0 {
		t.Fatal("shutdown left native children")
	}
}
