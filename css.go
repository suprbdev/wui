package wui

import (
	"fmt"
	"strconv"
	"strings"
)

// cssPalette maps ANSI color indices 0-15 to hex colors for use in
// CSS, since ANSI indices are meaningless to the browser.
var cssPalette = [16]string{
	"#000000", "#800000", "#008000", "#808000",
	"#000080", "#800080", "#008080", "#c0c0c0",
	"#808080", "#ff0000", "#00ff00", "#ffff00",
	"#0000ff", "#ff00ff", "#00ffff", "#ffffff",
}

// faintMix is how much of the text color a Faint style keeps, as a
// color-mix percentage against transparent.
const faintMix = 55

// styleToCSS renders s as inline CSS declarations, each terminated by a
// semicolon, or "" for the zero Style. Sizes are terminal cells: ch
// horizontally and lh vertically, with an em fallback before each lh
// declaration for browsers without the unit.
func styleToCSS(s Style) string {
	var b strings.Builder
	decl := func(format string, args ...any) {
		fmt.Fprintf(&b, format, args...)
		b.WriteByte(';')
	}

	color := ""
	if s.FG != "" {
		color = resolveCSSColor(s.FG)
	}
	switch {
	case s.Faint && color != "":
		decl("color:%s", color)
		decl("color:color-mix(in srgb,%s %d%%,transparent)", color, faintMix)
	case s.Faint:
		decl("color:color-mix(in srgb,currentColor %d%%,transparent)", faintMix)
	case color != "":
		decl("color:%s", color)
	}
	if s.BG != "" {
		decl("background-color:%s", resolveCSSColor(s.BG))
	}
	if s.Bold {
		decl("font-weight:bold")
	}
	if s.Italic {
		decl("font-style:italic")
	}
	switch {
	case s.Underline && s.Strike:
		decl("text-decoration:underline line-through")
	case s.Underline:
		decl("text-decoration:underline")
	case s.Strike:
		decl("text-decoration:line-through")
	}
	if ta := textAlignCSS(s.Align); ta != "" {
		decl("text-align:%s", ta)
	}
	if s.Width > 0 {
		decl("width:%dch", s.Width)
	} else if s.Width == Fill {
		decl("width:100%%;box-sizing:border-box;align-self:stretch")
	}
	if s.Height > 0 {
		decl("height:%dem;height:%dlh", s.Height, s.Height)
	} else if s.Height == Fill {
		// #wui-root is a flex column, so growing is how a top-level
		// element takes the whole viewport; min-height:0 lets nested
		// scroll areas shrink inside it.
		decl("flex:1 1 auto;min-height:0")
	}
	if s.Grow > 0 {
		decl("flex-grow:%d;min-width:0", s.Grow)
	}
	if s.MinWidth > 0 {
		decl("min-width:%dch", s.MinWidth)
	}
	if s.MaxWidth > 0 {
		decl("max-width:%dch;box-sizing:border-box", s.MaxWidth)
	}
	if s.MaxHeight > 0 {
		decl("max-height:%dem;max-height:%dlh", s.MaxHeight, s.MaxHeight)
	}
	if p := s.Padding; p != [4]int{} {
		decl("padding:%dem %dch %dem %dch", p[0], p[1], p[2], p[3])
		decl("padding:%dlh %dch %dlh %dch", p[0], p[1], p[2], p[3])
	}
	if m := s.Margin; m != [4]int{} {
		decl("margin:%dem %dch %dem %dch", m[0], m[1], m[2], m[3])
		decl("margin:%dlh %dch %dlh %dch", m[0], m[1], m[2], m[3])
	}
	// Auto margins place a capped block in the space it did not use.
	// They come after the margin shorthand so an explicit Margin sets
	// the vertical gaps without overriding the horizontal placement.
	if s.MaxWidth > 0 {
		switch s.PlaceX {
		case AlignCenter:
			decl("margin-left:auto;margin-right:auto")
		case AlignEnd:
			decl("margin-left:auto;margin-right:0")
		}
	}
	if s.Border {
		col := "currentColor"
		if s.BorderColor != "" {
			col = resolveCSSColor(s.BorderColor)
		}
		decl("border:1px solid %s;border-radius:var(--wui-radius,4px)", col)
	}
	return b.String()
}

// resolveCSSColor translates an ANSI index 0-15 to the base
// stylesheet's --wui-ansi-N variable, falling back to the classic hex
// color when the variable is undefined (WithoutBaseCSS), and passes any
// other value through as CSS.
func resolveCSSColor(c Color) string {
	if idx, err := strconv.Atoi(string(c)); err == nil && idx >= 0 && idx < 16 {
		return fmt.Sprintf("var(--wui-ansi-%d,%s)", idx, cssPalette[idx])
	}
	return string(c)
}

