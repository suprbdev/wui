//go:build js

package wui

import (
	"fmt"
	"syscall/js"
)

// wasmRenderer performs a full-replace render of an Element tree into
// a root DOM node. v1 does no VDOM diffing: each render clears and
// rebuilds the subtree, preserving focus and in-progress input values
// across the replace.
//
// Elements carry their own callbacks (ButtonEl.OnClick, etc.); the
// renderer wires each DOM event directly to the matching callback and
// forwards the resulting Msg to dispatch.
type wasmRenderer struct {
	root     js.Value
	dispatch func(Msg)
	funcs    []js.Func

	// prevValues snapshots live <input> values at the start of each
	// render; lastSpec records the spec Value each input was last
	// rendered with. Together they let renderTextInput distinguish
	// programmatic value changes (respect the new spec) from
	// in-progress typing (preserve the live value) — mirroring the
	// TUI renderer's ensureInput.
	prevValues map[string]string
	lastSpec   map[string]string

	// bpSeq numbers Responsive elements within a render so each gets
	// unique breakpoint class names. Reset at the start of Render so
	// the names stay stable frame to frame.
	bpSeq int

	// inRow reports whether the element about to be rendered is a
	// direct child of a Row Box. renderBox sets it before each child
	// and renderEl consumes it, so it never leaks to grandchildren.
	inRow bool

	// scrollSeq numbers ScrollAreas in render order. With an unchanged
	// tree shape the same area gets the same number every frame, which
	// is what lets Render carry scroll offsets across the replace.
	scrollSeq int
}

func newWASMRenderer(root js.Value, dispatch func(Msg)) *wasmRenderer {
	return &wasmRenderer{
		root:     root,
		dispatch: dispatch,
		lastSpec: make(map[string]string),
	}
}

func (r *wasmRenderer) Render(el Element) {
	doc := js.Global().Get("document")

	activeID := ""
	var sel *selection
	if active := doc.Get("activeElement"); !active.IsNull() && !active.IsUndefined() {
		activeID = active.Get("id").String()
		sel = saveSelection(active)
	}
	r.prevValues = r.collectInputValues(doc)
	scrolls := r.collectScrollOffsets()

	for _, f := range r.funcs {
		f.Release()
	}
	r.funcs = r.funcs[:0]
	r.bpSeq = 0
	r.scrollSeq = 0

	r.root.Set("innerHTML", "")
	node := r.renderEl(el, doc)
	r.root.Call("appendChild", node)

	r.restoreScrollOffsets(scrolls)
	if activeID != "" {
		if el := doc.Call("getElementById", activeID); !el.IsNull() {
			el.Call("focus", map[string]any{"preventScroll": true})
			sel.restore(el)
		}
	}
}

// selection is a text control's caret or selected range, saved across
// the full-tree replace: assigning value to the recreated control would
// otherwise put the caret at the end of the text after every keystroke.
type selection struct {
	start, end int
	direction  string
	value      string
}

// saveSelection captures n's selection, or returns nil when n is not a
// text control with one (checkboxes, buttons, email inputs).
func saveSelection(n js.Value) *selection {
	switch n.Get("tagName").String() {
	case "INPUT", "TEXTAREA":
	default:
		return nil
	}
	start := n.Get("selectionStart")
	if start.IsNull() || start.IsUndefined() {
		return nil
	}
	return &selection{
		start:     start.Int(),
		end:       n.Get("selectionEnd").Int(),
		direction: n.Get("selectionDirection").String(),
		value:     n.Get("value").String(),
	}
}

// restore reapplies the selection when n still holds the text it was
// taken from. A value the app replaced keeps the browser's default
// caret, since the old offsets no longer mean anything.
func (s *selection) restore(n js.Value) {
	if s == nil || n.Get("value").String() != s.value {
		return
	}
	n.Call("setSelectionRange", s.start, s.end, s.direction)
}

// scrollOffset is a scroll container's position, saved across the
// full-tree replace.
type scrollOffset struct{ top, left float64 }

