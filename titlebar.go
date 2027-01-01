package goi

// DecorationMode selects the decoration policy for Goi Linux, Cocoa and Win32.
type DecorationMode uint8

const (
	// DecorationsAuto prefers native decorations and falls back to Goi on Wayland.
	DecorationsAuto DecorationMode = iota
	// DecorationsClient always uses Goi's title bar outside fullscreen.
	DecorationsClient
)

type WindowButton uint8

const (
	MinimizeButton WindowButton = iota + 1
	MaximizeButton              // toggles between maximize and restore
	CloseButton
)

// TitleBarStyle controls client decorations. Start with DefaultTitleBar and
// override the desired fields. Dimensions use the same units as UI widgets.
// Both button groups are listed from left to right. Omit a button to hide it.
type TitleBarStyle struct {
	// ResizeMargin is used on Wayland; AppKit owns resize edges on macOS.
	Height, Padding, ResizeMargin                      float32
	ButtonWidth, ButtonHeight, ButtonGap, ButtonRadius float32
	Left, Right                                        []WindowButton
	CenterTitle                                        bool
	Background, InactiveBackground                     Color
	Foreground, InactiveForeground                     Color
	Accent, Divider, Hover, Pressed, CloseHover        Color
	// DrawBar replaces the background and title. Buttons are drawn afterwards.
	// DrawButton replaces an entire button, including its hover feedback.
	DrawBar    func(TitleBarContext) error
	DrawButton func(TitleBarContext, ButtonContext) error
}

// TitleBarContext is valid only during the paint callback. Bounds covers the
// whole title bar. Content is the free space between the two button groups.
// Painting uses title-bar coordinates and does not change hit testing.
type TitleBarContext struct {
	Renderer        *Renderer
	Bounds, Content Rect
	State           WindowState
	DrawText        func(Rect, string, Color) error
}

type ButtonContext struct {
	Button           WindowButton
	Bounds           Rect
	Hovered, Pressed bool
}

// DefaultTitleBar returns an independent style matching the widget theme.
// It uses a fixed right-hand layout. Leave Options.TitleBar nil to follow
// the user's window_buttons preference automatically.
func DefaultTitleBar(t Theme) TitleBarStyle {
	return TitleBarStyle{
		Height: 40, Padding: 8, ResizeMargin: 5,
		ButtonWidth: 32, ButtonHeight: 28, ButtonGap: 4, ButtonRadius: t.Radius,
		Right:      []WindowButton{MinimizeButton, MaximizeButton, CloseButton},
		Background: colorOr(t.Header, t.Surface), InactiveBackground: t.Background,
		Foreground: t.Text, InactiveForeground: t.Muted,
		Accent: t.Accent, Divider: colorOr(t.Divider, t.Hover), Hover: t.Hover, Pressed: t.Muted,
		CloseHover: Color{R: 209, G: 55, B: 72, A: 255},
	}
}
