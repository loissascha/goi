// Package theme loads optional, data-only Goi themes. Importing it does
// not read settings or change any window's appearance.
package theme

import (
	"bytes"
	"fmt"
	"math"
	"strings"

	"github.com/loissascha/goi"
	"github.com/pelletier/go-toml/v2"
)

// Overrides contains only the properties specified by the author.
type Overrides struct {
	Colors  map[string]string  `toml:"colors,omitempty"`
	Metrics map[string]float64 `toml:"metrics,omitempty"`
}

// Document is the editable representation used by the playground.
type Document struct {
	Base  string `toml:"base"`
	Icons string `toml:"icons,omitempty"`
	Overrides
	Regions map[string]Overrides `toml:"regions,omitempty"`
}

// Decode reads an editable document. Resolve checks the colors, metrics
// and region overrides before use.
func Decode(data []byte) (Document, error) {
	var d Document
	err := decode(data, &d)
	return d, err
}

func decode(data []byte, dst any) error {
	err := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields().Decode(dst)
	switch e := err.(type) {
	case *toml.StrictMissingError:
		return fmt.Errorf("%s", e.String())
	case *toml.DecodeError:
		line, col := e.Position()
		return fmt.Errorf("line %d, column %d: %w", line, col, err)
	}
	return err
}

// Marshal encodes the editable document as TOML.
func (d Document) Marshal() ([]byte, error) {
	return toml.Marshal(d)
}

// Parse constructs a standalone theme, for example from embedded TOML.
func Parse(data []byte) (goi.Theme, error) {
	d, err := Decode(data)
	if err != nil {
		return goi.Theme{}, err
	}
	return d.Resolve()
}

// Resolve compiles a snapshot. Later document edits cannot affect a running UI.
func (d Document) Resolve() (goi.Theme, error) {
	var t goi.Theme
	switch d.Base {
	case "", "dark":
		t = goi.Dark()
	case "light":
		t = goi.Light()
	case "high-contrast":
		t = goi.HighContrast()
	default:
		return t, fmt.Errorf("unknown base %q", d.Base)
	}
	root, err := d.Overrides.compile()
	if err != nil {
		return goi.Theme{}, err
	}
	t = root(t)
	if len(d.Regions) != 0 {
		regions := make(goi.Regions, len(d.Regions))
		for name, o := range d.Regions {
			if strings.TrimSpace(name) == "" {
				return goi.Theme{}, fmt.Errorf("empty region name")
			}
			apply, err := o.compile()
			if err != nil {
				return goi.Theme{}, fmt.Errorf("region %q: %w", name, err)
			}
			regions[name] = apply
		}
		t.Regions = &regions
	}
	return t, nil
}

// Keep the file format independent of Theme's Go layout and private fields.
var colors = map[string]func(*goi.Theme) *goi.Color{
	"background":   func(t *goi.Theme) *goi.Color { return &t.Background },
	"surface":      func(t *goi.Theme) *goi.Color { return &t.Surface },
	"panel":        func(t *goi.Theme) *goi.Color { return &t.Panel },
	"raised":       func(t *goi.Theme) *goi.Color { return &t.Raised },
	"sunken":       func(t *goi.Theme) *goi.Color { return &t.Sunken },
	"overlay":      func(t *goi.Theme) *goi.Color { return &t.Overlay },
	"sidebar":      func(t *goi.Theme) *goi.Color { return &t.Sidebar },
	"header":       func(t *goi.Theme) *goi.Color { return &t.Header },
	"border":       func(t *goi.Theme) *goi.Color { return &t.Border },
	"divider":      func(t *goi.Theme) *goi.Color { return &t.Divider },
	"text":         func(t *goi.Theme) *goi.Color { return &t.Text },
	"muted":        func(t *goi.Theme) *goi.Color { return &t.Muted },
	"disabled":     func(t *goi.Theme) *goi.Color { return &t.Disabled },
	"hover":        func(t *goi.Theme) *goi.Color { return &t.Hover },
	"focus":        func(t *goi.Theme) *goi.Color { return &t.Focus },
	"accent":       func(t *goi.Theme) *goi.Color { return &t.Accent },
	"on-accent":    func(t *goi.Theme) *goi.Color { return &t.OnAccent },
	"selection":    func(t *goi.Theme) *goi.Color { return &t.Selection },
	"on-selection": func(t *goi.Theme) *goi.Color { return &t.OnSelection },
	"success":      func(t *goi.Theme) *goi.Color { return &t.Success },
	"warning":      func(t *goi.Theme) *goi.Color { return &t.Warning },
	"danger":       func(t *goi.Theme) *goi.Color { return &t.Danger },
}

type metric struct {
	min, max float64
	field    func(*goi.Theme) *float32
}

// MetricRange returns the inclusive bounds for a TOML metric, or (0, 0)
// for an unknown name.
func MetricRange(name string) (low, high float32) {
	m := metrics[name]
	return float32(m.min), float32(m.max)
}

var metrics = map[string]metric{
	"padding":      {0, 256, func(t *goi.Theme) *float32 { return &t.Padding }},
	"gap":          {0, 128, func(t *goi.Theme) *float32 { return &t.Gap }},
	"height":       {8, 256, func(t *goi.Theme) *float32 { return &t.Height }},
	"row-height":   {8, 256, func(t *goi.Theme) *float32 { return &t.RowHeight }},
	"font-size":    {6, 128, func(t *goi.Theme) *float32 { return &t.FontSize }},
	"radius":       {0, 128, func(t *goi.Theme) *float32 { return &t.Radius }},
	"border-width": {0, 16, func(t *goi.Theme) *float32 { return &t.BorderWidth }},
}

func (o Overrides) compile() (func(goi.Theme) goi.Theme, error) {
	var changes []func(*goi.Theme)
	for name, text := range o.Colors {
		field := colors[name]
		if field == nil {
			return nil, fmt.Errorf("unknown color %q", name)
		}
		c, err := goi.ParseHex(text)
		if err != nil || c == (goi.Color{}) {
			return nil, fmt.Errorf("colors.%s: expected hex color, got %q (zero RGBA is reserved for inheritance)", name, text)
		}
		changes = append(changes, func(t *goi.Theme) { *field(t) = c })
	}
	for name, n := range o.Metrics {
		m, ok := metrics[name]
		if !ok {
			return nil, fmt.Errorf("unknown metric %q", name)
		}
		if math.IsNaN(n) || n < m.min || n > m.max {
			return nil, fmt.Errorf("metrics.%s must be between %g and %g", name, m.min, m.max)
		}
		changes = append(changes, func(t *goi.Theme) { *m.field(t) = float32(n) })
	}
	return func(t goi.Theme) goi.Theme {
		for _, change := range changes {
			change(&t)
		}
		return t
	}, nil
}