// scrollKeySelector matches the scroll containers whose position
// survives a render: ScrollAreas, keyed by their render-order number,
// and textareas, keyed by id.
const scrollKeySelector = `[data-wui-scroll], textarea[id]`

// scrollKey identifies a scroll container from scrollKeySelector.
func scrollKey(n js.Value) string {
	if k := n.Get("dataset").Get("wuiScroll"); !k.IsUndefined() {
		return "scroll:" + k.String()
	}
	return "id:" + n.Get("id").String()
}

// collectScrollOffsets snapshots every scrolled container before the
// replace recreates it at offset zero.
func (r *wasmRenderer) collectScrollOffsets() map[string]scrollOffset {
	nodes := r.root.Call("querySelectorAll", scrollKeySelector)
	var out map[string]scrollOffset
	for i, n := 0, nodes.Get("length").Int(); i < n; i++ {
		node := nodes.Call("item", i)
		top, left := node.Get("scrollTop").Float(), node.Get("scrollLeft").Float()
		if top == 0 && left == 0 {
			continue
		}
		if out == nil {
			out = make(map[string]scrollOffset)
		}
		out[scrollKey(node)] = scrollOffset{top, left}
	}
	return out
}

// restoreScrollOffsets reapplies offsets saved by collectScrollOffsets
// to the matching containers of the new tree.
func (r *wasmRenderer) restoreScrollOffsets(saved map[string]scrollOffset) {
	if len(saved) == 0 {
		return
	}
	nodes := r.root.Call("querySelectorAll", scrollKeySelector)
	for i, n := 0, nodes.Get("length").Int(); i < n; i++ {
		node := nodes.Call("item", i)
		if off, ok := saved[scrollKey(node)]; ok {
			node.Set("scrollTop", off.top)
			node.Set("scrollLeft", off.left)
		}
	}
}

func (r *wasmRenderer) collectInputValues(doc js.Value) map[string]string {
	values := make(map[string]string)
	nodeList := r.root.Call("querySelectorAll", `input:not([type="checkbox"]), textarea`)
	length := nodeList.Get("length").Int()
	for i := 0; i < length; i++ {
		n := nodeList.Call("item", i)
		id := n.Get("id").String()
		if id != "" {
			values[id] = n.Get("value").String()
		}
	}
	return values
}

func (r *wasmRenderer) addFunc(f js.Func) js.Func {
	r.funcs = append(r.funcs, f)
	return f
}

func (r *wasmRenderer) renderEl(el Element, doc js.Value) js.Value {
	inRow := r.inRow
	r.inRow = false
	switch e := el.(type) {
	case TextEl:
		return r.renderText(e, doc)
	case BoxEl:
		return r.renderBox(e, doc)
	case ButtonEl:
		return r.renderButton(e, doc)
	case TextInputEl:
		return r.renderTextInput(e, doc)
	case CheckboxEl:
		return r.renderCheckbox(e, doc)
	case CardEl:
		return r.renderCard(e, doc)
	case FormEl:
		return r.renderForm(e, doc)
	case ListEl:
		return r.renderList(e, doc)
	case ScrollAreaEl:
		return r.renderScroll(e, doc)
	case LinkEl:
		return r.renderLink(e, doc)
	case TableEl:
		return r.renderTable(e, doc)
	case EmptyEl:
		// A zero-size, non-rendering placeholder keeps appendChild
		// callers uniform without affecting layout.
		return doc.Call("createDocumentFragment")
	case ResponsiveEl:
		return r.renderResponsive(e, doc, inRow)
	case SpacerEl:
		return r.renderSpacer(e, doc, inRow)
	case DividerEl:
		return r.renderDivider(e, doc)
	case ProgressEl:
		return r.renderProgress(e, doc)
	case SpinnerEl:
		return r.renderSpinner(e, doc)
	case SelectEl:
		return r.renderSelect(e, doc)
	case TextAreaEl:
		return r.renderTextArea(e, doc)
	default:
		return doc.Call("createElement", "span")
	}
}

