package wui

import (
	"fmt"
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
			[]string{"color:var(--wui-ansi-9,#ff0000);", "color:color-mix(in srgb,var(--wui-ansi-9,#ff0000) 55%,transparent);"}, nil},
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
		{"ansi fg", NewStyle().Fg("6"), []string{"color:var(--wui-ansi-6,#008080);"}, nil},
		{"ansi out of range", NewStyle().Fg("16"), []string{"color:16;"}, nil},
		{"border rounded", NewStyle().Bordered("4"), []string{"border:1px solid var(--wui-ansi-4,#000080);border-radius:"}, nil},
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

func TestProgressCSSRoutesColorsToVariables(t *testing.T) {
	got := progressCSS(NewStyle().Fg("10").Bg("8").SetBold(true))
	for _, w := range []string{
		"--wui-progress-fill:var(--wui-ansi-10,#00ff00);",
		"--wui-progress-track:var(--wui-ansi-8,#808080);",
		"font-weight:bold;",
	} {
		if !strings.Contains(got, w) {
			t.Errorf("progress css %q missing %q", got, w)
		}
	}
	if strings.Contains(got, "color:") && !strings.Contains(got, "--wui-progress") {
		t.Errorf("progress css %q must not set color directly", got)
	}
}

func TestBaseCSSDefinesEveryVariableItUses(t *testing.T) {
	for i := range cssPalette {
		v := fmt.Sprintf("--wui-ansi-%d:", i)
		if !strings.Contains(baseCSS, v) {
			t.Errorf("baseCSS does not define %s", v)
		}
	}
	defined := map[string]bool{}
	for _, line := range strings.Split(baseCSS, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "--wui-") {
			defined[line[:strings.Index(line, ":")]] = true
		}
	}
	optional := map[string]bool{"--wui-progress-fill": true, "--wui-progress-track": true}
	rest := baseCSS
	for {
		i := strings.Index(rest, "var(--wui-")
		if i < 0 {
			break
		}
		rest = rest[i+4:]
		name := rest[:strings.IndexAny(rest, ",)")]
		if !defined[name] && !optional[name] {
			t.Errorf("baseCSS uses undefined variable %s", name)
		}
	}
}

func TestClassedAndMergeCombineClasses(t *testing.T) {
	s := NewStyle().Classed("a", "b").Classed("b", " c ")
	if s.Class != "a b c" {
		t.Errorf("Classed = %q, want %q", s.Class, "a b c")
	}
	m := NewStyle().Classed("base").Merge(NewStyle().Classed("variant", "base"))
	if m.Class != "base variant" {
		t.Errorf("Merge classes = %q, want %q", m.Class, "base variant")
	}
	if got := styleToCSS(NewStyle().Classed("x")); got != "" {
		t.Errorf("Class must not produce inline CSS, got %q", got)
	}
}

func TestLightThemeOverridesEveryColorVariable(t *testing.T) {
	for _, line := range strings.Split(baseDarkCSS, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "--wui-") || !strings.Contains(line, "#") {
			continue
		}
		name := line[:strings.Index(line, ":")+1]
		if !strings.Contains(baseLightVars, name) {
			t.Errorf("light theme does not override %s", strings.TrimSuffix(name, ":"))
		}
	}
	for _, sel := range []string{`:root[data-wui-theme="light"]`, `(prefers-color-scheme: light) { :root[data-wui-theme="auto"]`} {
		if !strings.Contains(baseCSS, sel) {
			t.Errorf("baseCSS missing %s", sel)
		}
	}
}

func TestThemeString(t *testing.T) {
	for th, want := range map[Theme]string{ThemeDark: "dark", ThemeLight: "light", ThemeAuto: "auto", Theme(9): "dark"} {
		if got := th.String(); got != want {
			t.Errorf("Theme(%d).String() = %q, want %q", th, got, want)
		}
	}
}
