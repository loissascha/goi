//go:build !sdl3

package goi

import (
	"testing"

	"github.com/loissascha/goi/internal/render/software"
)

func TestFitContentTabs(t *testing.T) {
	selected := 0
	labels := []string{"Home", "Shows", "Movies", "Collections"}
	var got, want Rect
	s, draw := widgetFrames(t, func(u *UI) {
		body := u.SplitVertical(Fixed(40), Flex(1))[1]
		body.Box(BoxStyle{Height: body.AvailableHeight(), FitContent: true,
			HorizontalAlign: AlignCenter, VerticalAlign: AlignBottom}, func(b *UI) {
			b.Tabs("main_menu_tabs", labels, &selected)
			got = b.State("main_menu_tabs").Bounds
		})
		w := min(body.AvailableWidth(), 4*(u.MeasureText(labels[3]).W+8))
		want = Rect{X: 200 - w/2, Y: 280 - u.Theme.Height, W: w, H: u.Theme.Height}
	})
	draw()
	if got != want {
		t.Fatalf("tab strip %+v, want %+v", got, want)
	}
	x, y := got.X+got.W*7/8, got.Y+got.H/2
	s.button(x, y, true)
	s.button(x, y, false)
	draw()
	if selected != 3 {
		t.Fatalf("click selected tab %d", selected)
	}
	labels[3] = "Collections and recommendations"
	draw()
	draw()
	if got != want || got.W != 360 {
		t.Fatalf("constrained strip %+v, want %+v", got, want)
	}
}