// renderSpacer emits fixed blank space along the parent Box's main
// axis, or a flex:1 stretch when Size is zero — the CSS analogue of the
// TUI's leftover-width distribution.
func (r *wasmRenderer) renderSpacer(e SpacerEl, doc js.Value, inRow bool) js.Value {
	n := doc.Call("createElement", "span")
	n.Set("style", spacerCSS(e.Size, inRow))
	return n
}

func (r *wasmRenderer) renderDivider(e DividerEl, doc js.Value) js.Value {
	if e.Label == "" {
		n := doc.Call("createElement", "hr")
		n.Set("className", "wui-divider")
		applyStyle(n, e.Style)
		return n
	}
	n := doc.Call("createElement", "div")
	n.Set("className", "wui-divider-labeled")
	applyStyle(n, e.Style)
	label := doc.Call("createElement", "span")
	label.Set("textContent", e.Label)
	n.Call("appendChild", label)
	return n
}

// renderProgress uses <progress>, the semantic element, styled by the
// base CSS to read like the TUI's block bar.
func (r *wasmRenderer) renderProgress(e ProgressEl, doc js.Value) js.Value {
	wrap := doc.Call("createElement", "span")
	wrap.Set("className", "wui-progress")

	bar := doc.Call("createElement", "progress")
	v := clampUnit(e.Value)
	bar.Set("max", 1)
	bar.Set("value", v)
	width := e.Width
	if width <= 0 {
		width = 20
	}
	bar.Set("style", fmt.Sprintf("width:%dch;", width))
	applyStyle(bar, e.Style)
	wrap.Call("appendChild", bar)

	if e.ShowLabel {
		label := doc.Call("createElement", "span")
		label.Set("textContent", fmt.Sprintf(" %d%%", int(v*100+0.5)))
		wrap.Call("appendChild", label)
	}
	return wrap
}

// renderSpinner draws the same glyph cycle as the TUI, so an app's frame
// counter animates identically on both platforms.
func (r *wasmRenderer) renderSpinner(e SpinnerEl, doc js.Value) js.Value {
	n := doc.Call("createElement", "span")
	text := spinnerGlyph(e.Frame)
	if e.Label != "" {
		text += " " + e.Label
	}
	n.Set("textContent", text)
	applyStyle(n, e.Style)
	return n
}

func (r *wasmRenderer) renderSelect(e SelectEl, doc js.Value) js.Value {
	n := doc.Call("createElement", "select")
	n.Set("id", e.ID)
	if e.Disabled {
		n.Set("disabled", true)
	}
	applyStyle(n, e.Style)

	for _, o := range e.Options {
		opt := doc.Call("createElement", "option")
		opt.Set("value", o.Value)
		label := o.Label
		if label == "" {
			label = o.Value
		}
		opt.Set("textContent", label)
		if o.Value == e.Value {
			opt.Set("selected", true)
		}
		n.Call("appendChild", opt)
	}

	spec := e
	changeFn := js.FuncOf(func(this js.Value, args []js.Value) any {
		val := args[0].Get("target").Get("value").String()
		r.dispatch(selectChangeMsg(spec, val))
		return nil
	})
	r.addFunc(changeFn)
	n.Call("addEventListener", "change", changeFn)
	return n
}

func (r *wasmRenderer) renderTextArea(e TextAreaEl, doc js.Value) js.Value {
	n := doc.Call("createElement", "textarea")
	n.Set("id", e.ID)
	rows := e.Rows
	if rows <= 0 {
		rows = 4
	}
	n.Set("rows", rows)
	n.Set("placeholder", e.Placeholder)
	if e.Disabled {
		n.Set("disabled", true)
	}

	// Same rule as single-line inputs: keep in-progress typing across
	// the full-tree replace unless the app changed the spec value.
	val := e.Value
	if prev, ok := r.prevValues[e.ID]; ok && r.lastSpec[e.ID] == e.Value {
		val = prev
	}
	r.lastSpec[e.ID] = e.Value
	n.Set("value", val)
	applyStyle(n, e.Style)

	if e.OnChange != nil {
		onChange := e.OnChange
		inputFn := js.FuncOf(func(this js.Value, args []js.Value) any {
			r.dispatch(onChange(args[0].Get("target").Get("value").String()))
			return nil
		})
		r.addFunc(inputFn)
		n.Call("addEventListener", "input", inputFn)
	}
	return n
}

