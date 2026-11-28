//go:build !js

package wui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	zone "github.com/lrstanley/bubblezone"
)

// ringModel renders whatever view func returns and records every Msg
// its Update receives, so tests can drive focus and routing.
type ringModel struct {
	view  func(m ringModel) Element
	msgs  *[]Msg
	views *int
	state map[string]bool
}

func newRingModel(view func(m ringModel) Element) ringModel {
	return ringModel{view: view, msgs: new([]Msg), views: new(int), state: map[string]bool{}}
}

func (m ringModel) Init() Cmd { return nil }

func (m ringModel) Update(msg Msg) (Model, Cmd) {
	*m.msgs = append(*m.msgs, msg)
	return m, nil
}

func (m ringModel) View() Element {
	*m.views++
	return m.view(m)
}

func key(a *teaAdapter, k string) {
	var m tea.KeyMsg
	switch k {
	case "tab":
		m = tea.KeyMsg{Type: tea.KeyTab}
	case "enter":
		m = tea.KeyMsg{Type: tea.KeyEnter}
	default:
		m = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
	a.handleKey(m)
	a.View()
}

func lastMsg(m ringModel) Msg {
	if len(*m.msgs) == 0 {
		return nil
	}
	return (*m.msgs)[len(*m.msgs)-1]
}

func TestDisabledInputsAreNotFocusable(t *testing.T) {
	fs := collectFocusables(Box(Column,
		Input("off", WithValue("keep"), func(e *TextInputEl) { e.Disabled = true }),
		TextArea("area-off", AreaDisabled()),
		Input("on"),
	), 80, nil)
	if len(fs) != 1 || fs[0].ID != "on" {
		t.Fatalf("focus ring = %+v, want only the enabled input", fs)
	}
}

func TestFocusFollowsIDNotPosition(t *testing.T) {
	m := newRingModel(func(m ringModel) Element {
		btn := func(name string) Element {
			return Button(name, func() Msg { return testMsg(name) })
		}
		if m.state["hideB"] {
			return Box(Column, btn("a"), btn("c"))
		}
		return Box(Column, btn("a"), btn("b"), btn("c"))
	})
	a := newTrapAdapter(m)
	a.View()
	key(a, "tab")
	key(a, "tab")
	if got := a.focus.FocusedID(); got != "btn:b" {
		t.Fatalf("focused %q, want btn:b", got)
	}
	m.state["hideB"] = true
	a.View()
	if got := a.focus.FocusedID(); got != "" {
		t.Fatalf("focus slid onto %q after its control left the view, want none", got)
	}
	key(a, "enter")
	if got := lastMsg(m); got == testMsg("c") {
		t.Fatal("Enter activated the control that took the removed button's place")
	}
}

func TestIDlessControlsNeverLookFocused(t *testing.T) {
	r := newTUIRenderer(40, 5, zone.New())
	r.Render(Box(Column, Input(""), Checkbox("", "box", false, nil)))
	if st, ok := r.inputs[""]; ok && st.model.Focused() {
		t.Error("an input without an ID is focused while nothing has focus")
	}
	if fs := collectFocusables(Checkbox("", "box", false, nil), 80, nil); len(fs) != 0 {
		t.Errorf("checkbox without an ID joined the ring: %+v", fs)
	}
}

func TestEnterUsesTheVisibleResponsiveVariant(t *testing.T) {
	m := newRingModel(func(ringModel) Element {
		return Responsive(
			At(0, Input("q", WithOnSubmit(func(string) Msg { return testMsg("narrow") }))),
			At(60, Input("q", WithOnSubmit(func(string) Msg { return testMsg("wide") }))),
		)
	})
	a := newTrapAdapter(m)
	a.View()
	key(a, "tab")
	key(a, "enter")
	if got := lastMsg(m); got != testMsg("wide") {
		t.Fatalf("Enter dispatched %v at width 80, want the visible (wide) variant's OnSubmit", got)
	}
}

func TestButtonsSharingALabelActivateThemselves(t *testing.T) {
	m := newRingModel(func(ringModel) Element {
		return Box(Column,
			Button("Delete", func() Msg { return testMsg("first") }),
			Button("Delete", func() Msg { return testMsg("second") }),
		)
	})
	a := newTrapAdapter(m)
	a.View()
	key(a, "tab")
	key(a, "tab")
	if got := a.focus.FocusedID(); got != "btn:Delete#2" {
		t.Fatalf("focused %q, want the second button's own key", got)
	}
	key(a, "enter")
	if got := lastMsg(m); got != testMsg("second") {
		t.Fatalf("Enter on the second Delete dispatched %v", got)
	}
}

func TestKeystrokeBuildsTheViewTwiceAtMost(t *testing.T) {
	m := newRingModel(func(ringModel) Element { return Input("q") })
	a := newTrapAdapter(m)
	a.View()
	key(a, "tab")
	*m.views = 0
	key(a, "x")
	if *m.views > 2 {
		t.Errorf("one keystroke built the view %d times, want at most 2 (route + render)", *m.views)
	}
}

func TestClickingSelectInFormCyclesWithoutSubmitting(t *testing.T) {
	m := newRingModel(func(ringModel) Element {
		return Form(func(map[string]string) Msg { return testMsg("submitted") },
			Select("sel", Options("a", "b"), "a", func(v string) Msg { return testMsg("sel=" + v) }),
		)
	})
	a := newTrapAdapter(m)
	a.View()
	var z *zone.ZoneInfo
	for i := 0; i < 100 && (z == nil || z.IsZero()); i++ {
		time.Sleep(5 * time.Millisecond)
		z = a.zones.Get("sel")
	}
	if z == nil || z.IsZero() {
		t.Fatal("select zone never registered")
	}
	a.handleMouse(tea.MouseMsg{X: z.StartX, Y: z.StartY, Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft})
	if got := lastMsg(m); got != testMsg("sel=b") {
		t.Fatalf("click on a Select dispatched %v, want it to cycle to b", got)
	}
}

func TestPasteIntoTextArea(t *testing.T) {
	m := newRingModel(func(ringModel) Element {
		return TextArea("notes", WithAreaOnChange(func(s string) Msg { return testMsg(s) }))
	})
	a := newTrapAdapter(m)
	a.View()
	key(a, "tab")
	a.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("hello world"), Paste: true})
	if got := lastMsg(m); got != testMsg("hello world") {
		t.Fatalf("paste produced %v, want the pasted text", got)
	}
	a.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x"), Alt: true})
	if got := lastMsg(m); got != testMsg("hello world") {
		t.Errorf("alt+x inserted text: %v", got)
	}
}

