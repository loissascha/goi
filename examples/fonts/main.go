// Command fonts shows which typeface supplies each distinct code point in an editable sample.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/go-fonts/dejavu/dejavusans"
	"github.com/loissascha/goi"
	"golang.org/x/image/font/gofont/goregular"
)

const sample = `Café on the terrace  •  24°C
Forecast    ☀  ☁  ☂  ☃
Chess        ♔  ♕  ♖  ♗  ♘  ♙
Checklist   ✓  ✔  ✗  ✘
Greetings   გამარჯობა   Բարև`

func face(name string, data []byte) *goi.Typeface {
	f, err := goi.NewTypeface(name, data)
	if err != nil {
		log.Fatalf("%s: %v", name, err)
	}
	return f
}

func main() {
	renderer := flag.String("renderer", "", "renderer (software, gles or metal)")
	path := flag.String("font", "", "fallback TTF or OTF file instead of DejaVu Sans")
	flag.Parse()

	name, data := "DejaVu Sans", dejavusans.TTF
	if *path != "" {
		var err error
		data, err = os.ReadFile(*path)
		if err != nil {
			log.Fatal(err)
		}
		name = filepath.Base(*path)
	}
	primary := face("Go Regular", goregular.TTF)
	stack := primary.WithFallbacks(face(name, data))
	text, enabled := sample, true

	if err := goi.Run(goi.Options{
		Title: "Font fallback • Goi", Renderer: *renderer, OnDemand: true,
		Width: 720, Height: 540, MinWidth: 400, MinHeight: 420,
	}, func(u *goi.UI) {
		header := u.Split(goi.Flex(1), goi.Fixed(84))
		header[0].Label("Font fallback", u.HeadingStyle())
		if header[1].Button("reset", "Reset") {
			text, enabled = sample, true
		}
		u.Label("Edit the sample and toggle fallback.", goi.LabelStyle{
			Text: u.Theme.Muted, Wrap: true,
		})
		u.Checkbox("fallback", "Use "+name+" after Go Regular", &enabled)

		theme := u.Theme
		theme.Typeface = primary
		if enabled {
			theme.Typeface = stack
		}
		theme.FontSize = min(28, max(18, u.AvailableWidth()/23))
		u.WithTheme(theme, func(editor *goi.UI) {
			editor.TextArea("sample", "Type or paste a sample", &text, max(90, editor.AvailableHeight()-154))
		})
		coverage(u, text, primary, theme.Typeface)
	}); err != nil {
		log.Fatal(err)
	}
}

func coverage(u *goi.UI, text string, primary, active *goi.Typeface) {
	seen := make(map[rune]bool)
	var regular, fallback, missing int
	var codes []string
	limit := 3
	if u.AvailableWidth() >= 600 {
		limit = 6
	}
	for _, ch := range text {
		if seen[ch] || unicode.IsSpace(ch) {
			continue
		}
		seen[ch] = true
		switch active.FaceFor(ch) {
		case primary:
			regular++
		case nil:
			missing++
			if len(codes) < limit {
				codes = append(codes, fmt.Sprintf("%U", ch))
			}
		default:
			fallback++
		}
	}

	u.Label("Distinct code points • excluding whitespace", goi.LabelStyle{Text: u.Theme.Muted})
	cols := u.Columns(3)
	metric := func(col *goi.UI, label string, count int, color goi.Color) {
		col.Label(fmt.Sprintf("%s  %d", label, count))
		col.Progress(float32(count)/float32(max(1, len(seen))), goi.ProgressStyle{Fill: goi.Solid(color), Radius: 3})
	}
	metric(cols[0], "Primary", regular, u.Theme.Text)
	metric(cols[1], "Fallback", fallback, u.Theme.Accent)
	metric(cols[2], "Missing", missing, u.Theme.Danger)
	if missing > 0 {
		if missing > len(codes) {
			codes = append(codes, fmt.Sprintf("+%d more", missing-len(codes)))
		}
		u.Label(strings.Join(codes, "  "), goi.LabelStyle{Text: u.Theme.Danger, Wrap: true})
	} else if len(seen) > 0 {
		u.Label("All sampled code points are covered.", goi.LabelStyle{Text: u.Theme.Accent})
	}
}
