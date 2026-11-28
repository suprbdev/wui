package wui

import (
	"fmt"
	"strconv"
	"strings"
)

// vnode describes one DOM node the browser renderer should produce. The
// WASM renderer keeps the vnodes of the last render and patches the
// live DOM toward each new description, so nodes the user is
// interacting with (focus, caret, scroll offset, an open dropdown)
// survive re-renders. Describing is pure Go, which keeps the element →
// HTML mapping testable without a browser.
type vnode struct {
	// tag is the element name, or commentTag for a placeholder that
	// renders nothing but holds its position among its siblings.
	tag string

	// key distinguishes nodes that share a tag but must not be patched
	// into one another — two inputs with different IDs, an ordered and
	// an unordered list. A key change replaces the node.
	key string

	attrs map[string]string
	props []vprop

	// text is the node's textContent. A node has either text or kids.
	text string
	kids []*vnode

	// on maps a DOM event type to its handler.
	on map[string]vhandler
}

// commentTag marks a vnode rendered as an empty comment node.
const commentTag = "#comment"

// vprop is a DOM property (as opposed to an attribute) set on a node.
type vprop struct {
	name  string
	value any

	// live props are compared against the node's current DOM value,
	// so a user edit the app did not accept is reverted (checked,
	// select value). Other props are only written when the described
	// value changes between renders, so in-progress typing survives
	// renders that leave the spec value alone (input/textarea value).
	live bool
}

// vhandler handles a DOM event, returning the Msg to dispatch or nil.
type vhandler func(ev domEvent) Msg

// domEvent is the part of a DOM event the handlers read. The WASM
// renderer backs it with the real event; tests use a fake.
type domEvent interface {
	Type() string
	Key() string
	IsComposing() bool
	DefaultPrevented() bool
	PreventDefault()
	TargetTag() string
	TargetType() string
	TargetValue() string
	TargetChecked() bool

	// FormValues collects the values of the form the listener is
	// attached to; see collectFormValues.
	FormValues() map[string]string

	// Flag and SetFlag keep a boolean on the node the listener is
	// attached to, so per-node state outlives the handler closures
	// that each render replaces.
	Flag(name string) bool
	SetFlag(name string, v bool)
}

// describer turns an Element tree into vnodes. It carries the context
// a node's description depends on beyond the element itself.
type describer struct {
	// inRow reports whether the element being described is a direct
	// child of a Row Box. describeBox sets it before each child and
	// describe consumes it, so it never leaks to grandchildren.
	inRow bool

	// gap is the Gap of the Box the element being described is a
	// direct child of, set and consumed like inRow.
	gap int

	// bpSeq numbers Responsive elements in tree order so each gets
	// unique breakpoint class names that stay stable frame to frame.
	bpSeq int
}

// describeTree returns the vnode for a whole View.
func describeTree(el Element) *vnode {
	var d describer
	return d.describe(el)
}

