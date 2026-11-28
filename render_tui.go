//go:build !js

package wui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/lipgloss"
	ltable "github.com/charmbracelet/lipgloss/table"
	"github.com/charmbracelet/x/ansi"
	zone "github.com/lrstanley/bubblezone"
)

// ansiPalette maps ANSI color indices 0-15 to lipgloss colors.
var ansiPalette = [16]string{
	"0", "1", "2", "3", "4", "5", "6", "7",
	"8", "9", "10", "11", "12", "13", "14", "15",
}

// tuiRenderer walks an Element tree and produces an ANSI string. It is
// long-lived across renders so that stateful sub-widgets (text inputs)
// retain cursor position and blink state between frames.
type tuiRenderer struct {
	Width, Height int
	FocusedID     string

	// Reserved is the number of bottom rows the program keeps for
	// chrome (the status bar), excluded from what Fill-height layouts
	// may occupy.
	Reserved int

	// avail is the width in cells available to the element currently
	// being rendered, narrowed as the walk descends into containers
	// that resolve to a concrete size. Responsive elements read it to
	// choose their variant. Zero means "not yet constrained", in
	// which case the terminal width applies.
	avail int

	// buttonKeys numbers duplicate button focus keys during a render;
	// see focusKeys.
	buttonKeys focusKeys

	// picks records, in tree order, which variant each Responsive
	// element drew in the last frame. A variant is chosen from the width
	// of its pane, which only rendering knows, so the focus ring follows
	// these picks rather than re-deciding from the terminal width.
	picks []int

	// rendered records the input and text-area IDs drawn during the
	// current Render, so state for controls that left the view can be
	// dropped afterwards. Nil outside Render.
	rendered map[string]bool

	inputs map[string]*tuiInputState
	areas  map[string]*tuiAreaState
	zones  *zone.Manager
}

// availWidth is the width Responsive elements measure against: the
// nearest constrained ancestor's inner width, or the terminal width at
// the root.
func (r *tuiRenderer) availWidth() int {
	if r.avail > 0 {
		return r.avail
	}
	return r.Width
}

// withAvail runs render with the available width set to w, restoring
// the previous value afterwards. A non-positive w leaves it unchanged,
// so callers can pass an unresolved size without special-casing it.
func (r *tuiRenderer) withAvail(w int, render func() string) string {
	if w <= 0 {
		return render()
	}
	prev := r.avail
	r.avail = w
	defer func() { r.avail = prev }()
	return render()
}

// tuiAreaState holds the live text of a TextArea plus the spec value it
// was last synced from, mirroring tuiInputState. The TUI edits areas
// with a simple line buffer rather than a bubbles widget, so multi-line
// editing stays dependency-free.
type tuiAreaState struct {
	value    string
	lastSpec string
}

// tuiInputState pairs a live bubbles text input with the spec Value it
// was last synced from, so programmatic value changes by the app (e.g.
// clearing a field after submit) can be told apart from user typing.
type tuiInputState struct {
	model    textinput.Model
	lastSpec string
}

func newTUIRenderer(width, height int, zones *zone.Manager) *tuiRenderer {
	return &tuiRenderer{
		Width:  width,
		Height: height,
		inputs: make(map[string]*tuiInputState),
		areas:  make(map[string]*tuiAreaState),
		zones:  zones,
	}
}

// Render draws el. Afterwards it drops the editing state of inputs and
// text areas the frame did not draw, so a control that leaves the view
// starts fresh from its spec value when it returns, and state for
// generated per-row IDs does not accumulate.
func (r *tuiRenderer) Render(el Element) string {
	r.buttonKeys = focusKeys{}
	r.picks = r.picks[:0]
	r.rendered = map[string]bool{}
	out := r.renderEl(el)
	for id := range r.inputs {
		if !r.rendered["input:"+id] {
			delete(r.inputs, id)
		}
	}
	for id := range r.areas {
		if !r.rendered["area:"+id] {
			delete(r.areas, id)
		}
	}
	r.rendered = nil
	return out
}

// focusKeys makes button focus keys unique within one view. Buttons
// without an ID derive their key from the label, so two "Delete"
// buttons would share one; the second and later get "#2", "#3"
// suffixes. collectFocusables and the renderer both number buttons in
// tree order, so they agree on every key.
type focusKeys map[string]int

// clone copies k, so a subtree rendered twice can number its buttons
// from the same starting point both times.
func (k focusKeys) clone() focusKeys {
	c := make(focusKeys, len(k))
	for key, n := range k {
		c[key] = n
	}
	return c
}

// next returns the unique key for the next button whose derived key is
// base.
func (k focusKeys) next(base string) string {
	k[base]++
	if n := k[base]; n > 1 {
		return fmt.Sprintf("%s#%d", base, n)
	}
	return base
}

// focusedOn reports whether the control with the given ID has focus.
// An empty ID never does: controls without IDs cannot join the ring.
func (r *tuiRenderer) focusedOn(id string) bool {
	return id != "" && r.FocusedID == id
}

