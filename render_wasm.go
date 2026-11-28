//go:build js

package wui

import (
	"strings"
	"syscall/js"
)

// wasmRenderer renders an Element tree into a root DOM node by patching:
// each render describes the tree as vnodes (see describeTree) and
// updates the live DOM in place toward that description, creating and
// removing nodes only where the shape changed. Nodes the user is
// interacting with therefore keep their browser-owned state — focus,
// caret, scroll offset, in-progress typing — across renders.
//
// Event listeners are registered once per DOM node; each reads its
// handler from a slot that every patch updates, so re-rendering does
// not churn js.Funcs.
type wasmRenderer struct {
	root     js.Value
	dispatch func(Msg)
	doc      js.Value
	tree     *mounted

	// emptyWatch observes Responsive wrappers that have an Empty
	// variant, re-checking which variant shows whenever their size
	// changes; see watchEmptyAttr. Created on first use.
	emptyWatch   js.Value
	emptyWatchFn js.Func
}

// mounted is a vnode together with the DOM node created for it.
type mounted struct {
	v         *vnode
	dom       js.Value
	listeners map[string]*listener
	kids      []*mounted
}

// listener is a DOM event listener whose handler can be swapped.
type listener struct {
	fn vhandler
	js js.Func
}

func newWASMRenderer(root js.Value, dispatch func(Msg)) *wasmRenderer {
	return &wasmRenderer{
		root:     root,
		dispatch: dispatch,
		doc:      js.Global().Get("document"),
	}
}

// Render patches the DOM under root to match el.
func (r *wasmRenderer) Render(el Element) {
	activeID := ""
	if active := r.doc.Get("activeElement"); !active.IsNull() && !active.IsUndefined() &&
		r.root.Call("contains", active).Bool() {
		activeID = active.Get("id").String()
	}

	v := describeTree(el)
	if r.tree == nil {
		r.root.Set("textContent", "")
		r.tree = r.create(v)
		r.root.Call("appendChild", r.tree.dom)
	} else {
		r.tree = r.patch(r.tree, v)
	}

	if activeID == "" {
		return
	}
	if active := r.doc.Get("activeElement"); active.IsNull() || !r.root.Call("contains", active).Bool() {
		if n := r.doc.Call("getElementById", activeID); !n.IsNull() {
			n.Call("focus", map[string]any{"preventScroll": true})
		}
	}
}

// create builds the DOM for v and everything under it.
func (r *wasmRenderer) create(v *vnode) *mounted {
	m := &mounted{v: v}
	if v.tag == commentTag {
		m.dom = r.doc.Call("createComment", "")
		return m
	}
	m.dom = r.doc.Call("createElement", v.tag)
	for name, val := range v.attrs {
		m.dom.Call("setAttribute", name, val)
	}
	if len(v.kids) == 0 {
		if v.text != "" {
			m.dom.Set("textContent", v.text)
		}
	} else {
		m.kids = make([]*mounted, len(v.kids))
		for i, k := range v.kids {
			m.kids[i] = r.create(k)
			m.dom.Call("appendChild", m.kids[i].dom)
		}
	}
	for _, p := range v.props {
		m.dom.Set(p.name, p.value)
	}
	r.listen(m, v.on)
	if _, ok := v.attrs[watchEmptyAttr]; ok {
		r.watchEmpty(m.dom)
	}
	return m
}

// patch updates m's DOM to match v and returns the mounted node now in
// m's place: m itself, or a replacement when the tag or key changed.
func (r *wasmRenderer) patch(m *mounted, v *vnode) *mounted {
	if m.v.tag != v.tag || m.v.key != v.key {
		n := r.create(v)
		m.dom.Call("replaceWith", n.dom)
		r.release(m)
		return n
	}
	if v.tag == commentTag {
		m.v = v
		return m
	}

	old := m.v
	for name, val := range v.attrs {
		if cur, ok := old.attrs[name]; !ok || cur != val {
			m.dom.Call("setAttribute", name, val)
		}
	}
	for name := range old.attrs {
		if _, ok := v.attrs[name]; !ok {
			m.dom.Call("removeAttribute", name)
		}
	}

	switch {
	case len(v.kids) > 0:
		if len(m.kids) == 0 && old.text != "" {
			m.dom.Set("textContent", "")
		}
		r.patchKids(m, v.kids)
	case len(m.kids) > 0:
		for _, k := range m.kids {
			r.release(k)
		}
		m.kids = nil
		m.dom.Set("textContent", v.text)
	case v.text != old.text:
		m.dom.Set("textContent", v.text)
	}

	for i, p := range v.props {
		switch {
		case p.live:
			if !propEquals(m.dom.Get(p.name), p.value) {
				m.dom.Set(p.name, p.value)
			}
		case i >= len(old.props) || old.props[i].name != p.name || old.props[i].value != p.value:
			m.dom.Set(p.name, p.value)
		}
	}

	r.listen(m, v.on)
	_, was := old.attrs[watchEmptyAttr]
	_, is := v.attrs[watchEmptyAttr]
	switch {
	case is && !was:
		r.watchEmpty(m.dom)
	case was && !is:
		r.unwatchEmpty(m.dom)
	case is:
		markEmptyPick(m.dom)
	}
	m.v = v
	return m
}

