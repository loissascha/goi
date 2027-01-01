package goi

import (
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goitalic"
	"image"
	"sort"
	"strconv"
	"strings"
	"sync"
)

var richBold = sync.OnceValue(func() *Typeface { f, _ := NewTypeface("Go Bold", gobold.TTF); return f })
var richItalic = sync.OnceValue(func() *Typeface { f, _ := NewTypeface("Go Italic", goitalic.TTF); return f })

// RichRun inherits the surrounding theme. Link and Image are opaque application
// identifiers: Goi never navigates, reads files or fetches URLs.
type RichRun struct {
	Text, Link, Image            string
	Bold, Emphasis, Strike, Code bool
	Color                        Color
}

// RichBlock describes a paragraph. Cells, when present, form one table row.
type RichBlock struct {
	Runs                      []RichRun
	Cells                     [][]RichRun
	Heading, Indent           int
	Anchor, Language, Kind    string
	Quote, Rule, Preformatted bool
	Height                    float32
}

type Heading struct {
	Title, Anchor string
	Level, Offset int
}
type richSpan struct {
	RichRun
	start, end int
}
type richPart struct {
	start, end int
	spans      []richSpan
}
type richParagraph struct {
	block      RichBlock
	start, end int
	parts      []richPart
}

// RichDocument is immutable. Build once when the source changes, and use
// separate RichView values for independent selections and scroll positions.
type RichDocument struct {
	text     string
	blocks   []richParagraph
	headings []Heading
	anchors  map[string]int
	links    []richSpan
}

func NewRichDocument(blocks ...RichBlock) *RichDocument {
	d := &RichDocument{anchors: make(map[string]int), blocks: make([]richParagraph, 0, len(blocks))}
	var buf strings.Builder
	for i, b := range blocks {
		if i > 0 {
			buf.WriteByte('\n')
		}
		p := richParagraph{block: b, start: buf.Len()}
		cells := b.Cells
		if len(cells) == 0 {
			cells = [][]RichRun{b.Runs}
		}
		p.parts = make([]richPart, 0, len(cells))
		for j, runs := range cells {
			if j > 0 {
				buf.WriteByte('\t')
			}
			part := richPart{start: buf.Len(), spans: make([]richSpan, 0, len(runs))}
			for _, r := range runs {
				at := buf.Len()
				if r.Image != "" && r.Text == "" {
					r.Text = "[image]"
				}
				buf.WriteString(r.Text)
				s := richSpan{r, at, buf.Len()}
				part.spans = append(part.spans, s)
				if r.Link != "" {
					d.links = append(d.links, s)
				}
			}
			part.end = buf.Len()
			p.parts = append(p.parts, part)
		}
		p.end = buf.Len()
		if b.Anchor != "" {
			d.anchors[b.Anchor] = p.start
		}
		if b.Heading > 0 {
			d.headings = append(d.headings, Heading{buf.String()[p.start:], b.Anchor, b.Heading, p.start})
		}
		d.blocks = append(d.blocks, p)
	}
	d.text = buf.String()
	return d
}

func (d *RichDocument) Text() string        { return d.text }
func (d *RichDocument) Contents() []Heading { return append([]Heading(nil), d.headings...) }

// RichOptions callbacks run only for visible blocks. Image should return a
// cached image or nil while pending. Draw returns true to replace the block.
type RichOptions struct {
	Name         string
	Image        func(string) image.Image
	Draw         func(*UI, RichBlock, Rect) bool
	Highlight    func(language, source string) []TextSpan
	Mono         *Typeface
	Bold, Italic *Typeface // optional variants with compatible advances
}

type richRow struct {
	textLine
	x, y, w, h, size float32
	part             int
}
type richLayout struct {
	rows   []richRow
	height float32
	images []string
}
type RichView struct {
	Editor        TextEditor
	Offset, Limit float32
	doc           *RichDocument
	theme         Theme
	width, scale  float32
	mono          *Typeface
	positions     []float32
	cache         map[int]richLayout
	reveal        bool
}

func (v *RichView) Find(d *RichDocument, query string, backward bool) bool {
	if !v.Editor.Find(d.text, query, backward) {
		return false
	}
	v.reveal = true
	return true
}
func (v *RichView) Jump(d *RichDocument, anchor string) bool {
	at, ok := d.anchors[strings.TrimPrefix(anchor, "#")]
	if ok {
		v.Editor.Select(at, at)
		v.reveal = true
	}
	return ok
}