// focusable describes one element the Tab ring can land on. Inputs
// are edited in place by routeKeyToFocused; buttons and links activate
// via their Activate closure when Enter is pressed. Form points at the
// nearest enclosing FormEl (nil outside forms) so that Enter can fall
// back to submitting the form — a button with no OnClick inside a form
// acts as a submit button, mirroring `<button type="submit">` in HTML.
type focusable struct {
	ID       string
	IsInput  bool
	Activate func() Msg // nil for inputs and submit buttons
	Form     *FormEl

	// Cycle is non-nil for Select elements: it produces the Msg for
	// moving the selection by delta options, so arrow keys can step
	// through the list the way a browser dropdown does.
	Cycle func(delta int) Msg

	// Input and Area hold the element for text inputs and text areas,
	// so key routing edits the control that is actually on screen.
	Input *TextInputEl
	Area  *TextAreaEl
}

// collectFocusables walks the tree and returns focus-ring entries in
// tree order: text inputs, buttons, and links. Only visible controls
// join the ring: picks are the Responsive variants the last render drew,
// in tree order (tuiRenderer.picks), and width, the terminal width,
// decides any Responsive the picks do not cover.
func collectFocusables(el Element, width int, picks []int) []focusable {
	var out []focusable
	seen := 0
	keys := focusKeys{}
	var walk func(Element, *FormEl)
	walk = func(e Element, form *FormEl) {
		switch v := e.(type) {
		case TextInputEl:
			if v.ID != "" && !v.Disabled {
				in := v
				out = append(out, focusable{ID: v.ID, IsInput: true, Form: form, Input: &in})
			}
		case ButtonEl:
			key := keys.next(buttonFocusKey(v))
			if v.Disabled {
				return
			}
			if v.OnClick != nil {
				out = append(out, focusable{ID: key, Activate: v.OnClick, Form: form})
			} else if form != nil && form.OnSubmit != nil {
				out = append(out, focusable{ID: key, Form: form})
			}
		case TextAreaEl:
			if v.ID != "" && !v.Disabled {
				area := v
				out = append(out, focusable{ID: v.ID, IsInput: true, Form: form, Area: &area})
			}
		case SelectEl:
			if v.Disabled || v.ID == "" {
				return
			}
			sel := v
			out = append(out, focusable{
				ID:    sel.ID,
				Form:  form,
				Cycle: func(delta int) Msg { return selectChangeMsg(sel, selectCycle(sel, delta)) },
			})
		case CheckboxEl:
			if v.Disabled || v.ID == "" {
				return
			}
			cb := v
			out = append(out, focusable{ID: cb.ID, Activate: func() Msg { return checkboxToggleMsg(cb, !cb.Checked) }, Form: form})
		case LinkEl:
			id := "link:" + v.Href
			out = append(out, focusable{ID: id, Activate: func() Msg { return ClickMsg{TargetID: v.Href} }})
		case FormEl:
			f := v
			for _, c := range v.Children {
				walk(c, &f)
			}
		case ResponsiveEl:
			i := -2
			if seen < len(picks) {
				i = picks[seen]
			}
			seen++
			if i == -2 {
				i = v.pickIndex(width)
			}
			walk(v.variant(i), form)
		default:
			for _, c := range Children(e) {
				walk(c, form)
			}
		}
	}
	walk(el, nil)
	return out
}

// formValues collects the current value of every text input inside the
// form, preferring the live bubbles model (in-progress typing) over
// the spec value — the TUI analogue of reading <input> values on
// form submission in the browser.
func (r *tuiRenderer) formValues(form FormEl) map[string]string {
	values := make(map[string]string)
	var walk func(Element)
	walk = func(e Element) {
		switch v := e.(type) {
		case TextInputEl:
			if v.ID == "" {
				return
			}
			if st, ok := r.inputs[v.ID]; ok {
				values[v.ID] = st.model.Value()
			} else {
				values[v.ID] = v.Value
			}
		case TextAreaEl:
			if v.ID == "" {
				return
			}
			if st, ok := r.areas[v.ID]; ok {
				values[v.ID] = st.value
			} else {
				values[v.ID] = v.Value
			}
		case SelectEl:
			if v.ID != "" {
				values[v.ID] = v.Value
			}
		case ResponsiveEl:
			walk(v.pick(r.Width))
		default:
			for _, c := range Children(e) {
				walk(c)
			}
		}
	}
	for _, c := range form.Children {
		walk(c)
	}
	return values
}

func focusableIDs(items []focusable) []string {
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.ID
	}
	return ids
}

