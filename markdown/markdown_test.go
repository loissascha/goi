package markdown

import (
	"strings"
	"testing"
)

func TestGFM(t *testing.T) {
	d := Parse("# Title\n# Title\n\n*one* **two** ~~three~~ `four` &amp; [five](file:secret)\n\n- [x] done\n\n| A | B |\n|---|---|\n| 1 | 2 |\n\n![alt](https://example.org)\n\n<script>bad()</script>\n")
	if h := d.Contents(); len(h) != 2 || h[1].Anchor != "title-1" {
		t.Fatal(h)
	}
	for _, s := range []string{"one two three four & five", "[x] done", "A\tB\n1\t2", "alt"} {
		if !strings.Contains(d.Text(), s) {
			t.Error(d.Text(), s)
		}
	}
	if strings.Contains(d.Text(), "bad") || strings.Contains(d.Text(), "secret") {
		t.Fatal(d.Text())
	}
	if Parse("<div>raw</div>", Options{HTML: func(string) string { return "ok" }}).Text() != "ok" {
		t.Fatal("HTML policy")
	}
}
func FuzzParse(f *testing.F) {
	for _, s := range []string{"```go\n[", "[x](<bad", "\xff\x00", strings.Repeat("> ", 200) + "x"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) { Parse(s) })
}
func BenchmarkParse(b *testing.B) {
	s := strings.Repeat("A **bold** paragraph.\n\n", 10000)
	b.ReportAllocs()
	for b.Loop() {
		Parse(s)
	}
}
