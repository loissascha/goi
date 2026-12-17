//go:build goiwin32 && !gogpu && !sdl3

package titlebar

type titleBarInput struct{}

func (b *Bar) ButtonAt(x, y float32) Button { return b.buttonAt(x, y) }

func (b *Bar) Hover(x, y float32) {
	b.x, b.y = x, y
	b.inside = contains(b.Bounds, x, y)
}
