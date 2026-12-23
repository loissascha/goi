//go:build !sdl3

package render

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestWebShelfWidth(t *testing.T) {
	for _, limit := range []int{0, 4096, 8192} {
		var r Encoder
		r.Frame.MaxTexture = limit
		r.ResetAtlas()
		r.Begin(1800, 1200, 1)
		var last image.Rectangle
		for range 12 {
			last = r.imageSlot(image.Pt(342, 513), image.Rectangle{})
		}
		if (last.Min.Y == AtlasSize) != (limit == 8192) {
			t.Fatalf("limit %d: unexpected twelfth slot %v", limit, last)
		}
	}
}

func TestOpaqueAtlasConversion(t *testing.T) {
	bounds := image.Rect(2, 4, 17, 15)
	jpeg := image.NewYCbCr(bounds, image.YCbCrSubsampleRatio420)
	gray := image.NewGray(bounds)
	for _, plane := range [][]byte{jpeg.Y, jpeg.Cb, jpeg.Cr, gray.Pix} {
		for i := range plane {
			plane[i] = byte(i * 43)
		}
	}
	crop := image.Rect(5, 7, 14, 14)
	for _, src := range []image.Image{jpeg.SubImage(crop), gray.SubImage(crop)} {
		var r Encoder
		r.ResetAtlas()
		r.Begin(100, 100, 1)
		slot, err := r.PlaceImage(src, image.Rectangle{}, image.Rectangle{})
		if err != nil {
			t.Fatal(err)
		}
		want := image.NewNRGBA(crop)
		draw.Draw(want, crop, src, crop.Min, draw.Src)
		for p := crop.Min; p.Y < crop.Max.Y; p.Y++ {
			for p.X = crop.Min.X; p.X < crop.Max.X; p.X++ {
				q := p.Sub(crop.Min).Add(slot.Min)
				if got := r.Frame.Atlas.RGBAAt(q.X, q.Y); got != color.RGBA(want.NRGBAAt(p.X, p.Y)) {
					t.Fatalf("%T at %v: got %v, want %v", src, p, got, want.NRGBAAt(p.X, p.Y))
				}
			}
		}
	}
}

func TestScrollingImageSlots(t *testing.T) {
	var r Encoder
	r.ResetAtlas()
	r.Frame.AtlasRegions = make([]image.Rectangle, 0, 16)
	last := map[int]image.Rectangle{}
	// The second frame removes the first row; the third wraps incoming
	// posters back into those holes. Also reverse and mix image sizes.
	for frame, order := range [][]int{
		{1, 2, 3, 4, 5, 6}, {3, 4, 5, 6}, {3, 4, 5, 6, 7, 8},
		{5, 6, 7, 8, 9, 10}, {3, 4, 5, 6, 7, 8}, {4, 11, 6, 7, 8},
	} {
		r.Begin(800, 600, 1)
		version := r.Frame.ImageVersion
		current := map[int]image.Rectangle{}
		for _, id := range order {
			width := 1024
			if id == 11 {
				width = 300
			}
			src := image.NewNRGBA(image.Rect(3, 5, 3+width, 25))
			src.SetNRGBA(3, 5, color.NRGBA{R: uint8(id), A: 255})
			slot, err := r.PlaceImage(src, last[id], image.Rectangle{})
			if err != nil {
				t.Fatal(err)
			}
			for _, other := range current {
				if slot.Overlaps(other) {
					t.Fatalf("frame %d: overlapping slots %v and %v", frame, slot, other)
				}
			}
			current[id] = slot
		}
		for id, slot := range current {
			if r.Frame.Atlas.RGBAAt(slot.Min.X, slot.Min.Y).R != uint8(id) {
				t.Fatalf("frame %d: stale image %d in %v", frame, id, slot)
			}
		}
		if frame == 1 && r.Frame.AtlasDirty {
			t.Fatal("removing a row reuploaded remaining images")
		}
		if frame == 2 && (r.Frame.ImageVersion-version != 2 || len(r.Frame.AtlasRegions) != 1) {
			t.Fatal("expected one upload for two adjacent new images", r.Frame.AtlasRegions)
		}
		r.Frame.AtlasDirty = false
		last = current
	}
}

func TestAtlasRegions(t *testing.T) {
	var r Encoder
	r.Frame.AtlasRegions = make([]image.Rectangle, 0, 2)
	glyph, a, b := image.Rect(0, 1, 8, 9), image.Rect(64, 1024, 80, 1040), image.Rect(64, 1100, 80, 1116)
	for _, area := range []image.Rectangle{glyph, a, b} {
		r.changedAtlas(area)
	}
	if got := r.Frame.AtlasRegions; len(got) != 2 || got[0] != glyph || got[1] != a.Union(b) {
		t.Fatal("bounded uploads", got)
	}
	r.Frame.AtlasDirty = false
	r.changedAtlas(a)
	if got := r.Frame.AtlasRegions; len(got) != 1 || got[0] != a {
		t.Fatal("previous updates leaked into next upload", got)
	}
}