// ensureInput creates (if absent) and syncs placeholder/value for the
// input with the given spec, returning the live bubbles model. The
// value is re-synced only when the spec value differs from the spec
// value last seen — i.e. when the app changed it programmatically —
// so in-progress typing is never clobbered by re-renders.
func (r *tuiRenderer) ensureInput(spec TextInputEl) *textinput.Model {
	if r.rendered != nil {
		r.rendered["input:"+spec.ID] = true
	}
	st, ok := r.inputs[spec.ID]
	if !ok {
		m := textinput.New()
		// No "> " prompt: the HTML renderer draws a bare <input>, so a
		// TUI-only prompt would make the two platforms diverge.
		m.Prompt = ""
		m.Placeholder = spec.Placeholder
		if spec.Password {
			m.EchoMode = textinput.EchoPassword
		}
		m.SetValue(spec.Value)
		st = &tuiInputState{model: m, lastSpec: spec.Value}
		r.inputs[spec.ID] = st
		return &st.model
	}
	st.model.Placeholder = spec.Placeholder
	if spec.Value != st.lastSpec {
		// Avoid SetValue when the live value already matches (the
		// common OnChange round-trip) — it would move the cursor to
		// the end of the line mid-edit.
		if spec.Value != st.model.Value() {
			st.model.SetValue(spec.Value)
		}
		st.lastSpec = spec.Value
	}
	return &st.model
}

// setInput replaces the stored bubbles model for the given input ID.
// textinput.Model.Update returns an updated value rather than mutating
// in place, so callers must write the result back via this method.
func (r *tuiRenderer) setInput(id string, m textinput.Model) {
	if st, ok := r.inputs[id]; ok {
		st.model = m
		return
	}
	r.inputs[id] = &tuiInputState{model: m}
}

func (r *tuiRenderer) renderEl(el Element) string {
	switch e := el.(type) {
	case TextEl:
		return r.renderText(e)
	case BoxEl:
		return r.renderBox(e)
	case ButtonEl:
		return r.renderButton(e)
	case TextInputEl:
		return r.renderTextInput(e)
	case CheckboxEl:
		return r.renderCheckbox(e)
	case CardEl:
		return r.renderCard(e)
	case FormEl:
		return r.renderForm(e)
	case ListEl:
		return r.renderList(e)
	case ScrollAreaEl:
		return r.renderScroll(e)
	case LinkEl:
		return r.renderLink(e)
	case TableEl:
		return r.renderTable(e)
	case EmptyEl:
		return ""
	case SpacerEl:
		return r.renderSpacer(e)
	case DividerEl:
		return r.renderDivider(e)
	case ProgressEl:
		return r.renderProgress(e)
	case SpinnerEl:
		return r.renderSpinner(e)
	case SelectEl:
		return r.renderSelect(e)
	case TextAreaEl:
		return r.renderTextArea(e)
	case ResponsiveEl:
		i := e.pickIndex(r.availWidth())
		r.picks = append(r.picks, i)
		return r.renderEl(e.variant(i))
	case KeyedEl:
		return r.renderEl(e.Child)
	default:
		return ""
	}
}

// renderSpacer draws fixed blank space. A zero-size (Flex) spacer has no
// intrinsic size here — renderBox distributes leftover width to it.
func (r *tuiRenderer) renderSpacer(e SpacerEl) string {
	if e.Size <= 0 {
		return ""
	}
	return strings.Repeat(" ", e.Size)
}

// renderDivider draws a horizontal rule, embedding the label when set:
// "── Label ──────". Width comes from Style.Width, else the terminal
// width.
func (r *tuiRenderer) renderDivider(e DividerEl) string {
	width := e.Style.Width
	if width <= 0 {
		width = r.availWidth()
	}
	if width < 2 {
		width = 2
	}
	style := styleToLipgloss(e.Style).UnsetWidth()
	if e.Label == "" {
		return style.Render(strings.Repeat("─", width))
	}
	label := " " + e.Label + " "
	lw := lipgloss.Width(label)
	if lw >= width {
		return style.Render(truncate(label, width))
	}
	lead := 2
	if lead > width-lw {
		lead = width - lw
	}
	return style.Render(strings.Repeat("─", lead) + label + strings.Repeat("─", width-lw-lead))
}

// renderProgress draws a determinate bar: filled glyphs up to Value,
// track glyphs after, optionally followed by a percentage.
func (r *tuiRenderer) renderProgress(e ProgressEl) string {
	width := e.Width
	if width <= 0 {
		width = 20
	}
	filledRune, emptyRune := e.FilledRune, e.EmptyRune
	if filledRune == "" {
		filledRune = "█"
	}
	if emptyRune == "" {
		emptyRune = "░"
	}

	v := clampUnit(e.Value)
	filled := int(v*float64(width) + 0.5)
	if filled > width {
		filled = width
	}

	barStyle := styleToLipgloss(e.Style).UnsetWidth()
	bar := barStyle.Render(strings.Repeat(filledRune, filled)) +
		lipgloss.NewStyle().Faint(true).Render(strings.Repeat(emptyRune, width-filled))
	if e.ShowLabel {
		bar += " " + strconv.Itoa(int(v*100+0.5)) + "%"
	}
	return bar
}

func (r *tuiRenderer) renderSpinner(e SpinnerEl) string {
	out := spinnerGlyph(e.Frame)
	if e.Label != "" {
		out += " " + e.Label
	}
	return styleToLipgloss(e.Style).Render(out)
}