func (d *describer) describe(el Element) *vnode {
	inRow, gap := d.inRow, d.gap
	d.inRow, d.gap = false, 0
	switch e := el.(type) {
	case TextEl:
		return styled(&vnode{tag: "span", text: e.Content}, "", e.Style)
	case BoxEl:
		return d.describeBox(e)
	case ButtonEl:
		return describeButton(e)
	case TextInputEl:
		return describeTextInput(e)
	case CheckboxEl:
		return describeCheckbox(e)
	case CardEl:
		n := styled(&vnode{tag: "fieldset"}, "", e.Style)
		if e.Title != "" {
			n.kids = append(n.kids, &vnode{tag: "legend", key: "legend", text: e.Title})
		}
		n.kids = append(n.kids, d.describe(orEmpty(e.Child)))
		return n
	case FormEl:
		return d.describeForm(e)
	case ListEl:
		return d.describeList(e)
	case ScrollAreaEl:
		css := "overflow:auto;"
		if e.MaxHeight > 0 {
			css += fmt.Sprintf("max-height:%dem;max-height:%dlh;", e.MaxHeight, e.MaxHeight)
		}
		n := styled(&vnode{tag: "div"}, css, e.Style)
		n.kids = []*vnode{d.describe(orEmpty(e.Child))}
		return n
	case LinkEl:
		n := styled(&vnode{tag: "a", key: "link:" + e.Href, text: e.Label}, "", e.Style)
		n.attrs["href"] = e.Href
		n.attrs["id"] = "link:" + e.Href
		return n
	case TableEl:
		return describeTable(e)
	case ResponsiveEl:
		return d.describeResponsive(e, inRow, gap)
	case SpacerEl:
		return &vnode{tag: "span", attrs: map[string]string{"style": spacerCSS(e.Size, inRow)}}
	case DividerEl:
		if e.Label == "" {
			return styled(&vnode{tag: "hr", key: "rule"}, "", e.Style.Classed("wui-divider"))
		}
		n := styled(&vnode{tag: "div", key: "labeled"}, "", e.Style.Classed("wui-divider-labeled"))
		n.kids = []*vnode{{tag: "span", text: e.Label}}
		return n
	case ProgressEl:
		return describeProgress(e)
	case SpinnerEl:
		text := spinnerGlyph(e.Frame)
		if e.Label != "" {
			text += " " + e.Label
		}
		return styled(&vnode{tag: "span", text: text}, "", e.Style)
	case SelectEl:
		return describeSelect(e)
	case TextAreaEl:
		return describeTextArea(e)
	case KeyedEl:
		d.inRow, d.gap = inRow, gap
		n := d.describe(e.Child)
		n.key = "keyed:" + e.Key
		return n
	case nil, EmptyEl:
		return &vnode{tag: commentTag}
	}
	return &vnode{tag: "span"}
}

// styled sets n's style attribute to css followed by s, and its class
// attribute from s.Class. It returns n for chaining.
func styled(n *vnode, css string, s Style) *vnode {
	if n.attrs == nil {
		n.attrs = map[string]string{}
	}
	if css += styleToCSS(s); css != "" {
		n.attrs["style"] = css
	}
	if c := strings.Join(strings.Fields(s.Class), " "); c != "" {
		n.attrs["class"] = c
	}
	return n
}

// boolAttr sets or omits a boolean attribute such as disabled.
func boolAttr(n *vnode, name string, on bool) {
	if on {
		n.attrs[name] = ""
	}
}

func (d *describer) describeBox(e BoxEl) *vnode {
	dir := "row"
	if e.Direction == Column {
		dir = "column"
	}
	css := "display:flex;flex-direction:" + dir + ";"
	if e.Wrap {
		css += "flex-wrap:wrap;"
	}
	if e.Gap > 0 {
		css += fmt.Sprintf("column-gap:%dch;row-gap:%dem;row-gap:%dlh;", e.Gap, e.Gap, e.Gap)
	}
	if a := alignItemsCSS(e.Align); a != "" {
		css += "align-items:" + a + ";"
	}
	if j := justifyContentCSS(e.Justify); j != "" {
		css += "justify-content:" + j + ";"
	}
	n := styled(&vnode{tag: "div"}, css, e.Style)
	n.kids = make([]*vnode, 0, len(e.Children))
	for _, c := range e.Children {
		d.inRow, d.gap = e.Direction == Row, e.Gap
		n.kids = append(n.kids, d.describe(c))
	}
	return n
}

func describeButton(e ButtonEl) *vnode {
	n := styled(&vnode{tag: "button", text: e.Label}, "", e.Style)
	n.attrs["id"] = buttonFocusKey(e)
	n.key = n.attrs["id"]
	boolAttr(n, "disabled", e.Disabled)
	if e.OnClick == nil {
		n.attrs["type"] = "submit"
		return n
	}
	n.attrs["type"] = "button"
	onClick := e.OnClick
	n.on = map[string]vhandler{"click": func(domEvent) Msg { return onClick() }}
	return n
}

