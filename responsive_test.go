package wui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	zone "github.com/lrstanley/bubblezone"
)

// renderAt renders el as a terminal of the given size would.
func renderAt(el Element, width, height int) string {
	z := zone.New()
	defer z.Close()
	r := newTUIRenderer(width, height, z)
	return z.Scan(r.Render(el))
}

func TestResponsiveSortsVariants(t *testing.T) {
	el := Responsive(
		At(80, Text("wide")),
		At(0, Text("narrow")),
		At(40, Text("mid")),
	).(ResponsiveEl)

	var got []int
	for _, v := range el.Variants {
		got = append(got, v.MinWidth)
	}
	if len(got) != 3 || got[0] != 0 || got[1] != 40 || got[2] != 80 {
		t.Fatalf("variants not sorted ascending: %v", got)
	}
}

func TestResponsivePicksByWidth(t *testing.T) {
	el := Responsive(
		At(0, Text("narrow")),
		At(40, Text("mid")),
		At(80, Text("wide")),
	).(ResponsiveEl)

	cases := []struct {
		avail int
		want  string
	}{
		{0, "narrow"}, {1, "narrow"}, {39, "narrow"},
		{40, "mid"}, {79, "mid"},
		{80, "wide"}, {200, "wide"},
	}
	for _, c := range cases {
		got := el.pick(c.avail).(TextEl).Content
		if got != c.want {
			t.Errorf("pick(%d) = %q, want %q", c.avail, got, c.want)
		}
	}
}

// Below every breakpoint the narrowest variant must still render, so a
// Responsive never draws nothing.
func TestResponsiveBelowAllBreakpointsUsesNarrowest(t *testing.T) {
	el := Responsive(At(40, Text("mid")), At(80, Text("wide"))).(ResponsiveEl)
	if got := el.pick(10).(TextEl).Content; got != "mid" {
		t.Fatalf("pick(10) = %q, want the narrowest variant %q", got, "mid")
	}
}

func TestResponsiveEmptyIsSafe(t *testing.T) {
	el := Responsive().(ResponsiveEl)
	if _, ok := el.pick(80).(EmptyEl); !ok {
		t.Fatalf("empty Responsive did not pick Empty, got %T", el.pick(80))
	}
	if out := renderAt(el, 80, 24); strings.TrimSpace(out) != "" {
		t.Fatalf("empty Responsive rendered %q", out)
	}
}

// The variant is chosen from the terminal width when nothing narrower
// constrains the element.
func TestResponsiveUsesTerminalWidthAtRoot(t *testing.T) {
	el := Responsive(At(0, Text("narrow")), At(60, Text("wide")))

	if out := renderAt(el, 100, 10); !strings.Contains(out, "wide") {
		t.Errorf("at 100 cols got %q, want the wide variant", out)
	}
	if out := renderAt(el, 30, 10); !strings.Contains(out, "narrow") {
		t.Errorf("at 30 cols got %q, want the narrow variant", out)
	}
}

// A Responsive inside a narrow sized Box must see the Box's inner
// width, not the terminal width — the container-relative promise.
func TestResponsiveUsesContainerWidth(t *testing.T) {
	inner := Responsive(At(0, Text("narrow")), At(60, Text("wide")))
	// A 30-cell column inside a 200-cell terminal.
	tree := BoxStyled(Column, 0, NewStyle().W(30), inner)

	out := renderAt(tree, 200, 10)
	if !strings.Contains(out, "narrow") {
		t.Errorf("inside a 30-cell box got %q, want the narrow variant", out)
	}
	if strings.Contains(out, "wide") {
		t.Errorf("narrow container rendered the wide variant: %q", out)
	}
}

// Padding eats into the width available to children.
func TestResponsiveAccountsForPadding(t *testing.T) {
	inner := Responsive(At(0, Text("narrow")), At(40, Text("wide")))
	// 44 cells wide with 4 columns of padding either side leaves 36.
	tree := BoxStyled(Column, 0, NewStyle().W(44).Pad(0, 4), inner)

	if out := renderAt(tree, 200, 10); !strings.Contains(out, "narrow") {
		t.Errorf("with padding got %q, want the narrow variant", out)
	}
}

// A Card's child sees the width inside the border and padding.
func TestResponsiveInsideCard(t *testing.T) {
	inner := Responsive(At(0, Text("narrow")), At(40, Text("wide")))
	tree := Card("T", inner, WithCardStyle(NewStyle().W(30)))

	if out := renderAt(tree, 200, 10); !strings.Contains(out, "narrow") {
		t.Errorf("inside a 30-cell card got %q, want the narrow variant", out)
	}
}

// Walk must see every variant so lookups and tests can find controls
// that are hidden at the current width.
func TestResponsiveChildrenExposesAllVariants(t *testing.T) {
	el := Responsive(At(0, Text("a")), At(40, Text("b")), At(80, Text("c")))
	var seen []string
	Walk(el, func(e Element) bool {
		if t, ok := e.(TextEl); ok {
			seen = append(seen, t.Content)
		}
		return true
	})
	if len(seen) != 3 {
		t.Fatalf("Walk saw %v, want all three variants", seen)
	}
}