func (v *RichView) layout(u *UI, i int) richLayout {
	if x, ok := v.cache[i]; ok {
		return x
	}
	p := v.doc.blocks[i]
	b := p.block
	size := u.Theme.FontSize
	if b.Heading > 0 {
		size *= 1 + float32(max(0, 7-b.Heading))*.115
	}
	h := size + 8
	left := 8 + float32(b.Indent)*16
	w := max(1, (v.width-left-8)/float32(len(p.parts)))
	body := *u
	body.Theme.FontSize = size
	if b.Preformatted {
		body.Theme.Typeface = v.mono
	}
	out := richLayout{}
	for j, part := range p.parts {
		y := float32(4)
		for _, s := range part.spans {
			if s.Image != "" {
				out.images = append(out.images, s.Image)
			}
		}
		for _, l := range body.wrap(v.doc.text[part.start:part.end], max(1, w-6)) {
			out.rows = append(out.rows, richRow{textLine{part.start + l.start, part.start + l.end}, left + float32(j)*w, y, w - 4, h, size, j})
			y += h
		}
		out.height = max(out.height, y+4)
	}
	out.height += float32(len(out.images)) * positive(b.Height, 140)
	out.height = max(out.height, b.Height)
	if len(v.cache) > 512 {
		clear(v.cache)
	}
	v.cache[i] = out
	return out
}

// RichText returns a link destination only on explicit activation. Up/Down
// scroll; Left/Right move the caret; Ctrl/Cmd+A and C operate across blocks.
func (u *UI) RichText(local string, d *RichDocument, v *RichView, height float32, options ...RichOptions) string {
	if d == nil || v == nil || !u.valid() {
		return ""
	}
	o := option(options)
	if o.Mono == nil {
		o.Mono = monoFont()
	}
	id := u.widgetID(local)
	box := u.next(max(0, height))
	if _, ok := u.registerControl(id, box, false); !ok {
		return ""
	}
	if len(u.targets) > 0 && u.targets[len(u.targets)-1].id == id {
		u.targets[len(u.targets)-1].selectable = true
	}
	node := u.semanticControl(id, "textarea", o.Name, box)
	view := u.beginView(id, box, &v.Offset)
	width := max(1, box.W-view.bar.Width)
	if v.doc != d || v.width != width || v.scale != u.scale || v.theme != u.Theme || v.mono != o.Mono {
		v.doc, v.width, v.scale, v.theme, v.mono = d, width, u.scale, u.Theme, o.Mono
		v.cache = make(map[int]richLayout)
		v.positions = make([]float32, len(d.blocks)+1)
		for i, p := range d.blocks {
			v.positions[i+1] = v.positions[i] + max(p.block.Height, u.Theme.FontSize+16)
		}
	}
	s := selection{anchor: v.Editor.Anchor, cursor: v.Editor.Cursor}
	s.clamp(d.text)
	u.readerSelection(id, d.text, &s)
	n := len(d.blocks)
	pos := v.positions
	view.measure(pos[n])
	link := ""
	blockAt := func(y float32) int { return min(n-1, sort.Search(n, func(j int) bool { return pos[j+1] > y })) }
	for _, e := range u.input.actions[id] {
		switch {
		case e.drag && n > 0:
			y := e.y - box.Y + view.offset
			i := blockAt(y)
			l := v.layout(u, i)
			at := d.blocks[i].start
			body := *u
			if d.blocks[i].block.Preformatted {
				body.Theme.Typeface = o.Mono
			}
			for _, r := range l.rows {
				if e.x-box.X < r.x && r.part > 0 || y-pos[i] < r.y && r.y > 4 {
					continue
				}
				body.Theme.FontSize = r.size
				at = r.start + body.TextIndexAt(d.text[r.start:r.end], e.x-box.X-r.x)
			}
			u.input.selectAt(id, &s, d.text, at, e, false)
			if e.click && s.anchor == s.cursor {
				for _, r := range l.rows {
					if y-pos[i] < r.y || y-pos[i] >= r.y+r.h {
						continue
					}
					body.Theme.FontSize = r.size
					for _, a := range d.blocks[i].parts[r.part].spans {
						if a.Link == "" || a.end <= r.start || a.start >= r.end {
							continue
						}
						body.TextSelectionX(d.text[r.start:r.end], max(0, a.start-r.start), min(r.end, a.end)-r.start, func(x, z float32) {
							if dx := e.x - box.X - r.x; dx >= x && dx < z {
								link = a.Link
							}
						})
					}
				}
			}
		case e.key == keyUp || e.key == keyDown:
			delta := u.Theme.FontSize + 8
			if e.key == keyUp {
				delta = -delta
			}
			view.offset += delta
		case e.key == keyEnter:
			for _, a := range d.links {
				if s.cursor >= a.start && s.cursor < a.end {
					link = a.Link
					break
				}
			}
		default:
			s.fieldEdit(&d.text, e, u.input.copyText, true, true, 0)
			v.reveal = e.key != keyCopy && e.key != keySelectAll
		}
	}
	v.Editor.Select(s.anchor, s.cursor)
	if node != nil {
		node.ReadOnly = true
		node.Value = d.text
		node.Anchor, node.Cursor = s.anchor, s.cursor
	}
	if v.reveal && n > 0 {
		i := min(n-1, sort.Search(n, func(j int) bool { return d.blocks[j].end >= s.cursor }))
		for _, r := range v.layout(u, i).rows {
			if s.cursor <= r.end {
				view.offset = pos[i] + r.y
				break
			}
		}
		v.reveal = false
	}
	view.offset = max(0, min(view.offset, pos[n]))
	body := *u
	body.view = view
	lo, hi := v.Editor.Selection()
	// Only shape visible paragraphs. Correct the estimated tail in one pass.
	first := blockAt(view.offset)
	var delta float32
	last := first
	for i := first; i >= 0 && i < n && pos[i]+delta < view.offset+box.H; i++ {
		pos[i] += delta
		l := v.layout(u, i)
		b := Rect{X: box.X, Y: box.Y + pos[i] - view.offset, W: width, H: l.height}
		delta = pos[i] + l.height - pos[i+1]
		last = i + 1
		if dest := body.drawRichBlock(d, i, l, b, lo, hi, o, id); dest != "" {
			link = dest
		}
	}
	if delta != 0 {
		for j := last; j <= n; j++ {
			pos[j] += delta
		}
	}
	view.measure(pos[n])
	u.scrollbar(view)
	v.Offset, v.Limit = view.offset, view.limit
	u.focusMark(id, box)
	return link
}

