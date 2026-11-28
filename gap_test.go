//go:build !js

package wui

import (
	"strings"
	"testing"
)

func TestBoxGapAndEmptyChildren(t *testing.T) {
	hidden := When(false, func() Element { return Text("x") })
	tests := []struct {
		name string
		el   Element
		want string
	}{
		{"column gap 1", BoxStyled(Column, 1, Style{}, Text("a"), Text("b")), "a\n \nb"},
		{"column gap 2", BoxStyled(Column, 2, Style{}, Text("a"), Text("b")), "a\n \n \nb"},
		{"column gap 1 with hidden When", BoxStyled(Column, 1, Style{}, Text("a"), hidden, Text("b")), "a\n \nb"},
		{"column gap 0 with Empty", BoxStyled(Column, 0, Style{}, Text("a"), Empty(), Text("b")), "a\nb"},
		{"column with keyed Empty", BoxStyled(Column, 1, Style{}, Text("a"), Keyed("k", Empty()), Text("b")), "a\n \nb"},
		{"row gap 1 with Empty", BoxStyled(Row, 1, Style{}, Text("a"), Empty(), Text("b")), "a b"},
		{"leading and trailing Empty", BoxStyled(Column, 1, Style{}, Empty(), Text("a"), Empty()), "a"},
		{"only Empty children", BoxStyled(Column, 2, Style{}, Empty(), Empty()), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := RenderTUISized(tt.el, 20, 10); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCollapsedWrapRowKeepsItsGap(t *testing.T) {
	el := BoxEl{Direction: Row, Gap: 2, Wrap: true, Style: Style{Width: 10}, Children: []Element{
		BoxEl{Style: Style{Width: 8}, Children: []Element{Text("left")}},
		BoxEl{Style: Style{Width: 8}, Children: []Element{Text("right")}},
	}}
	lines := strings.Split(RenderTUISized(el, 40, 10), "\n")
	if len(lines) != 4 || strings.TrimSpace(lines[0]) != "left" || strings.TrimSpace(lines[3]) != "right" {
		t.Errorf("collapsed Gap:2 row should put 2 blank lines between panes, got %q", lines)
	}
}

func TestFillHeightColumnWithGapFitsItsHeight(t *testing.T) {
	el := BoxStyled(Column, 1, Style{Height: Fill},
		Text("top"), Grow(1, Text("middle")), Text("bottom"))
	out := RenderTUISized(el, 20, 10)
	if got := len(strings.Split(out, "\n")); got != 10 {
		t.Errorf("Fill-height column with Gap:1 is %d lines in a 10-line terminal:\n%s", got, out)
	}
}
