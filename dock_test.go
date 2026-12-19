package goi

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestDockRestore(t *testing.T) {
	panes := []DockPane{{ID: "a", Side: DockLeft}, {ID: "b", Side: DockRight}, {ID: "new", Side: DockLeft}}
	layout := DockLayout{LeftActive: "gone", RightActive: "b", LeftFraction: 2, RightFraction: .37, Panes: []DockPlacement{
		{ID: "gone", Floating: true},
		{ID: "b", Side: DockLeft, Floating: true, Width: 50000, Height: 2},
		{ID: "a", Side: "missing", Hidden: true},
		{ID: "b", Side: DockRight},
	}}
	layout.Reconcile(panes, true)
	if len(layout.Panes) != 3 || layout.LeftActive != "new" || layout.RightActive != "" || layout.LeftFraction != .24 || layout.RightFraction != .37 {
		t.Fatal(layout)
	}
	if p := layout.Panes[0]; p.ID != "b" || !p.Floating || p.Width != 640 || p.Height != 180 {
		t.Fatal(p)
	}
	layout.Show("a")
	if layout.LeftActive != "a" || layout.find("a").Hidden {
		t.Fatal(layout)
	}
	data, err := json.Marshal(layout)
	if err != nil {
		t.Fatal(err)
	}
	var restored DockLayout
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	restored.Reconcile(panes, true)
	if !reflect.DeepEqual(layout, restored) {
		t.Fatal(restored)
	}
	restored.Reconcile(panes, false)
	if restored.find("b").Floating || restored.find("b").Side != DockLeft {
		t.Fatal(restored)
	}
	restored.Move("b", DockRight)
	if restored.RightActive != "b" || restored.find("b").Side != DockRight {
		t.Fatal(restored)
	}
}