// renderSelect draws the current option between cycling affordances —
// "< Medium >" — reversed when focused, mirroring how the HTML <select>
// shows its current value.
func (r *tuiRenderer) renderSelect(e SelectEl) string {
	label := "< " + selectLabel(e) + " >"
	style := styleToLipgloss(e.Style)
	if e.Disabled {
		return style.Faint(true).Render(label)
	}
	if r.focusedOn(e.ID) {
		style = style.Reverse(true)
	}
	out := style.Render(label)
	if e.ID != "" {
		out = r.zones.Mark(e.ID, out)
	}
	return out
}

// renderTextArea draws the area's current text inside a bordered box
// Rows lines tall, showing the placeholder when empty and a cursor when
// focused.
func (r *tuiRenderer) renderTextArea(e TextAreaEl) string {
	rows := e.Rows
	if rows <= 0 {
		rows = 4
	}
	value := r.ensureArea(e)
	focused := r.focusedOn(e.ID)

	body := value
	faint := false
	if body == "" && !focused {
		body = e.Placeholder
		faint = body != ""
	}
	if focused {
		body += "▏"
	}

	width := e.Style.Width
	if width <= 0 {
		width = 40
	}
	contentW := max(width-e.Style.Padding[1]-e.Style.Padding[3]-borderCells(e.Style), 1)
	lines := strings.Split(ansi.Wrap(body, contentW, ""), "\n")
	for len(lines) < rows {
		lines = append(lines, "")
	}
	if len(lines) > rows {
		// Keep the tail visible while typing past the bottom.
		lines = lines[len(lines)-rows:]
	}

	inner := strings.Join(lines, "\n")
	if faint {
		inner = lipgloss.NewStyle().Faint(true).Render(inner)
	}

	// Border is opt-in via Style, like every other element — a
	// TextArea inside a Card must not draw a second frame inside the
	// card's. Focus is shown by tinting whichever frame exists, or by
	// the cursor alone when there is none.
	box := styleToLipgloss(e.Style).Width(width - borderCells(e.Style)).Height(rows)
	if e.Disabled {
		box = box.Faint(true)
	} else if focused && e.Style.Border {
		box = box.BorderForeground(lipgloss.Color("4"))
	}
	out := box.Render(inner)
	if e.ID != "" {
		out = r.zones.Mark(e.ID, out)
	}
	return out
}

// ensureArea returns the live text for a TextArea, re-syncing from the
// spec only when the app changed it programmatically — the same rule
// ensureInput applies to single-line inputs.
func (r *tuiRenderer) ensureArea(spec TextAreaEl) string {
	if r.rendered != nil {
		r.rendered["area:"+spec.ID] = true
	}
	st, ok := r.areas[spec.ID]
	if !ok {
		r.areas[spec.ID] = &tuiAreaState{value: spec.Value, lastSpec: spec.Value}
		return spec.Value
	}
	if spec.Value != st.lastSpec {
		st.value = spec.Value
		st.lastSpec = spec.Value
	}
	return st.value
}

// setArea stores new text for a TextArea after an edit.
func (r *tuiRenderer) setArea(id, value string) {
	if st, ok := r.areas[id]; ok {
		st.value = value
		return
	}
	r.areas[id] = &tuiAreaState{value: value, lastSpec: value}
}

func (r *tuiRenderer) renderText(e TextEl) string {
	return styleToLipgloss(e.Style).Render(e.Content)
}

// resolveWidth turns a Style.Width into cells: Fill becomes the
// terminal width, other negatives are treated as auto.
func (r *tuiRenderer) resolveWidth(w int) int {
	if w == Fill {
		// Fill means the space this element has been given, which is
		// the terminal width only at the root: nested inside a
		// narrower container it must not overflow it.
		return r.availWidth()
	}
	if w < 0 {
		return 0
	}
	return w
}

// resolveHeight turns a Style.Height into rows: Fill becomes the
// terminal height minus the rows reserved for the status bar.
func (r *tuiRenderer) resolveHeight(h int) int {
	if h == Fill {
		h = r.Height - r.Reserved
		if h < 0 {
			h = 0
		}
		return h
	}
	if h < 0 {
		return 0
	}
	return h
}