// patchKids patches m's children toward want. A keyed vnode reuses
// the old child with the same key wherever it was; an unkeyed one reuses
// the first remaining unkeyed child with the same tag, and is created
// fresh when there is none (a different tag could only be replaced, and
// taking it would rob a later sibling of its match). Inserting or
// removing a sibling
// therefore does not tear down the stateful nodes after it. Children
// that moved are reordered in the DOM, and leftovers are removed.
func (r *wasmRenderer) patchKids(m *mounted, want []*vnode) {
	if sameShape(m.kids, want) {
		for i, v := range want {
			m.kids[i] = r.patch(m.kids[i], v)
		}
		return
	}

	keyed := map[string]*mounted{}
	var unkeyed []*mounted
	for _, k := range m.kids {
		if k.v.key != "" {
			if _, dup := keyed[k.v.key]; !dup {
				keyed[k.v.key] = k
				continue
			}
		}
		unkeyed = append(unkeyed, k)
	}
	takeUnkeyed := func(tag string) *mounted {
		for i, k := range unkeyed {
			if k != nil && k.v.tag == tag {
				unkeyed[i] = nil
				return k
			}
		}
		return nil
	}

	next := make([]*mounted, len(want))
	for i, v := range want {
		var old *mounted
		if v.key != "" {
			if k, ok := keyed[v.key]; ok {
				old = k
				delete(keyed, v.key)
			}
		} else {
			old = takeUnkeyed(v.tag)
		}
		if old == nil {
			next[i] = r.create(v)
			continue
		}
		next[i] = r.patch(old, v)
	}

	for _, k := range keyed {
		r.unmount(k)
	}
	for _, k := range unkeyed {
		if k != nil {
			r.unmount(k)
		}
	}

	nodes := m.dom.Get("childNodes")
	for i, k := range next {
		cur := nodes.Index(i)
		if cur.IsUndefined() || cur.IsNull() {
			m.dom.Call("appendChild", k.dom)
		} else if !cur.Equal(k.dom) {
			m.dom.Call("insertBefore", k.dom, cur)
		}
	}
	m.kids = next
}

// sameShape reports whether want pairs with kids one to one by
// position: same length, and the same tag and key at every index.
func sameShape(kids []*mounted, want []*vnode) bool {
	if len(kids) != len(want) {
		return false
	}
	for i, k := range kids {
		if k.v.tag != want[i].tag || k.v.key != want[i].key {
			return false
		}
	}
	return true
}

// unmount removes m from the DOM and releases it.
func (r *wasmRenderer) unmount(m *mounted) {
	m.dom.Call("remove")
	r.release(m)
}

// listen points m's listeners at the handlers in on, registering a DOM
// listener the first time an event type appears. Event types no longer
// handled keep their listener with no handler, so the registration
// never has to be undone mid-dispatch.
func (r *wasmRenderer) listen(m *mounted, on map[string]vhandler) {
	for _, l := range m.listeners {
		l.fn = nil
	}
	for typ, fn := range on {
		if l, ok := m.listeners[typ]; ok {
			l.fn = fn
			continue
		}
		l := &listener{fn: fn}
		l.js = js.FuncOf(func(this js.Value, args []js.Value) any {
			if l.fn == nil {
				return nil
			}
			if msg := l.fn(jsEvent{args[0]}); msg != nil {
				r.dispatch(msg)
			}
			return nil
		})
		if m.listeners == nil {
			m.listeners = map[string]*listener{}
		}
		m.listeners[typ] = l
		m.dom.Call("addEventListener", typ, l.js)
	}
}

// release frees the js.Funcs of m and everything under it. Listeners
// are removed before their js.Func is released: an event still
// propagating through the detached nodes (a keydown whose handler
// removed its own form) then skips them instead of calling a released
// function.
func (r *wasmRenderer) release(m *mounted) {
	if _, ok := m.v.attrs[watchEmptyAttr]; ok {
		r.unwatchEmpty(m.dom)
	}
	for typ, l := range m.listeners {
		l.fn = nil
		m.dom.Call("removeEventListener", typ, l.js)
		l.js.Release()
	}
	m.listeners = nil
	for _, k := range m.kids {
		r.release(k)
	}
}