func describeTextInput(e TextInputEl) *vnode {
	n := styled(&vnode{tag: "input", key: "input:" + e.ID}, "", e.Style)
	n.attrs["id"] = e.ID
	n.attrs["type"] = "text"
	if e.Password {
		n.attrs["type"] = "password"
	}
	if e.Placeholder != "" {
		n.attrs["placeholder"] = e.Placeholder
	}
	boolAttr(n, "disabled", e.Disabled)
	n.props = []vprop{{name: "value", value: e.Value}}
	n.on = map[string]vhandler{}
	if e.OnChange != nil {
		onChange := e.OnChange
		n.on["input"] = func(ev domEvent) Msg { return onChange(ev.TargetValue()) }
	}
	if e.OnSubmit != nil {
		onSubmit := e.OnSubmit
		n.on["keydown"] = func(ev domEvent) Msg {
			if ev.Key() != "Enter" || ev.IsComposing() {
				return nil
			}
			// Claims the Enter so the enclosing form does not submit
			// too: the input's own handler wins, as in the TUI.
			ev.PreventDefault()
			return onSubmit(ev.TargetValue())
		}
	}
	return n
}

func describeTextArea(e TextAreaEl) *vnode {
	n := styled(&vnode{tag: "textarea", key: "textarea:" + e.ID}, "", e.Style)
	n.attrs["id"] = e.ID
	rows := e.Rows
	if rows <= 0 {
		rows = 4
	}
	n.attrs["rows"] = strconv.Itoa(rows)
	if e.Placeholder != "" {
		n.attrs["placeholder"] = e.Placeholder
	}
	boolAttr(n, "disabled", e.Disabled)
	n.props = []vprop{{name: "value", value: e.Value}}
	if e.OnChange != nil {
		onChange := e.OnChange
		n.on = map[string]vhandler{"input": func(ev domEvent) Msg { return onChange(ev.TargetValue()) }}
	}
	return n
}

// describeCheckbox renders <label><input type="checkbox"><span/></label>.
// The native checkbox is visually hidden (browsers cannot restyle it as
// text) and a sibling span draws the TUI-style "[ ]"/"[x]" mark via the
// base CSS; the input still provides focus, keyboard toggling, and the
// change event.
func describeCheckbox(e CheckboxEl) *vnode {
	label := styled(&vnode{tag: "label", key: "checkbox:" + e.ID}, "", e.Style.Classed("wui-checkbox"))
	input := &vnode{tag: "input", attrs: map[string]string{"type": "checkbox", "id": e.ID}}
	boolAttr(input, "disabled", e.Disabled)
	input.props = []vprop{{name: "checked", value: e.Checked, live: true}}
	spec := e
	input.on = map[string]vhandler{"change": func(ev domEvent) Msg {
		return checkboxToggleMsg(spec, ev.TargetChecked())
	}}
	label.kids = []*vnode{input, {tag: "span", attrs: map[string]string{"class": "wui-checkbox-mark"}}}
	if e.Label != "" {
		label.kids = append(label.kids, &vnode{tag: "span", text: " " + e.Label})
	}
	return label
}

func describeSelect(e SelectEl) *vnode {
	n := styled(&vnode{tag: "select", key: "select:" + e.ID}, "", e.Style)
	n.attrs["id"] = e.ID
	boolAttr(n, "disabled", e.Disabled)
	value := e.Value
	if len(e.Options) > 0 {
		value = e.Options[0].Value
	}
	for _, o := range e.Options {
		label := o.Label
		if label == "" {
			label = o.Value
		}
		n.kids = append(n.kids, &vnode{tag: "option", text: label, attrs: map[string]string{"value": o.Value}})
		if o.Value == e.Value {
			value = e.Value
		}
	}
	n.props = []vprop{{name: "value", value: value, live: true}}
	spec := e
	n.on = map[string]vhandler{"change": func(ev domEvent) Msg { return selectChangeMsg(spec, ev.TargetValue()) }}
	return n
}