func (r *tuiRenderer) renderBox(e BoxEl) string {
	children := laidOutChildren(e.Children)
	width := r.resolveWidth(e.Style.Width)
	height := r.resolveHeight(e.Style.Height)

	// MaxWidth/MaxHeight cap a Fill (or explicitly sized) box at its
	// intended size. The cap applies before anything else so children
	// lay out against it rather than the full terminal — otherwise a
	// wide screen would spread panes apart inside a capped shell.
	outerW := width
	if e.Style.MaxWidth > 0 {
		if width <= 0 || width > e.Style.MaxWidth {
			width = min(orElse(width, r.availWidth()), e.Style.MaxWidth)
		}
	}
	if e.Style.MaxHeight > 0 && (height <= 0 || height > e.Style.MaxHeight) {
		height = min(orElse(height, r.Height-r.Reserved), e.Style.MaxHeight)
	}

	innerW := width
	if innerW > 0 {
		innerW -= e.Style.Padding[1] + e.Style.Padding[3] + borderCells(e.Style)
	}

	// Children see the width this Box makes available to them: the
	// inner width for a Column, and for a Row an equal share of it,
	// since the children have not been measured yet. A Row child that
	// asks to Fill still gets the whole inner width — it is claiming
	// the row, not a share of it.
	childAvail := innerW
	if childAvail <= 0 {
		childAvail = r.availWidth() - e.Style.Padding[1] - e.Style.Padding[3] - borderCells(e.Style)
	}
	shareAvail := childAvail
	if shareAvail > 0 && e.Direction == Row && len(children) > 1 {
		shareAvail = (shareAvail - e.Gap*(len(children)-1)) / len(children)
	}
	keysBefore, picksBefore := r.buttonKeys.clone(), len(r.picks)
	rendered := children
	parts := make([]string, 0, len(children))
	avails := make([]int, 0, len(children))
	for _, c := range children {
		w := shareAvail
		if s, ok := styleOf(c); ok && s.Width == Fill {
			w = childAvail
		}
		parts = append(parts, r.withAvail(w, func() string {
			avails = append(avails, r.availWidth())
			return r.renderEl(c)
		}))
	}
	children, parts = dropEmptyPicks(rendered, parts, avails)
	innerH := height
	if innerH > 0 {
		innerH -= e.Style.Padding[0] + e.Style.Padding[2] + borderCells(e.Style)
	}

	dir := e.Direction
	if e.Wrap && dir == Row && innerW > 0 && !rowFits(children, parts, e.Gap, innerW) {
		// The children do not fit side by side: collapse to a
		// vertical stack, the TUI's flex-wrap. Growing children take
		// the full width so the collapsed panes stay aligned.
		dir = Column
		r.buttonKeys, r.picks = keysBefore, r.picks[:picksBefore]
		parts, avails = parts[:0], avails[:0]
		for _, c := range rendered {
			parts = append(parts, r.withAvail(childAvail, func() string {
				avails = append(avails, r.availWidth())
				return r.renderEl(c)
			}))
		}
		children, parts = dropEmptyPicks(rendered, parts, avails)
		for i, c := range children {
			if s, ok := styleOf(c); ok && s.Grow > 0 {
				parts[i] = lipgloss.NewStyle().Width(innerW).Render(parts[i])
			}
		}
	}

	if dir == Row {
		// An unsized Row distributes against the width available to
		// it, so Flex() pushes siblings apart without an explicit
		// Width — and does so within an enclosing pane, not the whole
		// terminal.
		distW := innerW
		if distW <= 0 {
			distW = r.availWidth() - e.Style.Padding[1] - e.Style.Padding[3] - borderCells(e.Style)
		}
		distributeRow(children, parts, e.Gap, distW)
		if e.Align == AlignStretch && innerH > 0 {
			for i := range parts {
				parts[i] = lipgloss.NewStyle().Height(innerH).Render(parts[i])
			}
		}
	} else {
		distributeColumn(children, parts, e.Gap, innerH)
	}

	if e.Gap > 0 && len(parts) > 1 {
		gap := strings.Repeat(" ", e.Gap)
		if dir == Column {
			// JoinVertical draws a part of n newlines as n+1 lines.
			gap = strings.Repeat("\n", e.Gap-1)
		}
		joined := make([]string, 0, len(parts)*2-1)
		for i, p := range parts {
			if i > 0 {
				joined = append(joined, gap)
			}
			joined = append(joined, p)
		}
		parts = joined
	}
	var out string
	if dir == Row {
		out = lipgloss.JoinHorizontal(alignToPosition(e.Align), parts...)
	} else {
		out = lipgloss.JoinVertical(alignToPosition(e.Align), parts...)
		// JoinVertical aligns children against the widest child, not
		// against the Box. With a resolved width the children should
		// sit against the Box's inner width instead, so a centered
		// Column centers in the space it actually occupies rather
		// than hugging its own content.
		if innerW > 0 && e.Align != AlignStart && e.Align != AlignStretch {
			out = lipgloss.NewStyle().
				Width(innerW).
				Align(alignToPosition(e.Align)).
				Render(out)
		}
	}

	style := e.Style
	style.Width, style.Height = width, height
	if e.Justify != AlignStart && (innerW > 0 || innerH > 0) {
		// Place the joined children inside the box's resolved bounds:
		// Justify positions along the main axis, Align across it. The
		// placement already fills Width/Height, so unset them on the
		// style to avoid sizing twice.
		w, h := innerW, innerH
		if w <= 0 {
			w = lipgloss.Width(out)
		}
		if h <= 0 {
			h = lipgloss.Height(out)
		}
		if dir == Row {
			out = lipgloss.Place(w, h, alignToPosition(e.Justify), alignToPosition(e.Align), out)
		} else {
			out = lipgloss.Place(w, h, alignToPosition(e.Align), alignToPosition(e.Justify), out)
		}
		style.Width, style.Height = 0, 0
	}
	out = styleToLipgloss(style).Render(out)

	// A height cap has to trim: lipgloss pads a short box up to Height
	// but never cuts a tall one down, so without this MaxHeight would
	// only ever grow the box.
	if e.Style.MaxHeight > 0 {
		if lines := strings.Split(out, "\n"); len(lines) > e.Style.MaxHeight {
			out = strings.Join(lines[:e.Style.MaxHeight], "\n")
		}
	}

	// A capped box is narrower than the space it was given, so place it
	// in the remainder. PlaceX says where, separately from Align, which
	// positions content inside the box: a block centered on screen can
	// still hold left-aligned text.
	if e.Style.MaxWidth > 0 && outerW > width && e.Style.PlaceX != AlignStart {
		out = lipgloss.PlaceHorizontal(outerW, alignToPosition(e.Style.PlaceX), out)
	}
	return out
}