func TestDynamicTabItems(t *testing.T) {
	icon, err := NewSVGIcon([]byte(`<svg viewBox="0 0 16 16"><rect width="16" height="16"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	var got, want [2]float32
	var selected int
	_, draw := widgetFrames(t, func(u *UI) {
		width := func(text string) float32 { return u.MeasureText(text).W + 12 }
		style := TabsStyle{ContentWidth: true, Gap: 5, Padding: 6}
		a := u.Split(Dynamic(), Flex(1))[0]
		a.Tabs("labels", []string{"A", "B"}, &selected, style)
		got[0], want[0] = a.Width, width("A")+width("B")+5
		b := u.Split(Dynamic(), Flex(1))[0]
		b.TabItems("items", []Tab{
			{Label: "A", Width: Fixed(40)},
			{Label: "B", Icon: icon, Width: Dynamic()},
			{Label: "C", Width: Flex(1)},
			{Label: "D", Width: Flex(2)},
		}, &selected, style)
		got[1] = b.Width
		want[1] = 40 + width("B") + u.Theme.FontSize + u.Theme.Gap + 3*width("C") + 15
	})
	draw()
	if got != want {
		t.Fatalf("dynamic tab widths %v, want %v", got, want)
	}
}

func TestFittedStripsAndSpinner(t *testing.T) {
	var got, want [4]float32
	active := "doc"
	_, draw := widgetFrames(t, func(u *UI) {
		track := func(i int) *UI {
			c := u.Split(Dynamic(), Flex(1))[0]
			got[i] = c.Width
			return c
		}
		track(0).MenuBar("menu", []MenuItem{{Label: "File"}, {Label: "Edit"}})
		track(1).StatusBar(StatusItem{Text: "Ready"}, StatusItem{Text: "A"})
		track(2).Spinner("Wait")
		track(3).DocumentTabs("docs", []DocumentTab{{ID: "doc", Label: "Notes", Dirty: true}},
			&active, DocumentTabsOptions{MinWidth: 40})
		want = [4]float32{
			u.MeasureText("File").W + u.MeasureText("Edit").W + 48,
			2 * (u.MeasureText("Ready").W + 2*u.Theme.Gap),
			32 + u.Theme.Gap + u.MeasureText("Wait").W,
			u.MeasureText("Notes").W + 16 + 14 + 32,
		}
	})
	draw()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestDynamicSearchBar(t *testing.T) {
	label, query := "Find:", ""
	var got, want [3]float32
	var calls, clicks int
	s, draw := widgetFrames(t, func(u *UI) {
		calls++
		c := u.Split(Dynamic(), Flex(1), Dynamic())
		got = [3]float32{c[0].Width, c[1].Width, c[2].Width}
		style := LabelStyle{FontSize: 21}
		left, right := u.MeasureText(label, style).W, u.MeasureText("Go").W+14
		want = [3]float32{left, u.AvailableWidth() - left - right - 2*u.Theme.Gap, right}
		if c[2].Button("go", "Go", ButtonStyle{Padding: 7}) {
			clicks++
		}
		c[0].Label(label, style)
		c[1].TextField("query", "", &query)
	})
	draw()
	if got != want || s.hit(378, 30) != "go" {
		t.Fatalf("got %v, want %v; targets %+v", got, want, s.targets)
	}
	s.send("go", action{click: true})
	label = "Search files:"
	draw()
	draw()
	if got != want || calls != 4 || clicks != 1 {
		t.Fatalf("got %v, want %v; calls %d, clicks %d", got, want, calls, clicks)
	}
}

func TestFitContentPanel(t *testing.T) {
	var got, want Rect
	var enabled bool
	_, draw := widgetFrames(t, func(u *UI) {
		u.Box(BoxStyle{Height: u.AvailableHeight(), FitContent: true,
			HorizontalAlign: AlignCenter, VerticalAlign: AlignMiddle}, func(b *UI) {
			b.Panel(PanelStyle{Padding: 9}, func(p *UI) {
				p.Label("A")
				p.Checkbox("check", "Enable", &enabled)
				got = p.State("check").Bounds
			})
		})
		width := 10 + 16 + 10 + u.MeasureText("Enable").W + 4
		want = Rect{X: 200 - width/2, Y: 150 + u.Theme.Gap/2, W: width, H: u.Theme.Height}
	})
	draw()
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestBoxMeasuredStack(t *testing.T) {
	calls := 0
	height := float32(20)
	var canvas Rect
	s, draw := widgetFrames(t, func(u *UI) {
		u.Box(BoxStyle{Height: u.AvailableHeight(), ContentWidth: 120,
			HorizontalAlign: AlignCenter, VerticalAlign: AlignMiddle}, func(b *UI) {
			calls++
			b.Canvas(height, func(_ *Renderer, r Rect) error {
				canvas = r
				return nil
			})
			b.Columns(2)[0].Widget("button", 30, nil)
		})
	})
	draw()
	check := func() {
		t.Helper()
		y := 150 - (height+s.theme.Gap+30)/2
		if canvas != (Rect{X: 140, Y: y, W: 120, H: height}) ||
			s.hit(145, y+height+s.theme.Gap+5) != "button" || s.hit(145, y) != "" {
			t.Fatalf("canvas %+v, targets %+v", canvas, s.targets)
		}
	}
	check()
	height = 70
	draw()
	draw()
	check()
	if calls != 4 {
		t.Fatalf("layout ran %d times in four frames", calls)
	}
}

func TestScopedComponentFocusAndInput(t *testing.T) {
	var values [2]string
	var states [2]WidgetState
	request := true
	clearFocus := false
	s, draw := widgetFrames(t, func(u *UI) {
		cols := u.Columns(2)
		for i, key := range []string{"home/office", "home"} {
			cols[i].Scope(key, func(c *UI) {
				if i == 1 && request {
					c.Focus("name")
				}
				c.Panel(PanelStyle{}, func(p *UI) {
					p.ScrollArea("body", 90, nil, func(child *UI) {
						child.TextField("name", "", &values[i])
						child.Tooltip("name", "Name")
						child.ContextMenu("name", []MenuItem{{Label: "Reset"}})
					})
				})
				if clearFocus && c.Focused("name") {
					c.ClearFocus()
				}
				states[i] = c.State("name")
			})
		}
	})
	if states[0].Focused || !states[1].FocusGained || !s.editing() {
		t.Fatalf("initial focus %+v", states)
	}
	request = false
	s.send(s.focus, action{text: "Test"})
	draw()
	if values != [2]string{"", "Test"} || !states[1].Changed || states[1].FocusGained {
		t.Fatalf("scoped edit %q %+v", values, states)
	}
	s.contextClick(30, 35)
	draw()
	if s.popup == nil || !states[0].RightClicked || !states[1].FocusLost || states[1].Changed {
		t.Fatalf("scoped menu %+v", states)
	}
	clearFocus = true
	draw()
	if s.focus != "" || s.popup != nil {
		t.Fatal("ClearFocus left a focused menu")
	}
}

func TestProgrammaticFocusReveal(t *testing.T) {
	request := false
	s, draw := widgetFrames(t, func(u *UI) {
		u.ScrollArea("scroll", 60, nil, func(p *UI) {
			p.Space(150)
			p.Button("end", "End")
		})
		if request {
			u.Focus("end")
		}
	})
	request = true
	draw()
	request = false
	draw()
	if s.focus != "end" || s.views[0].offset != 128 || s.hit(35, 65) != "end" {
		t.Fatalf("focus %q offset %v hit %q", s.focus, s.views[0].offset, s.hit(35, 65))
	}
}

func TestVerticalRegionsAndCenter(t *testing.T) {
	var top, content, footer WidgetState
	s, _ := widgetFrames(t, func(u *UI) {
		if u.AvailableWidth() != 360 || u.AvailableHeight() != 260 {
			t.Fatal("incorrect root insets")
		}
		parts := u.SplitVertical(Fixed(30), Flex(1), Fixed(40))
		parts[2].Button("footer", "Done")
		parts[0].Button("top", "Header")
		if u.AvailableHeight() != 0 {
			t.Fatal("flex did not consume remaining height")
		}
		parts[1].Center(160, func(mid *UI) {
			mid.Panel(PanelStyle{Padding: 5}, func(p *UI) {
				cols := p.Columns(2)
				cols[1].Space(20)
				if p.AvailableHeight() != 144 {
					t.Fatalf("pending height %v", p.AvailableHeight())
				}
				cols[0].Space(10)
				content = p.Widget("body", p.AvailableHeight(), nil)
			})
		})
		top, footer = u.State("top"), u.State("footer")
	})
	if top.Bounds.H != 38 || top.Visible.H != 30 || content.Bounds != (Rect{X: 125, Y: 83, W: 150, H: 144}) || footer.Bounds.Y != 240 || s.limit != 0 {
		t.Fatalf("header %+v body %+v footer %+v limit %v", top, content, footer, s.limit)
	}
	if s.hit(25, 54) != "" {
		t.Fatal("overflow captured the inter-region gap")
	}
}

func TestWidgetDeferredAndClippedActivation(t *testing.T) {
	var result WidgetState
	draws := 0
	hidden, disabled := false, false
	s, draw := widgetFrames(t, func(u *UI) {
		u.Disabled(disabled, func(group *UI) {
			group.Panel(PanelStyle{}, func(p *UI) {
				if hidden {
					p.Space(400)
				}
				before := draws
				result = p.Widget("custom", 38, func(ctx WidgetContext) error {
					draws++
					if ctx.WidgetState != result {
						t.Fatal("state changed before deferred drawing")
					}
					return ctx.UI.DrawText("custom", ctx.Bounds)
				})
				if draws != before {
					t.Fatal("panel drew during layout")
				}
			})
		})
	})
	for range 2 {
		s.button(35, 40, true)
		s.button(35, 40, false)
	}
	draw()
	if !result.Clicked || !result.DoubleClicked || result.Pointer.X != 15 || result.Pointer.Y != 20 || !result.Focused {
		t.Fatalf("pointer %+v", result)
	}
	hidden = true
	s.send("custom", action{key: keyEnter})
	draw()
	if !result.Clicked || result.DoubleClicked || result.Visible.H != 0 || draws != 2 {
		t.Fatalf("clipped activation %+v draws=%d", result, draws)
	}
	disabled = true
	s.send("custom", action{key: keySpace})
	draw()
	if result.Clicked || !result.Disabled || s.focus != "" {
		t.Fatalf("disabled widget %+v", result)
	}
}

func TestDrawingPreservesCanvasClip(t *testing.T) {
	var r *Renderer
	red := Color{R: 255, A: 255}
	widgetFrames(t, func(u *UI) {
		r = u.r
		u.Center(100, func(p *UI) {
			p.Canvas(50, func(_ *Renderer, b Rect) error {
				s := LabelStyle{FontSize: 22, Height: 26, Align: AlignCenter}
				size := p.MeasureText("Hello\nHi", s)
				if size.H != 52 || size.W != p.MeasureText("Hello", s).W || size.W <= p.MeasureText("Hello").W {
					t.Fatalf("measurement %+v", size)
				}
				if err := p.DrawText("Hello", b, s); err != nil {
					return err
				}
				if err := p.DrawLine(Point{X: 0, Y: 25}, Point{X: 400, Y: 25}, red, 4); err != nil {
					return err
				}
				if err := p.DrawCircle(Point{X: 150, Y: 50}, 12, red); err != nil {
					return err
				}
				return p.DrawBorder(b, red, 2, 4)
			})
		})
	})
	software.Rasterize(&r.commands.Frame)
	img := r.commands.Frame.Pixels
	if img.RGBAAt(145, 50).R == 255 || img.RGBAAt(120, 25).R == 255 || img.RGBAAt(180, 25).R != 255 || img.RGBAAt(154, 50).R != 255 || img.RGBAAt(190, 69).R != 255 {
		t.Fatal("shape geometry or canvas clip incorrect after DrawText")
	}
}
