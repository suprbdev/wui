//go:build !js

package wui

import zone "github.com/lrstanley/bubblezone"

// RenderTUI renders an element tree to the string the TUI renderer
// would draw, without running a Program: no focus, fresh input state,
// mouse-zone markers stripped. Intended for snapshot tests of Views.
// It assumes an 80x24 terminal; use RenderTUISized to pick the size.
func RenderTUI(el Element) string {
	return RenderTUISized(el, 80, 24)
}

// RenderTUISized is RenderTUI at an explicit terminal size. Use it to
// test how a view responds to width — Responsive variants, Sidebar
// collapse, Fill sizing — without running a Program.
func RenderTUISized(el Element, width, height int) string {
	z := zone.New()
	defer z.Close()
	r := newTUIRenderer(width, height, z)
	return z.Scan(r.Render(el))
}