// orElse returns v when it is positive, else fallback. Used where a
// resolved size of 0 means "unconstrained" and a concrete number is
// needed to compare against a cap.
func orElse(v, fallback int) int {
	if v > 0 {
		return v
	}
	return fallback
}

// laidOutChildren returns the children a Box lays out: everything but
// Empty (and nil) children, which take no slot and no gap, as an empty
// comment node is not a flex item in the browser.
func laidOutChildren(children []Element) []Element {
	out := children[:0:0]
	for _, c := range children {
		switch unkeyed(c).(type) {
		case nil, EmptyEl:
			continue
		}
		out = append(out, c)
	}
	return out
}

// dropEmptyPicks removes the children that drew nothing because a
// Responsive picked an empty variant at the width it was given (avails,
// parallel to children and parts), so they take no slot and no gap,
// like a static Empty. They are rendered first, so their picks are
// still recorded for the focus ring.
func dropEmptyPicks(children []Element, parts []string, avails []int) ([]Element, []string) {
	keptC, keptP := children[:0:0], parts[:0:0]
	for i, c := range children {
		if pickedEmpty(c, avails[i]) {
			continue
		}
		keptC = append(keptC, c)
		keptP = append(keptP, parts[i])
	}
	return keptC, keptP
}

// pickedEmpty reports whether el renders as Empty at the given
// available width, looking through Keyed and the variant a Responsive
// picks.
func pickedEmpty(el Element, avail int) bool {
	switch v := unkeyed(el).(type) {
	case nil, EmptyEl:
		return true
	case ResponsiveEl:
		return pickedEmpty(v.variant(v.pickIndex(avail)), avail)
	}
	return false
}

// flexWeight returns the flex-grow share of a Box child: its style's
// Grow, with a zero-size (Flex) spacer defaulting to one share.
func flexWeight(c Element) int {
	if sp, ok := unkeyed(c).(SpacerEl); ok && sp.Size <= 0 {
		return 1
	}
	if s, ok := styleOf(c); ok && s.Grow > 0 {
		return s.Grow
	}
	return 0
}

// rowFits reports whether the children fit side by side in width
// cells, counting each child at its natural width floored by its
// MinWidth — the check behind Wrap's collapse.
func rowFits(children []Element, parts []string, gap, width int) bool {
	used := 0
	for i, p := range parts {
		w := lipgloss.Width(p)
		if s, ok := styleOf(children[i]); ok && s.MinWidth > w {
			w = s.MinWidth
		}
		used += w
	}
	if gap > 0 && len(parts) > 1 {
		used += gap * (len(parts) - 1)
	}
	return used <= width
}

// distributeRow splits the width left over after the children's
// natural sizes between the flexible ones — zero-size (Flex) spacers
// and children with Style.Grow — in proportion to their weights. It
// writes into parts in place.
func distributeRow(children []Element, parts []string, gap, width int) {
	if width <= 0 {
		return
	}
	total := 0
	for _, c := range children {
		total += flexWeight(c)
	}
	if total == 0 {
		return
	}

	used := 0
	for _, p := range parts {
		used += lipgloss.Width(p)
	}
	if gap > 0 && len(parts) > 1 {
		used += gap * (len(parts) - 1)
	}
	slack := width - used
	if slack <= 0 {
		return
	}

	given := 0
	seen := 0
	for i, c := range children {
		w := flexWeight(c)
		if w == 0 {
			continue
		}
		seen += w
		// Cumulative rounding keeps the shares summing to slack.
		share := slack*seen/total - given
		given += share
		if share <= 0 {
			continue
		}
		if _, isSpacer := unkeyed(c).(SpacerEl); isSpacer {
			parts[i] = strings.Repeat(" ", share)
			continue
		}
		target := lipgloss.Width(parts[i]) + share
		parts[i] = lipgloss.NewStyle().Width(target).Render(parts[i])
	}
}