func (r *wasmRenderer) renderText(e TextEl, doc js.Value) js.Value {
	n := doc.Call("createElement", "span")
	n.Set("textContent", e.Content)
	applyStyle(n, e.Style)
	return n
}

func (r *wasmRenderer) renderBox(e BoxEl, doc js.Value) js.Value {
	n := doc.Call("createElement", "div")
	dir := "row"
	if e.Direction == Column {
		dir = "column"
	}
	css := "display:flex;flex-direction:" + dir + ";"
	if e.Wrap {
		css += "flex-wrap:wrap;"
	}
	if e.Gap > 0 {
		// Gap is terminal cells in the TUI; ch/lh (with an em
		// fallback) are the closest CSS analogues.
		css += fmt.Sprintf("column-gap:%dch;row-gap:%dem;row-gap:%dlh;", e.Gap, e.Gap, e.Gap)
	}
	if a := alignItemsCSS(e.Align); a != "" {
		css += "align-items:" + a + ";"
	}
	if j := justifyContentCSS(e.Justify); j != "" {
		css += "justify-content:" + j + ";"
	}
	n.Set("style", css+styleToCSS(e.Style))
	for _, c := range e.Children {
		r.inRow = e.Direction == Row
		n.Call("appendChild", r.renderEl(c, doc))
	}
	return n
}

func (r *wasmRenderer) renderButton(e ButtonEl, doc js.Value) js.Value {
	n := doc.Call("createElement", "button")
	n.Set("textContent", e.Label)
	// The focus key doubles as the DOM id so keyboard focus survives
	// the full-tree replace, mirroring the TUI focus ring.
	n.Set("id", buttonFocusKey(e))
	if e.Disabled {
		n.Set("disabled", true)
	}
	applyStyle(n, e.Style)
	if e.OnClick != nil {
		onClick := e.OnClick
		f := js.FuncOf(func(this js.Value, args []js.Value) any {
			r.dispatch(onClick())
			return nil
		})
		r.addFunc(f)
		n.Call("addEventListener", "click", f)
	}
	return n
}

func (r *wasmRenderer) renderTextInput(e TextInputEl, doc js.Value) js.Value {
	n := doc.Call("createElement", "input")
	n.Set("id", e.ID)
	if e.Password {
		n.Set("type", "password")
	} else {
		n.Set("type", "text")
	}
	// Keep in-progress typing across the full-tree replace unless the
	// app changed the spec value programmatically since last render.
	val := e.Value
	if prev, ok := r.prevValues[e.ID]; ok && r.lastSpec[e.ID] == e.Value {
		val = prev
	}
	r.lastSpec[e.ID] = e.Value
	n.Set("value", val)
	n.Set("placeholder", e.Placeholder)
	if e.Disabled {
		n.Set("disabled", true)
	}
	applyStyle(n, e.Style)

	if e.OnChange != nil {
		onChange := e.OnChange
		inputFn := js.FuncOf(func(this js.Value, args []js.Value) any {
			val := args[0].Get("target").Get("value").String()
			r.dispatch(onChange(val))
			return nil
		})
		r.addFunc(inputFn)
		n.Call("addEventListener", "input", inputFn)
	}
	if e.OnSubmit != nil {
		onSubmit := e.OnSubmit
		keydownFn := js.FuncOf(func(this js.Value, args []js.Value) any {
			if args[0].Get("key").String() == "Enter" {
				// Stop the enclosing form (if any) from also
				// submitting — the input's own handler wins,
				// matching TUI dispatch order.
				args[0].Call("preventDefault")
				val := args[0].Get("target").Get("value").String()
				r.dispatch(onSubmit(val))
			}
			return nil
		})
		r.addFunc(keydownFn)
		n.Call("addEventListener", "keydown", keydownFn)
	}
	return n
}