// formEnterFlag marks, on a form node, an Enter keydown in a
// single-line input that has not yet led to a submit event.
const formEnterFlag = "wuiEnterPending"

// describeForm wires submission. Enter in a single-line input submits,
// as in the TUI. Browsers do that natively only by implicit submission,
// which needs a submit button or a lone text field, so an Enter press
// that ends without a submit event submits on keyup instead. Waiting
// for keyup rather than preventing the keydown avoids a double submit
// when the browser does submit on its own. An input's own OnSubmit
// calls preventDefault on the keydown and so wins. A form without
// OnSubmit still cancels native submission, which would reload the
// page.
func (d *describer) describeForm(e FormEl) *vnode {
	n := styled(&vnode{tag: "form"}, "", e.Style)
	for _, c := range e.Children {
		n.kids = append(n.kids, d.describe(c))
	}
	onSubmit := e.OnSubmit
	submit := func(ev domEvent) Msg {
		ev.SetFlag(formEnterFlag, false)
		if onSubmit == nil {
			return nil
		}
		return onSubmit(ev.FormValues())
	}
	n.on = map[string]vhandler{
		"submit": func(ev domEvent) Msg {
			ev.PreventDefault()
			return submit(ev)
		},
		"keydown": func(ev domEvent) Msg {
			if ev.Key() == "Enter" {
				ev.SetFlag(formEnterFlag, !ev.DefaultPrevented() && !ev.IsComposing() &&
					ev.TargetTag() == "INPUT" && ev.TargetType() != "checkbox")
			}
			return nil
		},
		"keyup": func(ev domEvent) Msg {
			if ev.Key() != "Enter" || !ev.Flag(formEnterFlag) {
				return nil
			}
			return submit(ev)
		},
	}
	return n
}

func (d *describer) describeList(e ListEl) *vnode {
	tag := "ul"
	if e.Ordered {
		tag = "ol"
	}
	n := styled(&vnode{tag: tag}, "", e.Style)
	for _, item := range e.Items {
		li := &vnode{tag: "li", kids: []*vnode{d.describe(orEmpty(item))}}
		if k, ok := item.(KeyedEl); ok {
			li.key = "keyed:" + k.Key
		}
		n.kids = append(n.kids, li)
	}
	return n
}

func describeTable(e TableEl) *vnode {
	head := &vnode{tag: "tr"}
	for _, col := range e.Columns {
		head.kids = append(head.kids, &vnode{tag: "th", text: col})
	}
	body := &vnode{tag: "tbody"}
	for _, row := range e.Rows {
		tr := &vnode{tag: "tr"}
		for _, cell := range row {
			tr.kids = append(tr.kids, &vnode{tag: "td", text: cell})
		}
		body.kids = append(body.kids, tr)
	}
	n := styled(&vnode{tag: "table"}, "", e.Style)
	n.kids = []*vnode{{tag: "thead", kids: []*vnode{head}}, body}
	return n
}

// describeProgress uses <progress>, the semantic element, styled by the
// base CSS to read like the TUI's block bar.
func describeProgress(e ProgressEl) *vnode {
	v := clampUnit(e.Value)
	width := e.Width
	if width <= 0 {
		width = 20
	}
	bar := &vnode{tag: "progress", attrs: map[string]string{
		"max":   "1",
		"value": strconv.FormatFloat(v, 'f', -1, 64),
		"style": fmt.Sprintf("width:%dch;", width) + progressCSS(e.Style),
	}}
	if c := strings.Join(strings.Fields(e.Style.Class), " "); c != "" {
		bar.attrs["class"] = c
	}
	n := &vnode{tag: "span", attrs: map[string]string{"class": "wui-progress"}, kids: []*vnode{bar}}
	if e.ShowLabel {
		n.kids = append(n.kids, &vnode{tag: "span", text: fmt.Sprintf(" %d%%", int(v*100+0.5))})
	}
	return n
}