// distributeColumn is distributeRow along the vertical axis. It only
// runs when the Box has a resolved height to distribute — an
// auto-height Column has no slack.
func distributeColumn(children []Element, parts []string, gap, height int) {
	if height <= 0 {
		return
	}
	total := 0
	for _, c := range children {
		total += flexWeight(c)
	}
	if total == 0 {
		return
	}

	used := 0
	for _, p := range parts {
		used += lipgloss.Height(p)
	}
	if gap > 0 && len(parts) > 1 {
		used += gap * (len(parts) - 1)
	}
	slack := height - used
	if slack <= 0 {
		// The children already overflow the Column. Growing children
		// are the ones meant to absorb the difference, so clip them
		// back rather than letting the excess push later siblings —
		// a pinned footer, say — off the bottom of the screen.
		clipColumnOverflow(children, parts, -slack)
		return
	}

	given := 0
	seen := 0
	for i, c := range children {
		w := flexWeight(c)
		if w == 0 {
			continue
		}
		seen += w
		share := slack*seen/total - given
		given += share
		if share <= 0 {
			continue
		}
		if _, isSpacer := unkeyed(c).(SpacerEl); isSpacer {
			// A part occupies lipgloss.Height lines once joined; an
			// n-line spacer is n-1 newlines.
			parts[i] = strings.Repeat("\n", lipgloss.Height(parts[i])+share-1)
			continue
		}
		target := lipgloss.Height(parts[i]) + share
		parts[i] = lipgloss.NewStyle().Height(target).Render(parts[i])
	}
}

// clipColumnOverflow trims excess lines off the growing children of an
// over-full Column, largest first, so the total fits the height the
// Column was given. Children with no Grow are left alone: they asked
// for a fixed size, and it is the flexible ones that are meant to give.
func clipColumnOverflow(children []Element, parts []string, excess int) {
	for excess > 0 {
		// Trim the tallest growing child each pass, so several
		// oversized panes shrink evenly rather than one collapsing.
		best, bestH := -1, 1
		for i, c := range children {
			if flexWeight(c) == 0 {
				continue
			}
			if h := lipgloss.Height(parts[i]); h > bestH {
				best, bestH = i, h
			}
		}
		if best < 0 {
			return
		}
		lines := strings.Split(parts[best], "\n")
		cut := min(excess, len(lines)-1)
		if cut <= 0 {
			return
		}
		parts[best] = strings.Join(lines[:len(lines)-cut], "\n")
		excess -= cut
	}
}

// alignToPosition maps Align onto a lipgloss join position: the
// cross-axis placement of children (top/left for AlignStart, etc.).
// AlignStretch has no terminal equivalent and behaves as AlignStart.
func alignToPosition(a Align) lipgloss.Position {
	switch a {
	case AlignCenter:
		return lipgloss.Center
	case AlignEnd:
		return lipgloss.Bottom // == lipgloss.Right (both 1.0)
	default:
		return lipgloss.Top // == lipgloss.Left (both 0.0)
	}
}

func (r *tuiRenderer) renderButton(e ButtonEl) string {
	if r.buttonKeys == nil {
		r.buttonKeys = focusKeys{}
	}
	key := r.buttonKeys.next(buttonFocusKey(e))
	label := "[ " + e.Label + " ]"
	style := styleToLipgloss(e.Style)
	if e.Disabled {
		style = style.Faint(true)
		return style.Render(label)
	}
	if r.focusedOn(key) {
		style = style.Reverse(true)
	}
	return r.zones.Mark(key, style.Render(label))
}

func (r *tuiRenderer) renderTextInput(e TextInputEl) string {
	in := r.ensureInput(e)
	focused := r.focusedOn(e.ID)
	if focused && !in.Focused() {
		in.Focus()
	} else if !focused && in.Focused() {
		in.Blur()
	}
	if e.Style.Width > 0 {
		if w := max(e.Style.Width-e.Style.Padding[1]-e.Style.Padding[3]-borderCells(e.Style)-1, 1); in.Width != w {
			in.Width = w
			// The visible window is recomputed only when the cursor
			// moves, so a new width needs a cursor update to apply.
			in.SetCursor(in.Position())
		}
	}
	style := styleToLipgloss(e.Style)
	out := style.Render(in.View())
	if e.ID != "" {
		out = r.zones.Mark(e.ID, out)
	}
	return out
}

func (r *tuiRenderer) renderCheckbox(e CheckboxEl) string {
	mark := "[ ]"
	if e.Checked {
		mark = "[x]"
	}
	label := mark
	if e.Label != "" {
		label += " " + e.Label
	}
	style := styleToLipgloss(e.Style)
	if e.Disabled {
		return style.Faint(true).Render(label)
	}
	if r.focusedOn(e.ID) {
		style = style.Reverse(true)
	}
	return r.zones.Mark(e.ID, style.Render(label))
}

