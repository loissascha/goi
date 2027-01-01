package goi

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"slices"
	"sort"

	gt "github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/fontscan"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
)

// FontCatalog is a snapshot of the installed font families. Keep it outside
// the frame callback. No system font scan occurs unless SystemFonts is called.
type FontCatalog struct {
	fonts []fontscan.Footprint
	names []string
}

// SystemFonts indexes desktop fonts using go-text's user cache directory.
func SystemFonts() (*FontCatalog, error) {
	fonts, err := fontscan.SystemFonts(log.New(io.Discard, "", 0), "")
	if err != nil {
		return nil, err
	}
	c := &FontCatalog{fonts: fonts}
	c.names = c.familyNames()
	return c, nil
}

// Families returns sorted, normalized family names (lowercase, no spaces).
func (c *FontCatalog) Families() []string {
	return slices.Clone(c.names)
}

func (c *FontCatalog) familyNames() []string {
	seen := map[string]bool{}
	var names []string
	for _, f := range c.fonts {
		if !seen[f.Family] {
			names = append(names, f.Family)
			seen[f.Family] = true
		}
	}
	sort.Strings(names)
	return names
}

// Load selects the closest installed style for a family, e.g. 400 for regular,
// 700 for bold. Generic aliases use the first available family in a short list.
func (c *FontCatalog) Load(family string, weight int, italic bool) (*Typeface, error) {
	name := gt.NormalizeFamily(family)
	choices := []string{name}
	switch name {
	case "sans-serif", "system-ui":
		choices = []string{"segoeui", "helveticaneue", "notosans", "dejavusans", "arial"}
	case "serif":
		choices = []string{"timesnewroman", "times", "notoserif", "dejavuserif"}
	case "monospace":
		choices = []string{"consolas", "menlo", "notosansmono", "dejavusansmono"}
	}
	if weight == 0 {
		weight = 400
	}
	for _, choice := range choices {
		idx, best := -1, math.Inf(1)
		for i, fp := range c.fonts {
			if fp.Family != choice || fp.Location.Instance != 0 {
				continue
			}
			a := fp.Aspect
			a.SetDefaults()
			score := math.Abs(float64(a.Weight)-float64(weight)) + 1000*math.Abs(float64(a.Stretch)-1)
			if (a.Style == gt.StyleItalic) != italic {
				score += 2000
			}
			if score < best {
				idx, best = i, score
			}
		}
		if idx < 0 {
			continue
		}
		loc := c.fonts[idx].Location
		file, err := os.Open(loc.File)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		const limit = 128 << 20
		data, err := io.ReadAll(io.LimitReader(file, limit+1))
		if err != nil {
			return nil, err
		}
		if len(data) > limit {
			return nil, fmt.Errorf("goi: font %q exceeds 128 MiB", family)
		}
		return loadFace(family, data, int(loc.Index))
	}
	return nil, fmt.Errorf("goi: no installed font family %q", family)
}

func loadFace(name string, data []byte, index int) (*Typeface, error) {
	if index < 0 {
		return nil, fmt.Errorf("goi: invalid face index %d", index)
	}
	source := &fontSource{data: data, index: index, color: bytes.Contains(data, []byte("CBDT")) || bytes.Contains(data, []byte("sbix"))}
	c, err := opentype.ParseCollection(data)
	var f *opentype.Font
	if err == nil {
		f, err = c.Font(index)
	}
	if err != nil {
		// Some variable and bitmap-only fonts cannot be parsed by x/image.
		// Use regular line metrics and shape all runs with the actual face.
		if source.open(16) == nil {
			return nil, err
		}
		source.shapeOnly = true
		f, err = opentype.Parse(goregular.TTF)
		if err != nil {
			return nil, err
		}
	}
	return &Typeface{Name: name, font: f, source: source}, nil
}

// WithAxes returns a new single typeface with OpenType design coordinates.
// Apply before WithFallbacks. Unsupported axes are ignored by the font.
func (f *Typeface) WithAxes(axes map[string]float32) (*Typeface, error) {
	if f == nil || f.source == nil || f.stack != nil {
		return nil, fmt.Errorf("goi: axes require a single face")
	}
	s := &fontSource{data: f.source.data, index: f.source.index, color: f.source.color, shapeOnly: f.source.shapeOnly}
	for key, value := range axes {
		if len(key) != 4 || math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
			return nil, fmt.Errorf("goi: invalid axis %q", key)
		}
		s.axes = append(s.axes, gt.Variation{Tag: ot.MustNewTag(key), Value: value})
	}
	if s.open(16) == nil {
		return nil, fmt.Errorf("goi: cannot load variable font %q", f.Name)
	}
	return &Typeface{Name: f.Name, font: f.font, source: s}, nil
}