// progressCSS styles a <progress> bar. Its fill and track are browser
// pseudo-elements that color and background-color do not reach, so FG
// and BG are passed to the base stylesheet as the --wui-progress-fill
// and --wui-progress-track variables instead.
func progressCSS(s Style) string {
	var vars string
	if s.FG != "" {
		vars += "--wui-progress-fill:" + resolveCSSColor(s.FG) + ";"
	}
	if s.BG != "" {
		vars += "--wui-progress-track:" + resolveCSSColor(s.BG) + ";"
	}
	s.FG, s.BG = "", ""
	return vars + styleToCSS(s)
}

// textAlignCSS maps a Style's Align to text-align. AlignStart and
// AlignStretch emit nothing: start is the CSS default and stretch has
// no text analogue.
func textAlignCSS(a Align) string {
	switch a {
	case AlignCenter:
		return "center"
	case AlignEnd:
		return "right"
	}
	return ""
}

// alignItemsCSS maps Align to a CSS align-items value. AlignStart must
// be emitted explicitly: the CSS default is stretch, but the TUI joins
// children at their natural size, so flex-start is the parity default.
func alignItemsCSS(a Align) string {
	switch a {
	case AlignCenter:
		return "center"
	case AlignEnd:
		return "flex-end"
	case AlignStretch:
		return "stretch"
	default:
		return "flex-start"
	}
}

// justifyContentCSS maps a Box's Justify to justify-content. The
// zero value emits nothing — flex-start is already the CSS default.
func justifyContentCSS(a Align) string {
	switch a {
	case AlignCenter:
		return "center"
	case AlignEnd:
		return "flex-end"
	default:
		return ""
	}
}

// spacerCSS sizes a Spacer along its parent's main axis only, so a
// fixed Spacer in a Row adds columns without adding lines. A zero
// Size is a flex:1 stretch.
func spacerCSS(size int, inRow bool) string {
	if size <= 0 {
		return "flex:1 1 auto;"
	}
	if inRow {
		return fmt.Sprintf("flex:0 0 %dch;width:%dch;", size, size)
	}
	return fmt.Sprintf("flex:0 0 %dem;flex-basis:%dlh;height:%dem;height:%dlh;", size, size, size, size)
}

// responsiveWrapperCSS styles the two boxes around a Responsive
// element's variants: an outer grid that takes part in the parent's
// layout, and the inner inline-size container the variants query.
//
// The container must generate a box (display:contents cannot be a
// query container), and inline-size containment zeroes its intrinsic
// width, which would collapse it inside any shrink-to-fit parent. The
// widest breakpoint is handed back as contain-intrinsic-inline-size,
// and the outer grid's minmax(0,max-content) track uses it as the
// preferred width while letting the pair shrink to the space available:
// the container measures min(widest breakpoint, available width), the
// width the TUI resolves against.
func responsiveWrapperCSS(widest int, inRow bool) (outer, inner string) {
	outer = "display:grid;grid-template-columns:minmax(0,max-content);min-width:0;"
	if inRow {
		outer += "flex:0 1 auto;"
	}
	inner = fmt.Sprintf("container-type:inline-size;contain-intrinsic-inline-size:%dch;"+
		"display:flex;flex-direction:column;", widest)
	return outer, inner
}

// responsiveClass names variant i of the seq'th Responsive element in a
// render.
func responsiveClass(seq, i int) string {
	return fmt.Sprintf("wui-bp-%d-%d", seq, i)
}

// responsiveCSS returns the container-query rules that reveal exactly
// one variant of a Responsive element at any width. Variants must be
// sorted ascending by MinWidth; each is visible from its own MinWidth
// up to the next one, the last stays visible above, and the first is
// also the fallback below every breakpoint, matching ResponsiveEl.pick.
// Widths are in ch so they mean the same as TUI cells.
//
// Upper bounds are written as not (width >= N) rather than width < N:
// Chromium can report both width < N and width >= N as true for a
// fractional container width that lands on N, which would show two
// adjacent variants at once. Using the same comparison on both sides
// of a boundary keeps the bands disjoint.
func responsiveCSS(seq int, variants []Breakpoint) string {
	var css strings.Builder
	for i, v := range variants {
		cls := responsiveClass(seq, i)
		lower := v.MinWidth
		if i == 0 {
			lower = 0
		}
		var conds []string
		if lower > 0 {
			conds = append(conds, fmt.Sprintf("(width >= %dch)", lower))
		}
		if i+1 < len(variants) {
			conds = append(conds, fmt.Sprintf("(not (width >= %dch))", variants[i+1].MinWidth))
		}
		fmt.Fprintf(&css, ".%s{display:none;}", cls)
		if len(conds) == 0 {
			fmt.Fprintf(&css, ".%s{display:revert;}", cls)
			continue
		}
		fmt.Fprintf(&css, "@container %s{.%s{display:revert;}}", strings.Join(conds, " and "), cls)
	}
	return css.String()
}