// renderCard draws the child inside a rounded border with the title
// embedded in the top border line:
//
//	╭ Title ────╮
//	│ content   │
//	╰───────────╯
//
// The border is drawn by hand (lipgloss borders cannot host a title).
// From e.Style: Padding and Width shape the interior, Margin wraps the
// finished box, BorderColor colors the frame. Title text is bold.
func (r *tuiRenderer) renderCard(e CardEl) string {
	// Inside the border and padding the child has the card's width
	// less two border columns; an unsized card leaves avail alone.
	childAvail := 0
	if e.Style.Width > 2 {
		childAvail = e.Style.Width - 2 - e.Style.Padding[1] - e.Style.Padding[3]
	}
	inner := r.withAvail(childAvail, func() string { return r.renderEl(e.Child) })
	innerStyle := lipgloss.NewStyle().
		Padding(e.Style.Padding[0], e.Style.Padding[1], e.Style.Padding[2], e.Style.Padding[3])
	if e.Style.Width > 2 {
		innerStyle = innerStyle.Width(e.Style.Width - 2)
	}
	inner = innerStyle.Render(inner)

	title := ""
	if e.Title != "" {
		text := " " + e.Title + " "
		if e.Style.Width > 5 {
			text = truncate(text, e.Style.Width-4)
		}
		title = lipgloss.NewStyle().Bold(true).Render(text)
	}
	tw := lipgloss.Width(title)
	w := lipgloss.Width(inner)
	if w < tw+2 {
		w = tw + 2
	}
	// Pad every line to the box width so the right border aligns.
	inner = lipgloss.NewStyle().Width(w).Render(inner)

	bs := lipgloss.NewStyle()
	if e.Style.BorderColor != "" {
		bs = bs.Foreground(lipgloss.Color(resolveColor(e.Style.BorderColor)))
	}
	b := lipgloss.RoundedBorder()

	var sb strings.Builder
	sb.WriteString(bs.Render(b.TopLeft + b.Top))
	sb.WriteString(title)
	sb.WriteString(bs.Render(strings.Repeat(b.Top, w-tw-1) + b.TopRight))
	for _, line := range strings.Split(inner, "\n") {
		sb.WriteString("\n" + bs.Render(b.Left) + line + bs.Render(b.Right))
	}
	sb.WriteString("\n" + bs.Render(b.BottomLeft+strings.Repeat(b.Bottom, w)+b.BottomRight))

	out := sb.String()
	if e.Style.Margin != [4]int{} {
		out = lipgloss.NewStyle().
			Margin(e.Style.Margin[0], e.Style.Margin[1], e.Style.Margin[2], e.Style.Margin[3]).
			Render(out)
	}
	return out
}

func (r *tuiRenderer) renderForm(e FormEl) string {
	parts := make([]string, 0, len(e.Children))
	for _, c := range e.Children {
		parts = append(parts, r.renderEl(c))
	}
	out := lipgloss.JoinVertical(lipgloss.Left, parts...)
	return styleToLipgloss(e.Style).Render(out)
}

func (r *tuiRenderer) renderList(e ListEl) string {
	lines := make([]string, 0, len(e.Items))
	for i, item := range e.Items {
		prefix := "- "
		if e.Ordered {
			prefix = strconv.Itoa(i+1) + ". "
		}
		lines = append(lines, prefix+r.renderEl(item))
	}
	out := lipgloss.JoinVertical(lipgloss.Left, lines...)
	return styleToLipgloss(e.Style).Render(out)
}

func (r *tuiRenderer) renderScroll(e ScrollAreaEl) string {
	inner := r.renderEl(e.Child)
	style := styleToLipgloss(e.Style)
	if e.MaxHeight > 0 {
		style = style.MaxHeight(e.MaxHeight)
	}
	return style.Render(inner)
}

func (r *tuiRenderer) renderLink(e LinkEl) string {
	style := styleToLipgloss(e.Style).Underline(true)
	if r.FocusedID == "link:"+e.Href {
		style = style.Reverse(true)
	}
	return r.zones.Mark("link:"+e.Href, style.Render(e.Label))
}

func (r *tuiRenderer) renderTable(e TableEl) string {
	t := ltable.New().Headers(e.Columns...).Rows(e.Rows...)
	return t.Render()
}

func styleToLipgloss(s Style) lipgloss.Style {
	ls := lipgloss.NewStyle()
	if s.FG != "" {
		ls = ls.Foreground(lipgloss.Color(resolveColor(s.FG)))
	}
	if s.BG != "" {
		ls = ls.Background(lipgloss.Color(resolveColor(s.BG)))
	}
	if s.Bold {
		ls = ls.Bold(true)
	}
	if s.Italic {
		ls = ls.Italic(true)
	}
	if s.Underline {
		ls = ls.Underline(true)
	}
	if s.Faint {
		ls = ls.Faint(true)
	}
	if s.Strike {
		ls = ls.Strikethrough(true)
	}
	if s.Width > 0 {
		ls = ls.Width(max(s.Width-borderCells(s), 0))
		ls = ls.Align(alignToPosition(s.Align))
	}
	if s.Height > 0 {
		ls = ls.Height(max(s.Height-borderCells(s), 0))
	}
	ls = ls.Padding(s.Padding[0], s.Padding[1], s.Padding[2], s.Padding[3])
	ls = ls.Margin(s.Margin[0], s.Margin[1], s.Margin[2], s.Margin[3])
	if s.Border {
		ls = ls.Border(lipgloss.RoundedBorder())
		if s.BorderColor != "" {
			ls = ls.BorderForeground(lipgloss.Color(resolveColor(s.BorderColor)))
		}
	}
	return ls
}

// borderCells is how many cells a style's border adds across each
// axis. Width and Height include the border, as in the browser, while
// lipgloss draws it outside the size it is given.
func borderCells(s Style) int {
	if s.Border {
		return 2
	}
	return 0
}

func resolveColor(c Color) string {
	if idx, err := strconv.Atoi(string(c)); err == nil && idx >= 0 && idx < 16 {
		return ansiPalette[idx]
	}
	return string(c)
}