type richGlyphStyle struct {
	start, end int
	face       *textCache
}

// Keep the ordinary glyph loop free of rich-style checks. Simple runs use
// the base face for positions so hit testing and selection stay aligned.
func (u *UI) drawRichLine(base *textCache, row, clip Rect, text string, start int, spans []TextSpan, styles []richGlyphStyle) error {
	if len(styles) == 0 {
		return base.drawSpans(u.r, row, clip, text, u.Theme.Text, u.scale, 0, start, spans)
	}
	if err := u.r.SetClipRect(renderClip(clip)); err != nil {
		return err
	}
	defer u.r.SetClipRect(nil)
	metrics := base.face.Metrics()
	baseline := row.Y + row.H/2 + float32(metrics.Ascent-metrics.Descent)/(128*u.scale)
	x := row.X
	var prev rune
	for at, ch := range text {
		if prev != 0 {
			x += float32(base.face.Kern(prev, ch)) / (64 * u.scale)
		}
		if x >= clip.X+clip.W {
			break
		}
		for len(styles) > 0 && styles[0].end <= start+at {
			styles = styles[1:]
		}
		f := base
		if len(styles) > 0 && styles[0].start <= start+at {
			f = styles[0].face
		}
		for len(spans) > 0 && spans[0].End <= start+at {
			spans = spans[1:]
		}
		g, err := base.glyph(u.r, ch)
		if err != nil {
			return err
		}
		advance := g.advance
		if f != base {
			if variant, err := f.glyph(u.r, ch); err != nil {
				return err
			} else if variant.texture != nil {
				g = variant
			}
		}
		if g.texture != nil {
			dst := Rect{X: x + float32(g.bounds.Min.X)/u.scale, Y: baseline + float32(g.bounds.Min.Y)/u.scale, W: float32(g.bounds.Dx()) / u.scale, H: float32(g.bounds.Dy()) / u.scale}
			ink := u.Theme.Text
			if len(spans) > 0 && spans[0].Start <= start+at {
				ink = colorOr(spans[0].Text, ink)
			}
			if err = drawMask(u.r, g.texture, dst, ink); err != nil {
				return err
			}
		}
		x += float32(advance) / (64 * u.scale)
		prev = ch
	}
	return nil
}

