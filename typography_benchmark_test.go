package goi

import (
	"testing"

	"github.com/go-fonts/dejavu/dejavusans"
)

func BenchmarkTypography(b *testing.B) {
	for _, s := range []string{"Open document", "Cafe\u0301 שלום 123 العربية"} {
		b.Run(s, func(b *testing.B) {
			c, err := newTextCache(dejavusans.TTF)
			if err != nil {
				b.Fatal(err)
			}
			defer c.close()
			if err := c.resize(18); err != nil {
				b.Fatal(err)
			}
			c.width(s, 1)
			for b.Loop() {
				c.indexAt(s, c.width(s, 1)/2, 1)
			}
		})
	}
}

func BenchmarkColdTypography(b *testing.B) {
	for b.Loop() {
		c, err := newTextCache(dejavusans.TTF)
		if err != nil {
			b.Fatal(err)
		}
		if err := c.resize(18); err != nil {
			b.Fatal(err)
		}
		c.width("Cafe\u0301 שלום 123 العربية", 1)
		c.close()
	}
}