// renderCheckbox renders <label><input type="checkbox"><span/></label>.
// The native checkbox is visually hidden (browsers cannot restyle it as
// text) and a sibling span draws the TUI-style "[ ]"/"[x]" mark via the
// base CSS; the input still provides focus, keyboard toggling, and the
// change event.
func (r *wasmRenderer) renderCheckbox(e CheckboxEl, doc js.Value) js.Value {
	label := doc.Call("createElement", "label")
	label.Set("className", "wui-checkbox")
	applyStyle(label, e.Style)

	input := doc.Call("createElement", "input")
	input.Set("type", "checkbox")
	input.Set("id", e.ID)
	input.Set("checked", e.Checked)
	if e.Disabled {
		input.Set("disabled", true)
	}
	spec := e
	changeFn := js.FuncOf(func(this js.Value, args []js.Value) any {
		checked := args[0].Get("target").Get("checked").Bool()
		r.dispatch(checkboxToggleMsg(spec, checked))
		return nil
	})
	r.addFunc(changeFn)
	input.Call("addEventListener", "change", changeFn)
	label.Call("appendChild", input)

	mark := doc.Call("createElement", "span")
	mark.Set("className", "wui-checkbox-mark")
	label.Call("appendChild", mark)

	if e.Label != "" {
		text := doc.Call("createElement", "span")
		text.Set("textContent", " "+e.Label)
		label.Call("appendChild", text)
	}
	return label
}

// renderCard renders <fieldset><legend>Title</legend>…</fieldset> — the
// semantic HTML for a titled, bordered panel; the base CSS styles it to
// match the TUI's title-in-border card.
func (r *wasmRenderer) renderCard(e CardEl, doc js.Value) js.Value {
	n := doc.Call("createElement", "fieldset")
	applyStyle(n, e.Style)
	if e.Title != "" {
		legend := doc.Call("createElement", "legend")
		legend.Set("textContent", e.Title)
		n.Call("appendChild", legend)
	}
	n.Call("appendChild", r.renderEl(e.Child, doc))
	return n
}

func (r *wasmRenderer) renderForm(e FormEl, doc js.Value) js.Value {
	n := doc.Call("createElement", "form")
	applyStyle(n, e.Style)
	for _, c := range e.Children {
		n.Call("appendChild", r.renderEl(c, doc))
	}
	if e.OnSubmit != nil {
		formNode := n
		onSubmit := e.OnSubmit
		submitFn := js.FuncOf(func(this js.Value, args []js.Value) any {
			args[0].Call("preventDefault")
			values := collectFormValues(formNode)
			r.dispatch(onSubmit(values))
			return nil
		})
		r.addFunc(submitFn)
		n.Call("addEventListener", "submit", submitFn)
	}
	return n
}

// collectFormValues gathers text-input values by id. Checkboxes are
// excluded — the TUI's formValues only walks text inputs, and checkbox
// state flows through OnToggle/ToggleMsg instead.
func collectFormValues(formNode js.Value) map[string]string {
	values := make(map[string]string)
	nodeList := formNode.Call("querySelectorAll", `input:not([type="checkbox"]), textarea, select`)
	length := nodeList.Get("length").Int()
	for i := 0; i < length; i++ {
		input := nodeList.Call("item", i)
		id := input.Get("id").String()
		if id != "" {
			values[id] = input.Get("value").String()
		}
	}
	return values
}

func (r *wasmRenderer) renderList(e ListEl, doc js.Value) js.Value {
	tag := "ul"
	if e.Ordered {
		tag = "ol"
	}
	n := doc.Call("createElement", tag)
	applyStyle(n, e.Style)
	for _, item := range e.Items {
		li := doc.Call("createElement", "li")
		li.Call("appendChild", r.renderEl(item, doc))
		n.Call("appendChild", li)
	}
	return n
}

