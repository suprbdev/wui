//go:build !js

package wui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func dims(s string) (w, h int) {
	return lipgloss.Width(s), lipgloss.Height(s)
}

func TestBorderedSizesIncludeTheBorder(t *testing.T) {
	box := BoxStyled(Column, 0, Style{Width: 20, Height: 5, Border: true}, Text("hi"))
	if w, h := dims(RenderTUISized(box, 80, 24)); w != 20 || h != 5 {
		t.Errorf("bordered 20x5 box rendered %dx%d", w, h)
	}
	text := Text("hi", WithTextStyle(NewStyle().W(10).Bordered("")))
	if w, _ := dims(RenderTUISized(text, 80, 24)); w != 10 {
		t.Errorf("bordered Width:10 text rendered %d wide", w)
	}
	fill := BoxStyled(Column, 0, Style{Width: Fill, Border: true}, Text("hi"))
	if w, _ := dims(RenderTUISized(fill, 40, 10)); w != 40 {
		t.Errorf("bordered Fill box rendered %d wide in a 40-cell terminal", w)
	}
	area := TextArea("a", WithAreaRows(2), WithAreaStyle(NewStyle().W(30).Bordered("")))
	if w, h := dims(RenderTUISized(area, 80, 24)); w != 30 || h != 4 {
		t.Errorf("bordered 30-wide 2-row TextArea rendered %dx%d, want 30x4", w, h)
	}
}

func TestInputWithWidthScrollsInsteadOfWrapping(t *testing.T) {
	in := Input("i", WithValue("abcdefghijklmnopqrstuvwxyz"), func(e *TextInputEl) { e.Style = NewStyle().W(10) })
	if w, h := dims(RenderTUISized(in, 80, 24)); h != 1 || w != 10 {
		t.Errorf("Width:10 input rendered %dx%d, want 10x1", w, h)
	}
}

func TestTextAreaRowsCountWrappedLines(t *testing.T) {
	area := TextArea("a", WithAreaRows(2), WithAreaValue(strings.Repeat("x", 26)), WithAreaStyle(NewStyle().W(10)))
	if _, h := dims(RenderTUISized(area, 80, 24)); h != 2 {
		t.Errorf("2-row TextArea with a long line rendered %d rows", h)
	}
}

func TestLongCardTitleKeepsCardWidth(t *testing.T) {
	card := Card("A very long card title here", Text("x"), WithCardStyle(NewStyle().W(16)))
	if w, _ := dims(RenderTUISized(card, 80, 24)); w != 16 {
		t.Errorf("Width:16 card with a long title rendered %d wide", w)
	}
}

func TestDividerFitsItsPane(t *testing.T) {
	out := RenderTUISized(Split(Divider("x"), Text("y")), 60, 3)
	if _, h := dims(out); h != 1 {
		t.Errorf("Split of a divider and text took %d rows, want 1:\n%s", h, out)
	}
}

func TestCollapsedRowRendersChildrenAtFullWidth(t *testing.T) {
	el := Sidebar(Text("side"), Responsive(At(0, Text("NARROW")), At(50, Text("WIDE"))))
	out := RenderTUISized(el, 60, 10)
	if !strings.Contains(out, "WIDE") || strings.Contains(out, "NARROW") {
		t.Errorf("collapsed sidebar at 60 cols should give the main pane the full width:\n%s", out)
	}
}

func TestStatusLineMeasuresCells(t *testing.T) {
	line := plainStatusLine(NewStatus().Left("界界界界界界界界界界").Right("help"), 20)
	if w := lipgloss.Width(line); w > 20 {
		t.Errorf("status line is %d cells for width 20: %q", w, line)
	}
	if got := truncate("界界界", 5); lipgloss.Width(got) > 5 {
		t.Errorf("truncate to 5 cells gave %q (%d cells)", got, lipgloss.Width(got))
	}
}
