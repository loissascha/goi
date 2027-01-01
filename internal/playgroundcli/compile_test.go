package playgroundcli

import (
	"strings"
	"testing"
)

func TestCompile(t *testing.T) {
	for _, s := range examples {
		if _, err := compile(s, nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []string{
		`u.Label(`, `go u.Label("x")`, `os.Exit(1)`, `for {}`, `x := u.Columns(0)`,
		`x := u.Columns(1000000000)`, `x := u.Split(goi.Flex(0))`, `x := u.Split(goi.Fixed(-1))`,
		`x := u.Columns(1); x[1].Label("oops")`,
		`x := u.Columns(1); y := x[0].Columns(1); u.Label("end"); y[0].Label("oops")`,
		`u.Button("x","a"); u.Button("x","b")`,
		`var b bool; u.Tabs("t", []string{"a"}, &b)`,
		`u.Checkbox("check","name",&missing)`,
		`u.Label()`, `u.Label("a", "b")`, strings.Repeat(" ", maxSource+1),
	} {
		if _, err := compile(s, nil); err == nil {
			t.Errorf("accepted %.80q", s)
		}
	}
}

func BenchmarkEdit(b *testing.B) {
	for name, extra := range map[string]string{"default": "", "large": strings.Repeat("\nu.Label(\"Hello\")", 1500)} {
		b.Run(name, func(b *testing.B) {
			d := draft{source: examples[0] + extra}
			d.update()
			if d.err != nil {
				b.Fatal(d.err)
			}
			for b.Loop() {
				d.update()
			}
		})
	}
}