func (r *wasmRenderer) renderScroll(e ScrollAreaEl, doc js.Value) js.Value {
	n := doc.Call("createElement", "div")
	n.Get("dataset").Set("wuiScroll", r.scrollSeq)
	r.scrollSeq++
	css := "overflow:auto;"
	if e.MaxHeight > 0 {
		// MaxHeight is terminal rows, like every other vertical unit:
		// lh is the CSS analogue, with an em fallback.
		css += fmt.Sprintf("max-height:%dem;max-height:%dlh;", e.MaxHeight, e.MaxHeight)
	}
	n.Set("style", css+styleToCSS(e.Style))
	n.Call("appendChild", r.renderEl(e.Child, doc))
	return n
}

func (r *wasmRenderer) renderLink(e LinkEl, doc js.Value) js.Value {
	n := doc.Call("createElement", "a")
	n.Set("textContent", e.Label)
	n.Set("href", e.Href)
	// Same id scheme as the TUI focus ring; keeps focus across renders.
	n.Set("id", "link:"+e.Href)
	applyStyle(n, e.Style)
	return n
}

func (r *wasmRenderer) renderTable(e TableEl, doc js.Value) js.Value {
	table := doc.Call("createElement", "table")
	applyStyle(table, e.Style)

	thead := doc.Call("createElement", "thead")
	headRow := doc.Call("createElement", "tr")
	for _, col := range e.Columns {
		th := doc.Call("createElement", "th")
		th.Set("textContent", col)
		headRow.Call("appendChild", th)
	}
	thead.Call("appendChild", headRow)
	table.Call("appendChild", thead)

	tbody := doc.Call("createElement", "tbody")
	for _, row := range e.Rows {
		tr := doc.Call("createElement", "tr")
		for _, cell := range row {
			td := doc.Call("createElement", "td")
			td.Set("textContent", cell)
			tr.Call("appendChild", td)
		}
		tbody.Call("appendChild", tr)
	}
	table.Call("appendChild", tbody)
	return table
}

func applyStyle(n js.Value, s Style) {
	css := styleToCSS(s)
	if css != "" {
		existing := n.Get("style").Get("cssText").String()
		n.Set("style", existing+css)
	}
}

