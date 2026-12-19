//go:build !sdl3

package goi

import (
	"image"
	"testing"

	"github.com/loissascha/goi/internal/render"
	"golang.org/x/image/math/fixed"
)

func TestTextureCacheKeys(t *testing.T) {
	r := &Renderer{}
	r.commands.ResetAtlas()
	r.commands.Begin(640, 480, 1)
	c := &textCache{}
	defer c.close()
	u := &UI{frameState: &frameState{r: r, font: c}}
	u.drawing = u
	texture := func(src image.Image) *Texture {
		t.Helper()
		result, err := u.ImageTexture(src)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	p := image.NewNRGBA(image.Rect(3, 5, 15, 17))
	// A comparable struct type can still hold an unhashable dynamic value.
	custom := struct {
		image.Image
		data any
	}{p, []byte{1}}
	for _, src := range []image.Image{custom, nearestImage{custom}, imageRegion{Image: custom, bounds: p.Rect}} {
		texture(src)
	}
	if len(c.transient) != 3 || len(c.images) != 0 {
		t.Fatal("unhashable images must be transient")
	}
	d := NewDynamicImage(p)
	part := imageRegion{Image: d, bounds: image.Rect(4, 6, 8, 10)}
	first := texture(part)
	if texture(part) != first || texture(nearestImage{p}) == texture(p) {
		t.Fatal("incorrect cache identity")
	}
	c.endImages()
	r.commands.Begin(640, 480, 1)
	p.SetNRGBA(4, 6, Color{R: 99, A: 255})
	d.MarkDirty()
	part.version = d.version
	next := texture(part)
	if next == first || r.commands.Frame.Atlas.RGBAAt(next.bounds.Min.X, next.bounds.Min.Y).R != 99 {
		t.Fatal("stale cropped image after update")
	}
	c.endImages()
	if len(c.images) != 1 || len(c.transient) != 0 {
		t.Fatal("obsolete textures retained")
	}
}

func TestGlyphCacheStaging(t *testing.T) {
	r := &Renderer{}
	r.commands.ResetAtlas()
	c, err := newTextCache(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer c.close()
	if err := c.resize(23); err != nil {
		t.Fatal(err)
	}
	const sample = "Wig .Å"
	for _, ch := range sample {
		if _, err := c.glyph(r, ch); err != nil {
			t.Fatal(err)
		}
	}
	// Read back after later glyphs have overwritten the staging buffer.
	for _, ch := range sample {
		g := c.glyphs[ch]
		b, mask, origin, advance, _ := c.face.Glyph(fixed.Point26_6{}, ch)
		if g.bounds != b || g.advance != advance || (g.texture == nil) != b.Empty() {
			t.Fatalf("%q: metrics or texture mismatch", ch)
		}
		if b.Empty() {
			continue
		}
		uv := g.texture.uv
		for y := range b.Dy() {
			for x := range b.Dx() {
				_, _, _, a := mask.At(origin.X+x, origin.Y+y).RGBA()
				got := r.commands.Frame.Atlas.RGBAAt(int(uv.X*render.AtlasSize)+x, int(uv.Y*render.AtlasSize)+y)
				if got.R != 255 || got.G != 255 || got.B != 255 || got.A != uint8(a>>8) {
					t.Fatalf("%q: wrong mask at %d,%d: %v", ch, x, y, got)
				}
			}
		}
	}
}
