//go:build !js

package wui

import (
	"strings"
	"testing"
)

// trimLines drops trailing spaces from every line, so expectations do
// not depend on how far lipgloss pads each line.
func trimLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

func TestResponsiveEmptyVariantTakesNoSlot(t *testing.T) {
	r := func() Element { return Responsive(At(0, Empty()), At(30, Text("wide"))) }
	tests := []struct {
		name  string
		el    Element
		width int
		want  string
	}{
		{"column gap, empty picked", BoxStyled(Column, 1, Style{}, Text("a"), r(), Text("b")), 20, "a\n\nb"},
		{"column gap, content picked", BoxStyled(Column, 1, Style{}, Text("a"), r(), Text("b")), 40, "a\n\nwide\n\nb"},
		{"column no gap, empty picked", BoxStyled(Column, 0, Style{}, Text("a"), r(), Text("b")), 20, "a\nb"},
		{"row gap, empty picked", BoxStyled(Row, 1, Style{}, Text("a"), r(), Text("b")), 20, "a b"},
		{"keyed, empty picked", BoxStyled(Column, 1, Style{}, Text("a"), Keyed("k", r()), Text("b")), 20, "a\n\nb"},
		{"nested responsive", BoxStyled(Column, 1, Style{}, Text("a"),
			Responsive(At(0, r()), At(100, Text("huge"))), Text("b")), 20, "a\n\nb"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := trimLines(RenderTUISized(tt.el, tt.width, 10)); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDroppedResponsiveKeepsFocusPicksAligned(t *testing.T) {
	m := newRingModel(func(ringModel) Element {
		return BoxStyled(Column, 1, Style{},
			Responsive(At(0, Empty()), At(30, Button("Hidden", func() Msg { return testMsg("hidden") }))),
			Responsive(At(0, Button("Small", func() Msg { return testMsg("small") })), At(30, Button("Big", func() Msg { return testMsg("big") }))),
		)
	})
	a := newTrapAdapter(m)
	a.renderer.Width = 20
	a.View()
	key(a, "tab")
	if got := a.focus.FocusedID(); got != "btn:Small" {
		t.Fatalf("Tab focused %q, want btn:Small after an empty-picking Responsive", got)
	}
}
