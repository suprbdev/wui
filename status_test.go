package wui

import (
	"strings"
	"testing"
)

func TestStatusBuilderSplitsSides(t *testing.T) {
	s := NewStatus().Left("a", "b").Right("c")
	left, right := s.sides()

	if len(left) != 2 || left[0].Text != "a" || left[1].Text != "b" {
		t.Errorf("left = %+v", left)
	}
	if len(right) != 1 || right[0].Text != "c" {
		t.Errorf("right = %+v", right)
	}
}

func TestPlainStatusLinePushesSidesApart(t *testing.T) {
	s := NewStatus().Left("left").Right("right")
	line := plainStatusLine(s, 20)

	if got := len([]rune(line)); got != 20 {
		t.Errorf("line width = %d, want 20: %q", got, line)
	}
	if !strings.HasPrefix(line, " left") {
		t.Errorf("line = %q, want it to start with %q", line, " left")
	}
	if !strings.HasSuffix(line, "right ") {
		t.Errorf("line = %q, want it to end with %q", line, "right ")
	}
}

func TestPlainStatusLineJoinsWithSeparator(t *testing.T) {
	s := NewStatus().Left("a", "b")
	if got := plainStatusLine(s, 40); !strings.Contains(got, "a │ b") {
		t.Errorf("line = %q, want it to contain %q", got, "a │ b")
	}

	custom := NewStatus().Left("a", "b").WithSeparator(" / ")
	if got := plainStatusLine(custom, 40); !strings.Contains(got, "a / b") {
		t.Errorf("line = %q, want it to contain %q", got, "a / b")
	}
}

// When the bar is too narrow for both sides, the right side (help text)
// is dropped rather than overlapping the left.
func TestPlainStatusLineDropsRightWhenTooNarrow(t *testing.T) {
	s := NewStatus().Left("filename.go").Right("q quit • ? help")
	line := plainStatusLine(s, 14)

	if strings.Contains(line, "quit") {
		t.Errorf("line = %q, want the right side dropped", line)
	}
	if !strings.Contains(line, "filename.go") {
		t.Errorf("line = %q, want the left side kept", line)
	}
}

func TestPlainStatusLineTruncatesOverlongLeft(t *testing.T) {
	s := NewStatus().Left("an extremely long status segment")
	line := plainStatusLine(s, 12)

	if got := len([]rune(line)); got > 12 {
		t.Errorf("line width = %d, want <= 12: %q", got, line)
	}
	if !strings.Contains(line, "…") {
		t.Errorf("line = %q, want an ellipsis marking the cut", line)
	}
}

func TestStatusHideAndEmpty(t *testing.T) {
	if !NewStatus().Empty() {
		t.Error("NewStatus().Empty() = false, want true")
	}
	if NewStatus().Left("x").Empty() {
		t.Error("Empty() = true for a status with items")
	}
	if !NewStatus().Left("x").Hide().Hidden {
		t.Error("Hide() did not set Hidden")
	}
}

// A StatusFunc returning an empty Status falls back to the default bar,
// so adding a custom segment never silently drops the web link.
func TestBuildStatusFallsBackToDefault(t *testing.T) {
	p := &Program{model: statusTestModel{}}
	p.cfg.keyMap = NewKeyMap(NewBinding("quit", Keys("q"), Help("q", "quit")))

	p.cfg.status = func(Model) Status { return NewStatus() }
	if got := p.buildStatus(); got.Empty() {
		t.Error("empty StatusFunc result did not fall back to the default")
	}

	p.cfg.status = func(Model) Status { return NewStatus().Left("custom") }
	got := p.buildStatus()
	if len(got.Items) != 1 || got.Items[0].Text != "custom" {
		t.Errorf("buildStatus() = %+v, want the app's own status", got.Items)
	}
}

func TestBuildStatusHiddenIsRespected(t *testing.T) {
	p := &Program{model: statusTestModel{}}
	p.cfg.keyMap = NewKeyMap(NewBinding("quit", Keys("q"), Help("q", "quit")))
	p.cfg.status = func(Model) Status { return NewStatus().Hide() }

	if !p.buildStatus().Hidden {
		t.Error("buildStatus() dropped Hidden, want it preserved")
	}
}

func TestDefaultStatusShowsKeyMapHelp(t *testing.T) {
	p := &Program{model: statusTestModel{}}
	p.cfg.keyMap = NewKeyMap(NewBinding("quit", Keys("q"), Help("q", "quit")))

	s := p.defaultStatus()
	_, right := s.sides()
	if len(right) != 1 || !strings.Contains(right[0].Text, "q quit") {
		t.Errorf("default status right side = %+v, want the key map help", right)
	}
}

type statusTestModel struct{}

func (statusTestModel) Init() Cmd                 { return nil }
func (m statusTestModel) Update(Msg) (Model, Cmd) { return m, nil }
func (statusTestModel) View() Element             { return Text("hi") }