// describeResponsive emits every variant and lets CSS container queries
// decide which one is visible. Doing the switching in CSS rather than
// in Go means resizing the window reflows immediately, without a round
// trip through the model — the browser counterpart of the TUI reading
// its available width at render time.
//
// The wrapper is an inline-size container, so the queries measure the
// space the element actually occupies, matching the TUI's
// container-relative behaviour rather than the viewport.
func (d *describer) describeResponsive(e ResponsiveEl, inRow bool, gap int) *vnode {
	switch len(e.Variants) {
	case 0:
		return &vnode{tag: commentTag}
	case 1:
		d.inRow, d.gap = inRow, gap
		return d.describe(e.Variants[0].Content)
	}

	outerCSS, innerCSS := responsiveWrapperCSS(e.Variants[len(e.Variants)-1].MinWidth, inRow)
	seq := d.bpSeq
	d.bpSeq++
	outer := &vnode{
		tag:   "div",
		key:   "responsive",
		attrs: map[string]string{"class": "wui-responsive", "style": outerCSS},
	}
	css := responsiveCSS(seq, e.Variants)
	inner := &vnode{tag: "div", attrs: map[string]string{"style": innerCSS}}
	inner.kids = []*vnode{nil}
	cancelGap := gap > 0 && !inRow && hasEmptyVariant(e)
	for i, v := range e.Variants {
		variant := &vnode{
			tag:   "div",
			attrs: map[string]string{"class": responsiveClass(seq, i)},
			kids:  []*vnode{d.describe(v.Content)},
		}
		if cancelGap && isEmpty(v.Content) {
			variant.attrs[emptyVariantAttr] = ""
		}
		inner.kids = append(inner.kids, variant)
	}
	if cancelGap {
		cls := fmt.Sprintf("wui-rsp-%d", seq)
		outer.attrs["class"] += " " + cls
		outer.attrs[watchEmptyAttr] = ""
		css += emptyGapCancelCSS(cls, gap)
	}
	inner.kids[0] = &vnode{tag: "style", text: css}
	outer.kids = []*vnode{inner}
	return outer
}

// The wrapper of a Responsive is a flex item even when the variant on
// show is Empty, so its parent Box's gap still applies on both sides of
// it, while the TUI gives an empty pick no slot. Container queries
// cannot style the wrapper itself, so the browser renderer watches
// wrappers marked with watchEmptyAttr, sets emptyFlagAttr on them while
// a variant marked with emptyVariantAttr is the one displayed, and
// emptyGapCancelCSS turns that flag into a negative end margin of one
// gap, which removes the slot.
const (
	watchEmptyAttr   = "data-wui-watch-empty"
	emptyVariantAttr = "data-wui-empty-variant"
	emptyFlagAttr    = "data-wui-empty"
)

// emptyGapCancelCSS cancels one gap of the parent Column after the
// wrapper with class cls while it is flagged empty. Rows are left
// alone: there the wrapper reserves its widest breakpoint's width
// whatever it shows, which a gap correction cannot remove.
func emptyGapCancelCSS(cls string, gap int) string {
	return fmt.Sprintf(".%s[%s]{margin-bottom:-%dem;margin-bottom:-%dlh;}", cls, emptyFlagAttr, gap, gap)
}

// hasEmptyVariant reports whether any of e's variants renders nothing.
func hasEmptyVariant(e ResponsiveEl) bool {
	for _, v := range e.Variants {
		if isEmpty(v.Content) {
			return true
		}
	}
	return false
}

// isEmpty reports whether el is Empty (or nil), looking through Keyed.
func isEmpty(el Element) bool {
	switch unkeyed(el).(type) {
	case nil, EmptyEl:
		return true
	}
	return false
}