// baseCSS is the default stylesheet injected by WASM builds (disable
// with WithoutBaseCSS). It styles the semantic HTML output to visually
// match the TUI renderer: monospace type on a dark background, buttons
// drawn as "[ Label ]" that reverse-video on focus, unordered lists
// with "- " markers, and bordered tables.
const baseCSS = `
:root { color-scheme: dark; }
html, body { height: 100%; }
body {
  margin: 0;
  background: #14151a;
  color: #e6e6e6;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, "Liberation Mono", monospace;
  font-size: 14px;
  line-height: 1.4;
}
/* pre-wrap: runs of spaces are significant in a terminal (column
   alignment via %-Ns etc.) and must survive in HTML too.
   The root is a full-viewport flex column so a top-level element with
   Height: Fill (Fullscreen, AppShell, Centered) can grow to take the
   whole screen; align-items keeps children at their natural width,
   matching the TUI. */
#wui-root {
  padding: 1em 1ch;
  white-space: pre-wrap;
  box-sizing: border-box;
  min-height: 100vh;
  min-height: 100dvh;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
}
#wui-root button {
  font: inherit;
  color: inherit;
  background: none;
  border: none;
  padding: 0;
  cursor: pointer;
  width: fit-content;
}
#wui-root button::before { content: "[ "; }
#wui-root button::after { content: " ]"; }
#wui-root button:hover:not(:disabled),
#wui-root button:focus-visible {
  background: #e6e6e6;
  color: #14151a;
  outline: none;
}
#wui-root button:disabled { opacity: 0.45; cursor: default; }
#wui-root input:not([type="checkbox"]) {
  font: inherit;
  color: inherit;
  background: #1f2128;
  border: 1px solid #3a3d46;
  border-radius: 3px;
  padding: 0 1ch;
}
#wui-root input:focus { outline: none; border-color: #7aa2f7; }
#wui-root label.wui-checkbox { cursor: pointer; width: fit-content; }
#wui-root label.wui-checkbox input {
  position: absolute;
  opacity: 0;
  width: 1px;
  height: 1px;
  margin: 0;
}
#wui-root .wui-checkbox-mark::before { content: "[ ]"; }
#wui-root input:checked + .wui-checkbox-mark::before { content: "[x]"; }
#wui-root input:focus-visible + .wui-checkbox-mark {
  background: #e6e6e6;
  color: #14151a;
}
#wui-root input:disabled + .wui-checkbox-mark { opacity: 0.45; }
#wui-root input:disabled ~ span { opacity: 0.45; }
#wui-root fieldset {
  border: 1px solid #3a3d46;
  border-radius: 6px;
  margin: 0;
  padding: 0.25lh 1ch;
  min-width: 0;
  width: fit-content;
}
#wui-root legend { font-weight: bold; padding: 0 1ch; }
#wui-root a { color: inherit; }
#wui-root a:focus-visible {
  background: #e6e6e6;
  color: #14151a;
  outline: none;
}
#wui-root ul { list-style: none; margin: 0; padding: 0; }
#wui-root ul > li::before { content: "- "; }
#wui-root ol { margin: 0; padding: 0; list-style-position: inside; }
#wui-root table { border-collapse: collapse; }
#wui-root th, #wui-root td {
  border: 1px solid #3a3d46;
  padding: 0 1ch;
  text-align: left;
}
/* No border by default, matching the TUI: a TextArea inside a Card
   must not draw a second frame inside the card's. Opt in with
   Style.Border. */
#wui-root textarea {
  font: inherit;
  color: inherit;
  background: #1f2128;
  border: none;
  border-radius: 3px;
  padding: 0 1ch;
  resize: vertical;
  width: 100%;
  box-sizing: border-box;
}
#wui-root textarea:focus { outline: 1px solid #7aa2f7; }
#wui-root select {
  font: inherit;
  color: inherit;
  background: #1f2128;
  border: 1px solid #3a3d46;
  border-radius: 3px;
  padding: 0 1ch;
}
#wui-root select:focus { outline: none; border-color: #7aa2f7; }
#wui-root hr.wui-divider {
  border: none;
  border-top: 1px solid #3a3d46;
  margin: 0.5lh 0;
  width: 100%;
}
/* A labelled divider is the label with a rule running off each side,
   matching the TUI's "── Label ──────". */
#wui-root .wui-divider-labeled {
  display: flex;
  align-items: center;
  gap: 1ch;
  width: 100%;
}
#wui-root .wui-divider-labeled::before,
#wui-root .wui-divider-labeled::after {
  content: "";
  border-top: 1px solid #3a3d46;
  flex: 1 1 auto;
}
#wui-root .wui-divider-labeled::before { flex-grow: 0; width: 2ch; }
#wui-root .wui-progress { display: inline-flex; align-items: center; }
#wui-root progress {
  -webkit-appearance: none;
  appearance: none;
  height: 1lh;
  vertical-align: middle;
}
#wui-root progress::-webkit-progress-bar { background: #1f2128; }
#wui-root progress::-webkit-progress-value { background: #7aa2f7; }
#wui-root progress::-moz-progress-bar { background: #7aa2f7; }

/* Status bar: a fixed strip across the bottom of the viewport,
   mirroring the TUI's reverse-video bottom row. */
body.wui-has-status #wui-root { padding-bottom: 3lh; }
#wui-status {
  position: fixed;
  left: 0;
  right: 0;
  bottom: 0;
  display: flex;
  justify-content: space-between;
  gap: 2ch;
  padding: 0 1ch;
  background: #e6e6e6;
  color: #14151a;
  font-family: inherit;
  font-size: inherit;
  line-height: 1.6;
  white-space: pre;
  overflow: hidden;
}
#wui-status .wui-status-side { display: flex; gap: 0; min-width: 0; }
#wui-status .wui-status-sep { opacity: 0.5; }
#wui-status .wui-status-right { justify-content: flex-end; }
`

