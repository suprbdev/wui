//go:build !js

package wui

import (
	"strings"
	"testing"
)

func TestRenderDividerEmbedsLabel(t *testing.T) {
	r := newTestRenderer()
	out := r.Render(Divider("Section", WithDividerStyle(Style{Width: 20})))

	if !strings.Contains(out, "Section") {
		t.Errorf("label missing: %q", out)
	}
	if !strings.HasPrefix(out, "──") {
		t.Errorf("rule does not lead the label: %q", out)
	}
	if got := len([]rune(out)); got != 20 {
		t.Errorf("width = %d, want 20: %q", got, out)
	}

	plain := r.Render(Divider("", WithDividerStyle(Style{Width: 8})))
	if plain != strings.Repeat("─", 8) {
		t.Errorf("unlabelled divider = %q", plain)
	}
}

func TestRenderProgressFillsProportionally(t *testing.T) {
	r := newTestRenderer()
	out := stripZones(r.zones, r.Render(Progress(0.5, WithProgressWidth(10), WithProgressLabel())))

	if got := strings.Count(out, "█"); got != 5 {
		t.Errorf("filled cells = %d, want 5: %q", got, out)
	}
	if got := strings.Count(out, "░"); got != 5 {
		t.Errorf("empty cells = %d, want 5: %q", got, out)
	}
	if !strings.Contains(out, "50%") {
		t.Errorf("label missing: %q", out)
	}
}

// Out-of-range values are clamped rather than overflowing the bar.
func TestRenderProgressClamps(t *testing.T) {
	r := newTestRenderer()

	full := r.Render(Progress(2, WithProgressWidth(4)))
	if got := strings.Count(full, "█"); got != 4 {
		t.Errorf("over-range filled = %d, want 4", got)
	}
	empty := r.Render(Progress(-1, WithProgressWidth(4)))
	if got := strings.Count(empty, "█"); got != 0 {
		t.Errorf("under-range filled = %d, want 0", got)
	}
}

func TestRenderSelectShowsCurrentOption(t *testing.T) {
	r := newTestRenderer()
	el := Select("size", []SelectOption{Opt("s", "Small"), Opt("m", "Medium")}, "m", nil)

	out := stripZones(r.zones, r.Render(el))
	if !strings.Contains(out, "Medium") {
		t.Errorf("current option not shown: %q", out)
	}
	if !strings.Contains(out, "<") || !strings.Contains(out, ">") {
		t.Errorf("cycling affordances missing: %q", out)
	}
}

func TestRenderTextAreaShowsValueAndPlaceholder(t *testing.T) {
	r := newTestRenderer()

	withValue := stripZones(r.zones, r.Render(
		TextArea("bio", WithAreaValue("line one\nline two"), WithAreaRows(3))))
	if !strings.Contains(withValue, "line one") || !strings.Contains(withValue, "line two") {
		t.Errorf("value not rendered: %q", withValue)
	}

	r2 := newTestRenderer()
	empty := stripZones(r2.zones, r2.Render(
		TextArea("note", WithAreaPlaceholder("say something"), WithAreaRows(2))))
	if !strings.Contains(empty, "say something") {
		t.Errorf("placeholder not rendered: %q", empty)
	}
}

// A Flex spacer absorbs the width left over by its siblings, pushing
// the last child to the right edge.
func TestRenderFlexSpacerPushesSiblingsApart(t *testing.T) {
	r := newTestRenderer()
	out := r.Render(BoxStyled(Row, 0, Style{Width: 20}, Text("L"), Flex(), Text("R")))

	line := strings.Split(out, "\n")[0]
	if !strings.HasPrefix(line, "L") {
		t.Errorf("line = %q, want it to start with L", line)
	}
	trimmed := strings.TrimRight(line, " ")
	if !strings.HasSuffix(trimmed, "R") {
		t.Errorf("line = %q, want R at the far end", line)
	}
	if got := len([]rune(trimmed)); got != 20 {
		t.Errorf("content width = %d, want 20: %q", got, line)
	}
}

func TestRenderFixedSpacer(t *testing.T) {
	r := newTestRenderer()
	out := r.Render(BoxStyled(Row, 0, Style{}, Text("a"), Spacer(3), Text("b")))
	if line := strings.Split(out, "\n")[0]; line != "a   b" {
		t.Errorf("line = %q, want %q", line, "a   b")
	}
}

func TestRenderEmptyProducesNothing(t *testing.T) {
	r := newTestRenderer()
	if out := r.Render(Empty()); out != "" {
		t.Errorf("Empty() rendered %q, want empty", out)
	}
}

