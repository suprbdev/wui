package wui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// StatusItem is one segment of the status line.
type StatusItem struct {
	// Text is the segment's content.
	Text string
	// Style overrides the bar's default styling for this segment.
	Style Style
	// Right pins the segment to the right-hand end of the bar. Items
	// keep their declared order within each side.
	Right bool
}

// Status is the content of the bottom status line: a list of segments
// plus the separator drawn between them.
//
// wui fills in defaults an app rarely wants to write itself — the web
// URL when WithWebServer is active, and the key map's short help when
// WithKeyMap is set — so a status line is usually one option, not a
// layout problem:
//
//	wui.NewProgram(m,
//	    wui.WithKeyMap(keys),
//	    wui.WithStatus(func(m wui.Model) wui.Status {
//	        return wui.NewStatus().Left(m.(model).filename).Right("ln 4")
//	    }),
//	)
type Status struct {
	Items []StatusItem

	// Separator is drawn between adjacent segments on the same side.
	// Empty means the default (" │ ").
	Separator string

	// Style overrides the bar's default appearance (reverse video in
	// the TUI, a bordered strip in HTML).
	Style Style

	// Hidden suppresses the bar entirely for this frame.
	Hidden bool
}

// NewStatus returns an empty Status, as the head of a builder chain.
func NewStatus() Status { return Status{} }

// Left appends left-aligned segments.
func (s Status) Left(texts ...string) Status {
	for _, t := range texts {
		s.Items = append(s.Items, StatusItem{Text: t})
	}
	return s
}

// Right appends right-aligned segments.
func (s Status) Right(texts ...string) Status {
	for _, t := range texts {
		s.Items = append(s.Items, StatusItem{Text: t, Right: true})
	}
	return s
}

// Item appends a fully specified segment.
func (s Status) Item(it StatusItem) Status {
	s.Items = append(s.Items, it)
	return s
}

// Styled appends a left-aligned segment with its own style.
func (s Status) Styled(text string, style Style) Status {
	s.Items = append(s.Items, StatusItem{Text: text, Style: style})
	return s
}

// WithSeparator sets the text drawn between adjacent segments.
func (s Status) WithSeparator(sep string) Status {
	s.Separator = sep
	return s
}

// WithStyle overrides the bar's default appearance.
func (s Status) WithStyle(style Style) Status {
	s.Style = style
	return s
}

// Hide suppresses the bar for this frame.
func (s Status) Hide() Status {
	s.Hidden = true
	return s
}

// Empty reports whether the bar has nothing to draw.
func (s Status) Empty() bool { return len(s.Items) == 0 }

// sides splits the items into left- and right-aligned groups, keeping
// declaration order within each.
func (s Status) sides() (left, right []StatusItem) {
	for _, it := range s.Items {
		if it.Right {
			right = append(right, it)
		} else {
			left = append(left, it)
		}
	}
	return left, right
}

func (s Status) separator() string {
	if s.Separator == "" {
		return " │ "
	}
	return s.Separator
}

// StatusFunc builds the status line for the current model state. It is
// called on every frame, after Update.
type StatusFunc func(Model) Status

// defaultStatus is the Status wui shows when the app supplies no
// StatusFunc: the web URL (when serving) on the left and the key map's
// short help on the right.
func (p *Program) defaultStatus() Status {
	var s Status
	if url := p.webStatusURL(); url != "" {
		s = s.Left("web ⇒ " + url)
	}
	if help := p.cfg.keyMap.ShortHelp(); help != "" {
		s = s.Right(help)
	}
	return s
}

// buildStatus resolves the status line for this frame: the app's
// StatusFunc when set, else the default.
//
// The web link is prepended to whatever the app returns rather than
// replaced by it — an app adding its own segments should never
// silently lose the link to its own web build. An app that wants the
// bar entirely to itself can return NewStatus().Hide() and draw its
// own, or pass WithoutStatusBar.
func (p *Program) buildStatus() Status {
	if p.cfg.status == nil {
		return p.defaultStatus()
	}
	s := p.cfg.status(p.model)
	if s.Hidden {
		return s
	}
	if s.Empty() {
		return p.defaultStatus()
	}
	if url := p.webStatusURL(); url != "" {
		link := StatusItem{Text: "web ⇒ " + url}
		s.Items = append([]StatusItem{link}, s.Items...)
	}
	return s
}

// plainStatusLine renders the bar's segments as a single line fitted to
// width, with left- and right-aligned groups pushed apart. It is shared
// by both renderers so the two platforms agree on ordering and
// separators; each then applies its own visual treatment.
func plainStatusLine(s Status, width int) string {
	left, right := s.sides()
	sep := s.separator()

	join := func(items []StatusItem) string {
		parts := make([]string, 0, len(items))
		for _, it := range items {
			if it.Text != "" {
				parts = append(parts, it.Text)
			}
		}
		return strings.Join(parts, sep)
	}

	l, r := join(left), join(right)
	if width <= 0 {
		if r == "" {
			return l
		}
		if l == "" {
			return r
		}
		return l + sep + r
	}

	// Reserve a leading and trailing space so text never touches the
	// screen edge.
	inner := width - 2
	if inner < 1 {
		inner = 1
	}
	lw, rw := ansi.StringWidth(l), ansi.StringWidth(r)
	if lw+rw+1 > inner {
		// Not enough room for both: the right side is supplementary
		// (help text), so drop it before truncating the left.
		if lw > inner {
			l = truncate(l, inner)
		}
		return " " + l + " "
	}
	pad := inner - lw - rw
	return " " + l + strings.Repeat(" ", pad) + r + " "
}

// truncate shortens s to at most n terminal cells, marking the cut
// with an ellipsis. It measures display width, so wide glyphs (CJK,
// emoji) count as the two cells they occupy.
func truncate(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= n {
		return s
	}
	if n == 1 {
		return ansi.Truncate(s, 1, "")
	}
	return ansi.Truncate(s, n, "…")
}
