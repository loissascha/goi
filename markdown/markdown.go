// Package markdown converts CommonMark with GFM extensions into Goi blocks.
// Parsing is offline. Destinations are untrusted strings for the caller.
package markdown

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/loissascha/goi"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	gfm "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type Options struct {
	// HTML converts raw HTML to plain text. Nil omits raw HTML nodes.
	HTML func(string) string
}

var parser = goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser()

func Parse(source string, options ...Options) *goi.RichDocument {
	p := builder{source: []byte(strings.ToValidUTF8(source, "�")), ids: map[string]int{}}
	if len(options) > 0 {
		p.Options = options[0]
	}
	root := parser.Parse(text.NewReader(p.source))
	p.blocks(root, goi.RichBlock{}, 0)
	return goi.NewRichDocument(p.out...)
}

type builder struct {
	Options
	source []byte
	out    []goi.RichBlock
	ids    map[string]int
}

func (p *builder) inline(n ast.Node, style goi.RichRun, out *[]goi.RichRun, depth int) {
	if depth > 128 {
		return
	}
	add := func(s string) {
		if s != "" {
			r := style
			r.Text = s
			*out = append(*out, r)
		}
	}
	switch v := n.(type) {
	case *ast.Text:
		b := v.Value(p.source)
		if !style.Code && !v.IsRaw() {
			b = util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations(b)))
		}
		add(string(b))
		if v.HardLineBreak() {
			add("\n")
		} else if v.SoftLineBreak() {
			add(" ")
		}
		return
	case *ast.String:
		add(string(v.Value))
		return
	case *ast.AutoLink:
		style.Link = string(v.URL(p.source))
		add(string(v.Label(p.source)))
		return
	case *ast.Link:
		style.Link = string(v.Destination)
	case *ast.Image:
		style.Image = string(v.Destination)
		alt := string(v.Text(p.source))
		if alt == "" {
			alt = "[image]"
		}
		add(alt)
		return
	case *ast.Emphasis:
		if v.Level == 2 {
			style.Bold = true
		} else {
			style.Emphasis = true
		}
	case *gfm.Strikethrough:
		style.Strike = true
	case *ast.CodeSpan:
		style.Code = true
	case *ast.RawHTML:
		if p.HTML != nil {
			add(p.HTML(string(v.Segments.Value(p.source))))
		}
		return
	case *gfm.TaskCheckBox:
		if v.IsChecked {
			add("[x] ")
		} else {
			add("[ ] ")
		}
		return
	}
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		p.inline(c, style, out, depth+1)
	}
}

func (p *builder) blocks(parent ast.Node, base goi.RichBlock, depth int) {
	if depth > 128 {
		return
	}
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		b := base
		base.Runs = nil
		switch v := n.(type) {
		case *ast.List:
			number := v.Start
			for item := n.FirstChild(); item != nil; item = item.NextSibling() {
				mark := "• "
				if v.IsOrdered() {
					mark = strconv.Itoa(number) + ". "
					number++
				}
				child := b
				child.Indent++
				child.Runs = []goi.RichRun{{Text: mark}}
				p.blocks(item, child, depth+1)
			}
			continue
		case *ast.Blockquote:
			b.Quote = true
			p.blocks(n, b, depth+1)
			continue
		case *gfm.Table:
			p.blocks(n, b, depth+1)
			continue
		case *gfm.TableHeader, *gfm.TableRow:
			_, head := n.(*gfm.TableHeader)
			for c := n.FirstChild(); c != nil; c = c.NextSibling() {
				var runs []goi.RichRun
				p.inline(c, goi.RichRun{Bold: head}, &runs, 0)
				b.Cells = append(b.Cells, runs)
			}
		case *ast.ThematicBreak:
			b.Rule = true
		case *ast.HTMLBlock:
			if p.HTML == nil {
				continue
			}
			b.Kind = "html"
			b.Runs = append(b.Runs, goi.RichRun{Text: p.HTML(string(v.Text(p.source)))})
		case *ast.CodeBlock, *ast.FencedCodeBlock:
			b.Preformatted = true
			if f, ok := n.(*ast.FencedCodeBlock); ok {
				b.Language = string(f.Language(p.source))
			}
			b.Runs = append(b.Runs, goi.RichRun{Text: strings.TrimSuffix(string(n.Lines().Value(p.source)), "\n")})
		default:
			p.inline(n, goi.RichRun{}, &b.Runs, 0)
			if h, ok := n.(*ast.Heading); ok {
				b.Heading = h.Level
				var slug strings.Builder
				for _, r := range b.Runs {
					for _, c := range r.Text {
						if unicode.IsLetter(c) || unicode.IsDigit(c) || c == '-' || c == '_' {
							slug.WriteRune(unicode.ToLower(c))
						} else if unicode.IsSpace(c) {
							slug.WriteByte('-')
						}
					}
				}
				key := slug.String()
				if key == "" {
					key = "section"
				}
				b.Anchor = key
				for p.ids[b.Anchor] > 0 {
					p.ids[key]++
					b.Anchor = key + "-" + strconv.Itoa(p.ids[key]-1)
				}
				p.ids[b.Anchor] = 1
			}
		}
		p.out = append(p.out, b)
	}
}