// watchEmpty starts observing a Responsive wrapper so markEmptyPick
// runs whenever its size changes. ResizeObserver delivers the first
// observation, and every later one, after layout and before paint, so
// the gap is corrected without a visible flicker.
func (r *wasmRenderer) watchEmpty(outer js.Value) {
	if r.emptyWatch.IsUndefined() {
		r.emptyWatchFn = js.FuncOf(func(this js.Value, args []js.Value) any {
			entries := args[0]
			for i, n := 0, entries.Length(); i < n; i++ {
				markEmptyPick(entries.Index(i).Get("target"))
			}
			return nil
		})
		r.emptyWatch = js.Global().Get("ResizeObserver").New(r.emptyWatchFn)
	}
	r.emptyWatch.Call("observe", outer)
}

// unwatchEmpty stops observing a wrapper and clears its flag.
func (r *wasmRenderer) unwatchEmpty(outer js.Value) {
	if !r.emptyWatch.IsUndefined() {
		r.emptyWatch.Call("unobserve", outer)
	}
	outer.Call("removeAttribute", emptyFlagAttr)
}

// markEmptyPick sets emptyFlagAttr on a Responsive wrapper while one of
// its Empty variants is the variant on display, and clears it
// otherwise.
func markEmptyPick(outer js.Value) {
	variants := outer.Call("querySelectorAll", ":scope > div > ["+emptyVariantAttr+"]")
	empty := false
	for i, n := 0, variants.Length(); i < n; i++ {
		if js.Global().Call("getComputedStyle", variants.Index(i)).Get("display").String() != "none" {
			empty = true
			break
		}
	}
	if empty {
		outer.Call("setAttribute", emptyFlagAttr, "")
	} else {
		outer.Call("removeAttribute", emptyFlagAttr)
	}
}

// propEquals compares a live DOM property with a described value.
func propEquals(cur js.Value, want any) bool {
	switch w := want.(type) {
	case bool:
		return cur.Type() == js.TypeBoolean && cur.Bool() == w
	case string:
		return cur.Type() == js.TypeString && cur.String() == w
	}
	return false
}

// jsEvent adapts a DOM event to domEvent.
type jsEvent struct{ ev js.Value }

func (e jsEvent) Type() string           { return e.ev.Get("type").String() }
func (e jsEvent) Key() string            { return e.ev.Get("key").String() }
func (e jsEvent) IsComposing() bool      { return e.ev.Get("isComposing").Truthy() }
func (e jsEvent) DefaultPrevented() bool { return e.ev.Get("defaultPrevented").Bool() }
func (e jsEvent) PreventDefault()        { e.ev.Call("preventDefault") }
func (e jsEvent) TargetTag() string      { return e.ev.Get("target").Get("tagName").String() }
func (e jsEvent) TargetType() string     { return e.ev.Get("target").Get("type").String() }
func (e jsEvent) TargetValue() string    { return e.ev.Get("target").Get("value").String() }
func (e jsEvent) TargetChecked() bool    { return e.ev.Get("target").Get("checked").Truthy() }

func (e jsEvent) FormValues() map[string]string {
	return collectFormValues(e.ev.Get("currentTarget"))
}

func (e jsEvent) Flag(name string) bool {
	return e.ev.Get("currentTarget").Get(name).Truthy()
}

func (e jsEvent) SetFlag(name string, v bool) {
	e.ev.Get("currentTarget").Set(name, v)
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

// applyClass adds s.Class's names to n's class list.
func applyClass(n js.Value, s Style) {
	for _, name := range strings.Fields(s.Class) {
		n.Get("classList").Call("add", name)
	}
}

func applyStyle(n js.Value, s Style) {
	applyClass(n, s)
	css := styleToCSS(s)
	if css != "" {
		existing := n.Get("style").Get("cssText").String()
		n.Set("style", existing+css)
	}
}

// renderStatus draws (or removes) the fixed bottom status strip. It
// lives outside #wui-root so patching the app tree never touches it.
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

// injectStylesheets appends the WithStylesheet sheets to <head>, in
// order, after the base stylesheet.
func injectStylesheets(doc js.Value, sheets []string) {
	for _, css := range sheets {
		style := doc.Call("createElement", "style")
		style.Set("className", "wui-user-css")
		style.Set("textContent", css)
		doc.Get("head").Call("appendChild", style)
	}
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
