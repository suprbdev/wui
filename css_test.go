package wui

import (
	"strings"
	"testing"
)

func TestStyleToCSSZero(t *testing.T) {
	if got := styleToCSS(Style{}); got != "" {
		t.Fatalf("zero style = %q, want empty", got)
	}
}

func TestStyleToCSSAttributes(t *testing.T) {
	tests := []struct {
		name  string
		style Style
		want  []string
		not   []string
	}{
		{"faint", NewStyle().SetFaint(true),
			[]string{"color:color-mix(in srgb,currentColor 55%,transparent);"}, nil},
		{"faint fg", NewStyle().SetFaint(true).Fg("9"),
			[]string{"color:#ff0000;", "color:color-mix(in srgb,#ff0000 55%,transparent);"}, nil},
		{"strike", NewStyle().SetStrike(true),
			[]string{"text-decoration:line-through;"}, []string{"underline"}},
		{"underline strike", NewStyle().SetStrike(true).SetUnderline(true),
			[]string{"text-decoration:underline line-through;"}, nil},
		{"align end", NewStyle().W(30).Aligned(AlignEnd),
			[]string{"width:30ch;", "text-align:right;"}, nil},
		{"align center", NewStyle().Aligned(AlignCenter),
			[]string{"text-align:center;"}, nil},
		{"align stretch", NewStyle().Aligned(AlignStretch),
			nil, []string{"text-align"}},
		{"ansi fg", NewStyle().Fg("6"), []string{"color:#008080;"}, nil},
		{"css fg", NewStyle().Fg("rebeccapurple"), []string{"color:rebeccapurple;"}, nil},
		{"fill width", NewStyle().W(Fill), []string{"width:100%;"}, nil},
		{"place center", NewStyle().MaxW(60).PlacedX(AlignCenter),
			[]string{"max-width:60ch;", "margin-left:auto;margin-right:auto;"}, nil},
		{"place without cap", NewStyle().PlacedX(AlignCenter), nil, []string{"margin-left"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := styleToCSS(tt.style)
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("css %q missing %q", got, w)
				}
			}
			for _, n := range tt.not {
				if strings.Contains(got, n) {
					t.Errorf("css %q must not contain %q", got, n)
				}
			}
			if got != "" && !strings.HasSuffix(got, ";") {
				t.Errorf("css %q not semicolon-terminated", got)
			}
		})
	}
}

func TestSpacerCSS(t *testing.T) {
	row := spacerCSS(3, true)
	if !strings.Contains(row, "3ch") || strings.Contains(row, "height") {
		t.Errorf("row spacer = %q: want width-only", row)
	}
	col := spacerCSS(3, false)
	if !strings.Contains(col, "height:3lh") || strings.Contains(col, "width") {
		t.Errorf("column spacer = %q: want height-only", col)
	}
	if got := spacerCSS(0, true); got != "flex:1 1 auto;" {
		t.Errorf("flex spacer = %q", got)
	}
}

func TestResponsiveWrapperIsAContainer(t *testing.T) {
	for _, inRow := range []bool{false, true} {
		outer, inner := responsiveWrapperCSS(40, inRow)
		if strings.Contains(outer+inner, "display:contents") {
			t.Errorf("inRow=%v: display:contents cannot be a size container", inRow)
		}
		for _, w := range []string{"container-type:inline-size;", "contain-intrinsic-inline-size:40ch;"} {
			if !strings.Contains(inner, w) {
				t.Errorf("inRow=%v: inner %q missing %q", inRow, inner, w)
			}
		}
		if !strings.Contains(outer, "minmax(0,max-content)") {
			t.Errorf("inRow=%v: outer %q must let the container shrink", inRow, outer)
		}
	}
}

func TestResponsiveCSS(t *testing.T) {
	el := Responsive(At(0, Text("a")), At(40, Text("b")), At(80, Text("c"))).(ResponsiveEl)
	got := responsiveCSS(2, el.Variants)
	for _, w := range []string{
		".wui-bp-2-0{display:none;}@container (not (width >= 40ch)){.wui-bp-2-0{display:revert;}}",
		"@container (width >= 40ch) and (not (width >= 80ch)){.wui-bp-2-1{display:revert;}}",
		"@container (width >= 80ch){.wui-bp-2-2{display:revert;}}",
	} {
		if !strings.Contains(got, w) {
			t.Errorf("responsive css missing %q in\n%s", w, got)
		}
	}
}

func TestResponsiveCSSNarrowestIsFallback(t *testing.T) {
	el := Responsive(At(20, Text("a")), At(40, Text("b"))).(ResponsiveEl)
	got := responsiveCSS(0, el.Variants)
	want := "@container (not (width >= 40ch)){.wui-bp-0-0{display:revert;}}"
	if !strings.Contains(got, want) {
		t.Errorf("first variant must show below its own MinWidth like pick(); got\n%s", got)
	}
}