func TestInputStateIsDroppedWhenTheControlLeaves(t *testing.T) {
	r := newTUIRenderer(40, 5, zone.New())
	with := Box(Column, Input("q"), TextArea("t"))
	r.Render(with)
	in := r.ensureInput(TextInputEl{ID: "q"})
	in.SetValue("typed")
	r.setArea("t", "draft")

	r.Render(Text("elsewhere"))
	if len(r.inputs) != 0 || len(r.areas) != 0 {
		t.Fatalf("state kept for controls no longer drawn: %d inputs, %d areas", len(r.inputs), len(r.areas))
	}
	out := r.Render(with)
	if strings.Contains(out, "typed") || strings.Contains(out, "draft") {
		t.Errorf("a returning control brought back stale text:\n%s", out)
	}
}

func TestTabRingFollowsTheVariantThePaneDraws(t *testing.T) {
	m := newRingModel(func(ringModel) Element {
		return Sidebar(
			Responsive(
				At(0, Button("Small", func() Msg { return testMsg("small") })),
				At(60, Button("Big", func() Msg { return testMsg("big") })),
			),
			Text("main"),
		)
	})
	a := newTrapAdapter(m)
	a.renderer.Width = 100
	out := a.View()
	if !strings.Contains(out, "Small") {
		t.Fatalf("the 24-cell pane should draw the Small variant:\n%s", out)
	}
	key(a, "tab")
	if got := a.focus.FocusedID(); got != "btn:Small" {
		t.Fatalf("Tab focused %q, want the drawn btn:Small", got)
	}
	key(a, "enter")
	if got := lastMsg(m); got != testMsg("small") {
		t.Fatalf("Enter dispatched %v", got)
	}
}
