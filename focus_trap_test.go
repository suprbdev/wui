//go:build !js

package wui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	zone "github.com/lrstanley/bubblezone"
)

// trapModel exercises key routing around focused elements: it records
// every KeyMsg that reaches Update and renders a button, an input, and
// a select.
type trapModel struct {
	keys   []string
	clicks int
}

func (m trapModel) Init() Cmd { return nil }

func (m trapModel) Update(msg Msg) (Model, Cmd) {
	switch v := msg.(type) {
	case KeyMsg:
		m.keys = append(m.keys, v.Key)
	case trapClickMsg:
		m.clicks++
	}
	return m, nil
}

type trapClickMsg struct{}

func (m trapModel) View() Element {
	return Box(Column,
		Button("Fire", func() Msg { return trapClickMsg{} }),
		Input("name", WithValue("")),
		Select("env", Options("dev", "prd"), "dev", nil),
	)
}

func newTrapAdapter(m Model) *teaAdapter {
	zones := zone.New()
	return &teaAdapter{
		model:    m,
		renderer: newTUIRenderer(80, 24, zones),
		focus:    newTUIFocusManager(),
		zones:    zones,
	}
}

func press(a *teaAdapter, keys ...string) {
	for _, k := range keys {
		var m tea.KeyMsg
		switch k {
		case "tab":
			m = tea.KeyMsg{Type: tea.KeyTab}
		case "esc":
			m = tea.KeyMsg{Type: tea.KeyEscape}
		default:
			m = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		a.handleKey(m)
		// Render after each key, as the tea loop does — rendering is
		// what pushes focus into the underlying bubbles models.
		a.View()
	}
}

func appKeys(a *teaAdapter) []string {
	return a.model.(trapModel).keys
}

func TestFocusedButtonDoesNotTrapKeys(t *testing.T) {
	a := newTrapAdapter(trapModel{})
	press(a, "tab") // focus the button
	if got := a.focus.FocusedID(); got != "btn:Fire" {
		t.Fatalf("expected button focused, got %q", got)
	}
	press(a, "1", "q")
	got := appKeys(a)
	if len(got) != 2 || got[0] != "1" || got[1] != "q" {
		t.Fatalf("keys should fall through a focused button, got %v", got)
	}
}

func TestEscBlursFocusAndReachesApp(t *testing.T) {
	a := newTrapAdapter(trapModel{})
	press(a, "tab", "tab") // focus the input
	if got := a.focus.FocusedID(); got != "name" {
		t.Fatalf("expected input focused, got %q", got)
	}
	press(a, "esc")
	if got := a.focus.FocusedID(); got != "" {
		t.Fatalf("esc should blur, still focused %q", got)
	}
	if got := appKeys(a); len(got) != 1 || got[0] != "esc" {
		t.Fatalf("esc should also reach the app, got %v", got)
	}
	// After the blur, plain keys go to the app, not the input.
	press(a, "2")
	if got := appKeys(a); len(got) != 2 || got[1] != "2" {
		t.Fatalf("post-blur keys should reach the app, got %v", got)
	}
}

func TestFocusedInputStillConsumesTyping(t *testing.T) {
	a := newTrapAdapter(trapModel{})
	press(a, "tab", "tab") // focus the input
	press(a, "a", "1")
	if got := appKeys(a); len(got) != 0 {
		t.Fatalf("typing into a focused input must not leak to the app, got %v", got)
	}
	if got := a.renderer.inputs["name"].model.Value(); got != "a1" {
		t.Fatalf("input should hold typed text, got %q", got)
	}
}

func TestFocusedSelectPassesUnusedKeys(t *testing.T) {
	a := newTrapAdapter(trapModel{})
	press(a, "tab", "tab", "tab") // focus the select
	if got := a.focus.FocusedID(); got != "env" {
		t.Fatalf("expected select focused, got %q", got)
	}
	press(a, "5")
	if got := appKeys(a); len(got) != 1 || got[0] != "5" {
		t.Fatalf("keys a select ignores should fall through, got %v", got)
	}
}
