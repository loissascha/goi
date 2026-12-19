package goi

import "testing"

func TestColorConversions(t *testing.T) {
	for _, s := range []string{"#f80", "F8A4", "01abcd", "#ABCDEF00", " ff8800cc "} {
		c, err := ParseHex(s)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := ParseHex(Hex(c)); err != nil || got != c {
			t.Fatalf("%s round trip: %v", s, got)
		}
	}
	for _, s := range []string{"#FF", "12345", "abcdefg", "GGG", "##abcd", "012345678"} {
		if _, err := ParseHex(s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
	if c, _ := ParseHex("#f80a"); c != (Color{R: 255, G: 136, B: 0, A: 170}) {
		t.Fatal(c)
	}
	if HSV(-120, 2, 1) != (Color{R: 0, G: 0, B: 255, A: 255}) || HSL(480, 1, .5) != (Color{R: 0, G: 255, B: 0, A: 255}) {
		t.Fatal("hue wrapping")
	}
	for r := 0; r <= 255; r += 15 {
		for g := 0; g <= 255; g += 15 {
			for b := 0; b <= 255; b += 15 {
				c := Color{R: byte(r), G: byte(g), B: byte(b), A: 255}
				if HSV(RGBToHSV(c)) != c || HSL(RGBToHSL(c)) != c {
					t.Fatalf("round trip: %v", c)
				}
			}
		}
	}
}

func BenchmarkWheelVertices(b *testing.B) {
	var v [wheelSteps + 1]Vertex
	b.ReportAllocs()
	for b.Loop() {
		wheelVertices(v[:], Rect{W: 220, H: 220})
	}
}