func TestRenderSpinnerAdvancesWithFrame(t *testing.T) {
	r := newTestRenderer()
	first := r.Render(Spinner(0, WithSpinnerLabel("working")))
	second := r.Render(Spinner(1))

	if !strings.Contains(first, "working") {
		t.Errorf("label missing: %q", first)
	}
	if strings.TrimSpace(second) == "" {
		t.Error("spinner rendered nothing")
	}
	if strings.HasPrefix(first, second) {
		t.Errorf("frames 0 and 1 share a glyph: %q vs %q", first, second)
	}
}

// A TextArea keeps in-progress typing across re-renders, re-syncing only
// when the app changes the spec value — the same contract as Input.
func TestEnsureAreaPreservesTypingUntilSpecChanges(t *testing.T) {
	r := newTestRenderer()
	spec := TextAreaEl{ID: "bio", Value: "initial"}

	r.ensureArea(spec)
	r.setArea("bio", "user typed this")

	if got := r.ensureArea(spec); got != "user typed this" {
		t.Errorf("re-render clobbered typing: %q", got)
	}

	spec.Value = "set by app"
	if got := r.ensureArea(spec); got != "set by app" {
		t.Errorf("programmatic change ignored: %q", got)
	}
}

func TestCollectFocusablesIncludesSelectAndArea(t *testing.T) {
	tree := Box(Column,
		Select("size", Options("a", "b"), "a", nil),
		TextArea("bio"),
		Select("disabled-one", Options("a"), "a", nil, SelectDisabled()),
	)

	got := collectFocusables(tree, 80)
	if len(got) != 2 {
		t.Fatalf("focusables = %d, want 2: %+v", len(got), got)
	}
	if got[0].ID != "size" || got[0].Cycle == nil {
		t.Errorf("select focusable = %+v, want a Cycle func", got[0])
	}
	if got[1].ID != "bio" || !got[1].IsInput {
		t.Errorf("textarea focusable = %+v, want IsInput", got[1])
	}
}

func TestFormValuesIncludesAreaAndSelect(t *testing.T) {
	r := newTestRenderer()
	form := FormEl{Children: []Element{
		Input("name", WithValue("ada")),
		TextArea("bio", WithAreaValue("hello")),
		Select("size", Options("s", "m"), "m", nil),
	}}

	values := r.formValues(form)
	for id, want := range map[string]string{"name": "ada", "bio": "hello", "size": "m"} {
		if got := values[id]; got != want {
			t.Errorf("values[%q] = %q, want %q", id, got, want)
		}
	}
}

// A custom StatusFunc must not cost the app the link to its own web
// build — the link is prepended to whatever the app returns.
func TestBuildStatusKeepsWebLinkAlongsideCustomSegments(t *testing.T) {
	p := &Program{model: statusTestModel{}}
	p.cfg.status = func(Model) Status { return NewStatus().Left("custom") }
	p.adapter = &teaAdapter{serveURL: "http://localhost:8765"}

	got := p.buildStatus()
	if len(got.Items) != 2 {
		t.Fatalf("items = %+v, want the web link plus the custom segment", got.Items)
	}
	if !strings.Contains(got.Items[0].Text, "http://localhost:8765") {
		t.Errorf("first item = %q, want the web link", got.Items[0].Text)
	}
	if got.Items[1].Text != "custom" {
		t.Errorf("second item = %q, want %q", got.Items[1].Text, "custom")
	}

	// Hiding the bar still wins over the injected link.
	p.cfg.status = func(Model) Status { return NewStatus().Hide() }
	if hidden := p.buildStatus(); !hidden.Hidden || len(hidden.Items) != 0 {
		t.Errorf("hidden status = %+v, want no items", hidden)
	}
}

func TestFindInputAndAreaByID(t *testing.T) {
	tree := Box(Column,
		Card("c", Input("name", WithValue("v"))),
		Scroll(TextArea("bio", WithAreaValue("hello")), 5),
	)

	in := findInputByID(tree, "name")
	if in == nil || in.Value != "v" {
		t.Errorf("findInputByID = %+v, want the nested input", in)
	}
	if findInputByID(tree, "missing") != nil {
		t.Error("findInputByID found a nonexistent input")
	}

	area := findAreaByID(tree, "bio")
	if area == nil || area.Value != "hello" {
		t.Errorf("findAreaByID = %+v, want the nested textarea", area)
	}
	// A TextArea must not be mistaken for a TextInput and vice versa.
	if findInputByID(tree, "bio") != nil {
		t.Error("findInputByID matched a TextAreaEl")
	}
	if findAreaByID(tree, "name") != nil {
		t.Error("findAreaByID matched a TextInputEl")
	}
}
