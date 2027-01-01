// Command markdown is an in-memory split Markdown notebook.
package main

import (
	"flag"
	"github.com/go-fonts/dejavu/dejavusans"
	"github.com/loissascha/goi"
	"github.com/loissascha/goi/markdown"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/goregular"
	"image"
	"log"
	"strings"
)

type page struct {
	text   string
	doc    *goi.RichDocument
	view   goi.RichView
	editor goi.TextEditor
	scroll goi.ScrollState
}
type notebook struct {
	files                 map[string]*page
	tree                  []goi.TreeNode
	tabs                  []goi.DocumentTab
	active, query, status string
	light                 bool
	art                   *image.NRGBA
	font                  *goi.Typeface
	bold, italic          *goi.Typeface
}

func newBook() *notebook {
	n := &notebook{files: map[string]*page{}, active: "Guide.md", status: "Select across paragraphs or follow a heading link.", art: image.NewNRGBA(image.Rect(0, 0, 480, 140))}
	primary, _ := goi.NewTypeface("Go", goregular.TTF)
	fallback, _ := goi.NewTypeface("DejaVu", dejavusans.TTF)
	n.font = primary.WithFallbacks(fallback)
	n.bold, _ = goi.NewTypeface("Go Bold", gobold.TTF)
	n.italic, _ = goi.NewTypeface("Go Italic", goitalic.TTF)
	for y := range 140 {
		for x := range 480 {
			n.art.SetNRGBA(x, y, goi.HSL(float32(x)*360/480, .6, .35+float32(y)/600))
		}
	}
	root := goi.TreeNode{ID: "notes", Label: "Notebook", Expanded: true}
	add := func(name, src string) {
		n.files[name] = &page{text: src}
		n.tabs = append(n.tabs, goi.DocumentTab{ID: name, Label: name, NoClose: true})
		root.Children = append(root.Children, goi.TreeNode{ID: name, Label: name})
	}
	add("Guide.md", `# Field notes

Write **Markdown**, *preview* it and ~~erase~~ revise. [Jump to code](#code)

> السلام عليكم • שלום • hello

- [x] Open a notebook
- [ ] Edit the source

1. Select text
2. Copy across blocks

| Place | Season |
|---|---|
| Ridge | Summer |
| Lake | Winter |

![Spectrum](local:spectrum)

---

## Code

`+"```go\nfunc greet() string {\n    return \"Hello\"\n}\n```\n\n[Back to top](#field-notes) · [External link](https://example.org)")
	add("Journal.md", "# Journal\n\n"+strings.Repeat("## Day\n\nThe morning sky over the lake. **Blue** and green.\n\n", 120))
	n.tree = []goi.TreeNode{root}
	return n
}
func (n *notebook) frame(u *goi.UI) {
	if n.light {
		u.Theme = goi.Light()
	} else {
		u.Theme = goi.Dark()
	}
	u.Theme.Typeface = n.font
	u.Background(goi.Solid(u.Theme.Background))
	cols := u.Split(goi.Fixed(190), goi.Flex(1))
	nav, body := cols[0], cols[1]
	nav.Label("Files", nav.HeadingStyle())
	selected := n.active
	if nav.TreeView("files", n.tree, &selected, 115) && n.files[selected] != nil {
		n.active = selected
	}
	body.DocumentTabs("tabs", n.tabs, &n.active, goi.DocumentTabsOptions{Shortcuts: true})
	p := n.files[n.active]
	if p.doc == nil {
		p.doc = markdown.Parse(p.text)
	}
	nav.Label("Contents", nav.HeadingStyle())
	nav.ScrollArea("contents", max(80, nav.AvailableHeight()-60), nil, func(v *goi.UI) {
		for _, h := range p.doc.Contents() {
			if v.Button(h.Anchor, h.Title, v.GhostButton()) {
				p.view.Jump(p.doc, h.Anchor)
			}
		}
	})
	nav.Checkbox("theme", "Light theme", &n.light)
	bar := body.Split(goi.Flex(1), goi.Fixed(100), goi.Fixed(100))
	bar[0].TextField("query", "Search preview", &n.query)
	prev := bar[1].Button("prev", "Previous")
	if bar[2].Button("next", "Next") || prev {
		if p.view.Find(p.doc, n.query, prev) {
			n.status = "Found: " + n.query
		} else {
			n.status = "No match"
		}
	}
	body.Label(n.status, body.CaptionStyle())
	body.Scope(n.active, func(u *goi.UI) {
		h := u.AvailableHeight()
		pair := u.Columns(2)
		before := p.scroll.Offset.Y
		if pair[0].TextArea("source", "Markdown", &p.text, h, goi.TextAreaOptions{Editor: &p.editor, LineNumbers: true, Scroll: &p.scroll, Indent: 2}) {
			p.doc = markdown.Parse(p.text)
		}
		limit := max(1, p.scroll.ContentHeight-p.scroll.Visible.H)
		if before != p.scroll.Offset.Y {
			p.view.Offset = p.view.Limit * p.scroll.Offset.Y / limit
		}
		old := p.view.Offset
		dest := pair[1].RichText("preview", p.doc, &p.view, h, goi.RichOptions{Name: "Preview", Bold: n.bold, Italic: n.italic, Image: func(src string) image.Image {
			if src == "local:spectrum" {
				return n.art
			}
			return nil
		}, Highlight: func(lang, src string) []goi.TextSpan { return goi.GoHighlight(lang, src, u.Theme) }})
		if old != p.view.Offset && before == p.scroll.Offset.Y {
			p.scroll.Offset.Y = limit * p.view.Offset / max(1, p.view.Limit)
		}
		if dest != "" {
			if !strings.HasPrefix(dest, "#") || !p.view.Jump(p.doc, dest) {
				n.status = "Link (not opened): " + dest
			}
			u.RequestRedraw()
		}
	})
}
func main() {
	renderer := flag.String("renderer", "", "renderer")
	frames := flag.Int("frames", 0, "close after N frames")
	flag.Parse()
	book := newBook()
	if err := goi.Run(goi.Options{Title: "Notebook • Goi", Width: 1200, Height: 820, Renderer: *renderer, ScreenReader: true}, func(u *goi.UI) {
		book.frame(u)
		if *frames > 0 {
			*frames--
			if *frames == 0 {
				u.Close()
			}
		}
	}); err != nil {
		log.Fatal(err)
	}
}