func (u *UI) drawRichBlock(d *RichDocument, i int, l richLayout, b Rect, lo, hi int, o RichOptions, id string) string {
	p := d.blocks[i]
	block := p.block
	if o.Draw != nil && o.Draw(u, block, b) {
		return ""
	}
	if block.Rule {
		u.fill(Rect{X: b.X, Y: b.Y + b.H/2, W: b.W, H: 1}, u.Theme.Muted)
		return ""
	}
	if block.Preformatted || len(block.Cells) > 0 {
		u.fill(b, u.Theme.Surface)
	}
	if block.Quote {
		u.fill(Rect{X: b.X, Y: b.Y, W: 3, H: b.H}, u.Theme.Accent)
	}
	if o.Image != nil {
		for j, src := range l.images {
			if img := o.Image(src); img != nil {
				h := positive(block.Height, 140)
				u.check(u.DrawImage(img, Rect{X: b.X, Y: b.Y + b.H - h*float32(len(l.images)-j), W: b.W, H: h}))
			}
		}
	}
	var code []TextSpan
	if block.Preformatted && o.Highlight != nil {
		code = o.Highlight(block.Language, d.text[p.start:p.end])
	}
	link := ""
	for _, r := range l.rows {
		row := Rect{X: b.X + r.x, Y: b.Y + r.y, W: r.w, H: r.h}
		clip := u.visible(row)
		if clip.W <= 0 || clip.H <= 0 {
			continue
		}
		body := *u
		body.Theme.FontSize = r.size
		if block.Preformatted && o.Mono != nil {
			body.Theme.Typeface = o.Mono
		}
		face := body.typeface()
		text := d.text[r.start:r.end]
		if u.semantics != nil {
			readerLine(u.semantics.find(id), face, text, r.start, face.shaped(text), row, u.scale, 0)
		}
		paint := func(a, z int, fn func(Rect)) {
			a, z = max(a, r.start), min(z, r.end)
			if a >= z {
				return
			}
			body.TextSelectionX(text, a-r.start, z-r.start, func(x, y float32) { fn(Rect{X: row.X + x, Y: row.Y, W: y - x, H: row.H}) })
		}
		if len(block.Cells) > 0 {
			u.border(Rect{X: row.X - 3, Y: row.Y, W: row.W + 4, H: row.H}, 0, 1, u.Theme.Muted)
		}
		var spans []TextSpan
		var styles []richGlyphStyle
		for j, a := range p.parts[r.part].spans {
			if a.end <= r.start || a.start >= r.end {
				continue
			}
			ink := a.Color
			if a.Link != "" {
				ink = u.Theme.Accent
			}
			if a.Bold || a.Emphasis || block.Heading > 0 {
				variant := o.Italic
				if a.Bold || block.Heading > 0 {
					variant = o.Bold
				}
				if (body.Theme.Typeface == nil || variant != nil) && face.shaped(text) == nil {
					styled := body
					if variant != nil {
						styled.Theme.Typeface = variant
					} else if a.Bold || block.Heading > 0 {
						styled.Theme.Typeface = richBold()
					} else {
						styled.Theme.Typeface = richItalic()
					}
					styles = append(styles, richGlyphStyle{a.start, a.end, styled.typeface()})
				} else if a.Emphasis {
					ink = u.Theme.Success
				} else {
					ink = u.Theme.Accent
				}
			}
			if a.Code {
				ink = u.Theme.Warning
			}
			if ink.A != 0 {
				spans = append(spans, TextSpan{Start: a.start, End: a.end, Text: ink})
			}
			if a.Code || a.Strike || a.Link != "" || a.Bold {
				paint(a.start, a.end, func(x Rect) {
					if a.Code {
						u.fill(x, u.Theme.Hover)
					}
					if a.Link != "" && u.semantics != nil && u.readerItem(id, strconv.Itoa(i)+":"+strconv.Itoa(j)+":"+strconv.Itoa(r.start), a.Text, x, false, false) {
						link = a.Link
					}
					if a.Strike {
						u.fill(Rect{X: x.X, Y: x.Y + x.H/2, W: x.W, H: 1}, u.Theme.Text)
					}
					if a.Link != "" {
						u.fill(Rect{X: x.X, Y: x.Y + x.H - 2, W: x.W, H: 1}, u.Theme.Accent)
					}
				})
			}
		}
		if len(code) > 0 {
			spans = nil
			at := sort.Search(len(code), func(i int) bool { return code[i].End > r.start-p.start })
			for _, a := range code[at:] {
				if a.Start >= r.end-p.start {
					break
				}
				a.Start += p.start
				a.End += p.start
				spans = append(spans, a)
			}
		}
		paint(lo, hi, func(x Rect) { u.fill(x, colorOr(u.Theme.Selection, u.Theme.Hover)) })
		if lo == hi && u.input.focus == id && lo >= r.start && lo <= r.end {
			u.fill(Rect{X: row.X + face.caretAt(text, lo-r.start, u.scale), Y: row.Y, W: 1, H: row.H}, u.Theme.Accent)
		}
		draw := func() {
			u.check(u.drawRichLine(face, row, clip, text, r.start, spans, styles))
		}
		if u.pending != nil {
			u.pending = append(u.pending, draw)
		} else {
			draw()
		}
	}
	return link
}