// renderStatus draws (or removes) the fixed bottom status strip. It
// lives outside #wui-root so the full-tree replace never touches it.
func renderStatus(doc js.Value, s Status) {
	body := doc.Get("body")
	existing := doc.Call("getElementById", "wui-status")

	if s.Hidden || s.Empty() {
		if !existing.IsNull() {
			existing.Call("remove")
		}
		body.Get("classList").Call("remove", "wui-has-status")
		return
	}

	bar := existing
	if bar.IsNull() {
		bar = doc.Call("createElement", "div")
		bar.Set("id", "wui-status")
		body.Call("appendChild", bar)
	}
	bar.Set("innerHTML", "")
	if css := styleToCSS(s.Style); css != "" {
		bar.Set("style", css)
	}
	body.Get("classList").Call("add", "wui-has-status")

	left, right := s.sides()
	bar.Call("appendChild", statusSide(doc, left, s.separator(), false))
	bar.Call("appendChild", statusSide(doc, right, s.separator(), true))
}

// statusSide builds one aligned group of status segments, separators
// included.
func statusSide(doc js.Value, items []StatusItem, sep string, right bool) js.Value {
	n := doc.Call("createElement", "div")
	class := "wui-status-side"
	if right {
		class += " wui-status-right"
	}
	n.Set("className", class)

	first := true
	for _, it := range items {
		if it.Text == "" {
			continue
		}
		if !first {
			s := doc.Call("createElement", "span")
			s.Set("className", "wui-status-sep")
			s.Set("textContent", sep)
			n.Call("appendChild", s)
		}
		first = false

		seg := doc.Call("createElement", "span")
		seg.Set("textContent", it.Text)
		applyStyle(seg, it.Style)
		n.Call("appendChild", seg)
	}
	return n
}

// renderResponsive emits every variant and lets CSS container queries
// decide which one is visible. Doing the switching in CSS rather than
// in Go means resizing the window reflows immediately, without a round
// trip through the model — the browser counterpart of the TUI reading
// its available width at render time.
//
// The wrapper is an inline-size container, so the queries measure the
// space the element actually occupies, matching the TUI's
// container-relative behaviour rather than the viewport.
func (r *wasmRenderer) renderResponsive(e ResponsiveEl, doc js.Value, inRow bool) js.Value {
	switch len(e.Variants) {
	case 0:
		return doc.Call("createDocumentFragment")
	case 1:
		r.inRow = inRow
		return r.renderEl(e.Variants[0].Content, doc)
	}

	outerCSS, innerCSS := responsiveWrapperCSS(e.Variants[len(e.Variants)-1].MinWidth, inRow)
	outer := doc.Call("createElement", "div")
	outer.Set("className", "wui-responsive")
	outer.Set("style", outerCSS)
	n := doc.Call("createElement", "div")
	n.Set("style", innerCSS)
	outer.Call("appendChild", n)

	seq := r.bpSeq
	r.bpSeq++
	style := doc.Call("createElement", "style")
	style.Set("textContent", responsiveCSS(seq, e.Variants))
	n.Call("appendChild", style)

	for i, v := range e.Variants {
		wrap := doc.Call("createElement", "div")
		wrap.Set("className", responsiveClass(seq, i))
		wrap.Call("appendChild", r.renderEl(v.Content, doc))
		n.Call("appendChild", wrap)
	}
	return outer
}

// injectBaseCSS appends the default stylesheet to <head>, once.
func injectBaseCSS(doc js.Value) {
	if existing := doc.Call("getElementById", "wui-base-css"); !existing.IsNull() {
		return
	}
	style := doc.Call("createElement", "style")
	style.Set("id", "wui-base-css")
	style.Set("textContent", baseCSS)
	doc.Get("head").Call("appendChild", style)
}
