package wui

// Color is a color value. In TUI it may be a hex string ("#ff0000"), a
// named ANSI color, or an ANSI index ("9"). In WASM it is passed through
// as CSS, with ANSI indices 0-15 translated to hex.
type Color string

// Fill, given as Style.Width or Style.Height, sizes an element to the
// full available space: the terminal in the TUI (minus the status bar
// row), the viewport in the browser. Intended for top-level layout
// containers — see Fullscreen, AppShell, Centered.
const Fill = -1

// Style holds presentation properties shared by both renderers.
// Width/Height are terminal cells in TUI and pixels in WASM.
//
// The zero Style is "no styling". Build styles by composition rather
// than by filling the struct literal by hand:
//
//	wui.NewStyle().Bold().FG("6").Pad(1, 2)
type Style struct {
	FG          Color
	BG          Color
	Bold        bool
	Italic      bool
	Underline   bool
	Faint       bool
	Strike      bool
	Padding     [4]int // top, right, bottom, left
	Margin      [4]int // top, right, bottom, left
	Width       int    // 0 = auto, Fill = all available width
	Height      int    // 0 = auto, Fill = all available height
	Border      bool
	BorderColor Color
	Align       Align // text alignment within Width; AlignStart = left

	// Grow is the element's flex-grow share when it is a direct child
	// of a Box: leftover space along the Box's axis is split between
	// growing children in proportion to their Grow values. 0 = fixed.
	Grow int

	// MinWidth floors the element's width in cells. With Grow it sets
	// the smallest acceptable size; in a wrapping Box it is the
	// threshold below which the row collapses to a column.
	MinWidth int
}

// NewStyle returns the zero Style, as the head of a builder chain.
func NewStyle() Style { return Style{} }

// Bold returns a copy with bold set.
func (s Style) SetBold(v bool) Style { s.Bold = v; return s }

// Italic returns a copy with italic set.
func (s Style) SetItalic(v bool) Style { s.Italic = v; return s }

// Underline returns a copy with underline set.
func (s Style) SetUnderline(v bool) Style { s.Underline = v; return s }

// Faint returns a copy with faint (dim) set.
func (s Style) SetFaint(v bool) Style { s.Faint = v; return s }

// Strike returns a copy with strikethrough set.
func (s Style) SetStrike(v bool) Style { s.Strike = v; return s }

// Fg returns a copy with the foreground color set.
func (s Style) Fg(c Color) Style { s.FG = c; return s }

// Bg returns a copy with the background color set.
func (s Style) Bg(c Color) Style { s.BG = c; return s }

// Pad returns a copy with padding set CSS-style: one value applies to
// all sides, two are vertical/horizontal, three are top/horizontal/
// bottom, four are top/right/bottom/left. Other counts are ignored.
func (s Style) Pad(v ...int) Style {
	if box, ok := boxValues(v); ok {
		s.Padding = box
	}
	return s
}

// Mar returns a copy with margin set, using the same shorthand rules as
// Pad.
func (s Style) Mar(v ...int) Style {
	if box, ok := boxValues(v); ok {
		s.Margin = box
	}
	return s
}

// W returns a copy with the width set. Pass Fill for all available
// width.
func (s Style) W(n int) Style { s.Width = n; return s }

// H returns a copy with the height set. Pass Fill for all available
// height.
func (s Style) H(n int) Style { s.Height = n; return s }

// Grown returns a copy with the flex-grow share set. It only has an
// effect on direct children of a Box.
func (s Style) Grown(n int) Style { s.Grow = n; return s }

// MinW returns a copy with the minimum width set.
func (s Style) MinW(n int) Style { s.MinWidth = n; return s }

// Bordered returns a copy with a border in the given color. Pass "" to
// use the current foreground color.
func (s Style) Bordered(c Color) Style {
	s.Border = true
	s.BorderColor = c
	return s
}

// Aligned returns a copy with text alignment set. It positions content
// inside the style's Width, so it has no visible effect without one.
func (s Style) Aligned(a Align) Style { s.Align = a; return s }

// Merge returns a copy of s with every non-zero field of other applied
// on top. Use it to layer a variant over a base style:
//
//	danger := base.Merge(wui.Style{FG: "9", Bold: true})
//
// Boolean attributes are additive — Merge can set them but never clears
// one already set in s.
func (s Style) Merge(other Style) Style {
	if other.FG != "" {
		s.FG = other.FG
	}
	if other.BG != "" {
		s.BG = other.BG
	}
	s.Bold = s.Bold || other.Bold
	s.Italic = s.Italic || other.Italic
	s.Underline = s.Underline || other.Underline
	s.Faint = s.Faint || other.Faint
	s.Strike = s.Strike || other.Strike
	if other.Padding != [4]int{} {
		s.Padding = other.Padding
	}
	if other.Margin != [4]int{} {
		s.Margin = other.Margin
	}
	if other.Width != 0 {
		s.Width = other.Width
	}
	if other.Height != 0 {
		s.Height = other.Height
	}
	if other.Border {
		s.Border = true
	}
	if other.BorderColor != "" {
		s.BorderColor = other.BorderColor
	}
	if other.Align != AlignStart {
		s.Align = other.Align
	}
	if other.Grow != 0 {
		s.Grow = other.Grow
	}
	if other.MinWidth != 0 {
		s.MinWidth = other.MinWidth
	}
	return s
}

// boxValues expands CSS-style shorthand into top/right/bottom/left.
func boxValues(v []int) ([4]int, bool) {
	switch len(v) {
	case 1:
		return [4]int{v[0], v[0], v[0], v[0]}, true
	case 2:
		return [4]int{v[0], v[1], v[0], v[1]}, true
	case 3:
		return [4]int{v[0], v[1], v[2], v[1]}, true
	case 4:
		return [4]int{v[0], v[1], v[2], v[3]}, true
	}
	return [4]int{}, false
}
