package wui

import "testing"

func TestBindingMatches(t *testing.T) {
	b := NewBinding("quit", Keys("q", "ctrl+c"), Help("q", "quit"))

	for _, key := range []string{"q", "ctrl+c"} {
		if !b.Matches(KeyMsg{Key: key}) {
			t.Errorf("Matches(%q) = false, want true", key)
		}
	}
	if b.Matches(KeyMsg{Key: "x"}) {
		t.Error(`Matches("x") = true, want false`)
	}
}

func TestBindingDisabledMatchesNothing(t *testing.T) {
	b := NewBinding("undo", Keys("u"), Help("u", "undo")).SetEnabled(false)

	if b.Matches(KeyMsg{Key: "u"}) {
		t.Error("disabled binding matched its key")
	}
	if b.Enabled() {
		t.Error("Enabled() = true after SetEnabled(false)")
	}
	// Re-enabling restores matching — bindings are values, so the
	// original must be unaffected by the copy.
	if !b.SetEnabled(true).Matches(KeyMsg{Key: "u"}) {
		t.Error("re-enabled binding did not match")
	}
	if b.Matches(KeyMsg{Key: "u"}) {
		t.Error("SetEnabled mutated the receiver")
	}
}

func TestBindingHelpKeyFallsBackToFirstKey(t *testing.T) {
	withHelp := NewBinding("up", Keys("up", "k"), Help("↑/k", "move up"))
	if got := withHelp.HelpKey(); got != "↑/k" {
		t.Errorf("HelpKey() = %q, want %q", got, "↑/k")
	}

	noHelp := NewBinding("up", Keys("up", "k"))
	if got := noHelp.HelpKey(); got != "up" {
		t.Errorf("HelpKey() = %q, want %q", got, "up")
	}
}

func TestKeyMapMatchPrefersFirstDeclared(t *testing.T) {
	km := NewKeyMap(
		NewBinding("first", Keys("x")),
		NewBinding("second", Keys("x")),
	)
	name, ok := km.Match(KeyMsg{Key: "x"})
	if !ok || name != "first" {
		t.Errorf("Match = (%q, %v), want (\"first\", true)", name, ok)
	}

	if _, ok := km.Match(KeyMsg{Key: "z"}); ok {
		t.Error("Match on unbound key returned ok")
	}
}

func TestKeyMapSetEnabledSkipsDisabledInMatch(t *testing.T) {
	km := NewKeyMap(
		NewBinding("undo", Keys("u"), Help("u", "undo")),
		NewBinding("other", Keys("u"), Help("u", "other")),
	).SetEnabled("undo", false)

	name, ok := km.Match(KeyMsg{Key: "u"})
	if !ok || name != "other" {
		t.Errorf("Match = (%q, %v), want (\"other\", true)", name, ok)
	}
}

func TestKeyMapHelpEntriesSkipsUndocumentedAndDisabled(t *testing.T) {
	km := NewKeyMap(
		NewBinding("inc", Keys("+"), Help("+", "increment")),
		NewBinding("internal", Keys("ctrl+d")), // no Help text
		NewBinding("undo", Keys("u"), Help("u", "undo")),
	).SetEnabled("undo", false)

	entries := km.HelpEntries()
	if len(entries) != 1 {
		t.Fatalf("HelpEntries() = %d entries, want 1: %+v", len(entries), entries)
	}
	if entries[0].Key != "+" || entries[0].Desc != "increment" {
		t.Errorf("entry = %+v", entries[0])
	}
}

func TestKeyMapShortHelp(t *testing.T) {
	km := NewKeyMap(
		NewBinding("inc", Keys("+"), Help("+", "increment")),
		NewBinding("quit", Keys("q"), Help("q", "quit")),
	)
	want := "+ increment • q quit"
	if got := km.ShortHelp(); got != want {
		t.Errorf("ShortHelp() = %q, want %q", got, want)
	}
}

func TestDispatchRunsFirstMatchingHandler(t *testing.T) {
	type incMsg struct{}
	type quitMsg struct{}

	handlers := []Handler{
		Bind(NewBinding("inc", Keys("+")), func() Msg { return incMsg{} }),
		Bind(NewBinding("quit", Keys("q")), func() Msg { return quitMsg{} }),
	}

	msg, ok := Dispatch(KeyMsg{Key: "q"}, handlers...)
	if !ok {
		t.Fatal("Dispatch returned ok=false for a bound key")
	}
	if _, isQuit := msg.(quitMsg); !isQuit {
		t.Errorf("Dispatch returned %T, want quitMsg", msg)
	}

	if _, ok := Dispatch(KeyMsg{Key: "z"}, handlers...); ok {
		t.Error("Dispatch returned ok=true for an unbound key")
	}
}

func TestKeyMapFromPreservesHandlerOrder(t *testing.T) {
	km := KeyMapFrom(
		Bind(NewBinding("a", Keys("a"), Help("a", "first")), nil),
		Bind(NewBinding("b", Keys("b"), Help("b", "second")), nil),
	)
	entries := km.HelpEntries()
	if len(entries) != 2 || entries[0].Desc != "first" || entries[1].Desc != "second" {
		t.Errorf("HelpEntries() = %+v", entries)
	}
}