// Focus, unlike Walk, must only see the visible variant: tabbing to a
// control that is not on screen would be a dead stop.
func TestResponsiveFocusOnlyVisibleVariant(t *testing.T) {
	tree := Responsive(
		At(0, Button("narrow-btn", func() Msg { return nil }, WithID("narrow"))),
		At(60, Button("wide-btn", func() Msg { return nil }, WithID("wide"))),
	)

	ids := func(fs []focusable) []string {
		out := make([]string, 0, len(fs))
		for _, f := range fs {
			out = append(out, f.ID)
		}
		return out
	}

	got := ids(collectFocusables(tree, 100))
	if len(got) != 1 || got[0] != "btn:wide" {
		t.Errorf("at 100 cols focusables = %v, want just the wide button", got)
	}
	got = ids(collectFocusables(tree, 20))
	if len(got) != 1 || got[0] != "btn:narrow" {
		t.Errorf("at 20 cols focusables = %v, want just the narrow button", got)
	}
}

func TestResponsiveText(t *testing.T) {
	el := ResponsiveText(NewStyle(), TextAt(0, "err"), TextAt(40, "connection failed"))
	if out := renderAt(el, 100, 10); !strings.Contains(out, "connection failed") {
		t.Errorf("wide render = %q", out)
	}
	if out := renderAt(el, 20, 10); !strings.Contains(strings.TrimSpace(out), "err") {
		t.Errorf("narrow render = %q", out)
	}
}

// A centered Column must center against its own width, not against its
// widest child — the bug that left a banner hugging the left edge.
func TestCenteredXCentersAgainstContainer(t *testing.T) {
	tree := BoxStyled(Column, 0, NewStyle().W(40),
		CenteredX(Text("hi")),
	)
	out := renderAt(tree, 80, 10)
	line := strings.Split(out, "\n")[0]

	lead := len(line) - len(strings.TrimLeft(line, " "))
	if lead < 15 || lead > 21 {
		t.Fatalf("expected %q centered in 40 cells, got %d leading spaces: %q", "hi", lead, line)
	}
}

// CenteredX must not claim vertical space, so it is safe as an
// AppShell body where Centered would push the chrome off screen.
func TestCenteredXDoesNotFillHeight(t *testing.T) {
	out := renderAt(CenteredX(Text("x")), 40, 20)
	if got := lipgloss.Height(strings.TrimRight(out, "\n")); got != 1 {
		t.Fatalf("CenteredX height = %d, want 1", got)
	}
}

func TestAlignedXEnd(t *testing.T) {
	tree := BoxStyled(Column, 0, NewStyle().W(20), AlignedX(AlignEnd, Text("hi")))
	line := strings.Split(renderAt(tree, 80, 10), "\n")[0]
	if !strings.HasSuffix(strings.TrimRight(line, " "), "hi") {
		t.Fatalf("AlignEnd did not right-align: %q", line)
	}
	if lead := len(line) - len(strings.TrimLeft(line, " ")); lead < 15 {
		t.Fatalf("AlignEnd left only %d leading spaces: %q", lead, line)
	}
}

// AlignStart must stay the default behaviour.
func TestAlignedXStartUnchanged(t *testing.T) {
	tree := BoxStyled(Column, 0, NewStyle().W(20), AlignedX(AlignStart, Text("hi")))
	line := strings.Split(renderAt(tree, 80, 10), "\n")[0]
	if !strings.HasPrefix(line, "hi") {
		t.Fatalf("AlignStart moved content: %q", line)
	}
}

// A Column with a fixed height must not let an oversized growing child
// push its later siblings out of view: AppShell's footer has to stay on
// screen even when the body overflows.
func TestColumnClipsOverflowingGrowChild(t *testing.T) {
	tall := make([]Element, 40)
	for i := range tall {
		tall[i] = Text("body line")
	}
	tree := AppShell(
		Text("HEADER"),
		Box(Column, tall...),
		Text("FOOTER"),
	)

	out := strings.TrimRight(RenderTUISized(tree, 40, 12), "\n")
	lines := strings.Split(out, "\n")
	if len(lines) > 12 {
		t.Fatalf("frame is %d rows, want at most 12", len(lines))
	}
	if !strings.Contains(lines[0], "HEADER") {
		t.Errorf("header missing: %q", lines[0])
	}
	if last := lines[len(lines)-1]; !strings.Contains(last, "FOOTER") {
		t.Errorf("footer pushed off screen, last line is %q", last)
	}
}

// Clipping must leave a Column that already fits completely alone.
func TestColumnDoesNotClipWhenItFits(t *testing.T) {
	tree := AppShell(Text("HEADER"), Box(Column, Text("a"), Text("b")), Text("FOOTER"))
	out := RenderTUISized(tree, 40, 20)
	for _, want := range []string{"HEADER", "a", "b", "FOOTER"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q missing from a frame that fits:\n%s", want, out)
		}
	}
}
