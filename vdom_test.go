package wui

import (
	"reflect"
	"strings"
	"testing"
)

type fakeEvent struct {
	typ, key       string
	composing      bool
	prevented      bool
	tag, inputType string
	value          string
	checked        bool
	form           map[string]string
	flags          map[string]bool
}

func (e *fakeEvent) Type() string                  { return e.typ }
func (e *fakeEvent) Key() string                   { return e.key }
func (e *fakeEvent) IsComposing() bool             { return e.composing }
func (e *fakeEvent) DefaultPrevented() bool        { return e.prevented }
func (e *fakeEvent) PreventDefault()               { e.prevented = true }
func (e *fakeEvent) TargetTag() string             { return e.tag }
func (e *fakeEvent) TargetType() string            { return e.inputType }
func (e *fakeEvent) TargetValue() string           { return e.value }
func (e *fakeEvent) TargetChecked() bool           { return e.checked }
func (e *fakeEvent) FormValues() map[string]string { return e.form }
func (e *fakeEvent) Flag(name string) bool         { return e.flags[name] }
func (e *fakeEvent) SetFlag(name string, v bool) {
	if e.flags == nil {
		e.flags = map[string]bool{}
	}
	e.flags[name] = v
}

type testMsg string

func TestDescribeEmptyKeepsItsPosition(t *testing.T) {
	v := describeTree(Box(Column, If(false, Text("x")), Text("y")))
	if len(v.kids) != 2 || v.kids[0].tag != commentTag || v.kids[1].text != "y" {
		t.Fatalf("Empty must render as a placeholder so siblings keep their index, got %+v", v.kids)
	}
}

func TestDescribeButtonType(t *testing.T) {
	click := describeTree(Button("Go", func() Msg { return testMsg("go") }))
	if click.attrs["type"] != "button" || click.attrs["id"] != "btn:Go" {
		t.Errorf("OnClick button attrs = %v", click.attrs)
	}
	if got := click.on["click"](&fakeEvent{}); got != testMsg("go") {
		t.Errorf("click handler returned %v", got)
	}
	submit := describeTree(Button("Send", nil))
	if submit.attrs["type"] != "submit" || len(submit.on) != 0 {
		t.Errorf("button without OnClick must be a plain submit button, got %v %v", submit.attrs, submit.on)
	}
}

func TestDescribeInputSubmitClaimsEnter(t *testing.T) {
	v := describeTree(Input("q",
		WithValue("hi"),
		WithOnSubmit(func(s string) Msg { return testMsg("submit:" + s) })))
	if v.key != "input:q" || v.props[0] != (vprop{name: "value", value: "hi"}) {
		t.Errorf("input key %q props %+v", v.key, v.props)
	}
	ev := &fakeEvent{key: "Enter", value: "typed"}
	if got := v.on["keydown"](ev); got != testMsg("submit:typed") || !ev.prevented {
		t.Errorf("Enter: msg %v prevented %v", got, ev.prevented)
	}
	if got := v.on["keydown"](&fakeEvent{key: "a"}); got != nil {
		t.Errorf("non-Enter key dispatched %v", got)
	}
	if got := v.on["keydown"](&fakeEvent{key: "Enter", composing: true}); got != nil {
		t.Errorf("Enter during IME composition dispatched %v", got)
	}
}

func TestDescribeControlledPropsAreLive(t *testing.T) {
	cb := describeTree(Checkbox("c", "C", true, nil))
	input := cb.kids[0]
	if input.props[0] != (vprop{name: "checked", value: true, live: true}) {
		t.Errorf("checkbox checked prop = %+v, want live", input.props)
	}
	if got := input.on["change"](&fakeEvent{checked: false}); got != (ToggleMsg{ID: "c", Checked: false}) {
		t.Errorf("toggle msg = %v", got)
	}

	sel := describeTree(Select("s", Options("a", "b"), "zzz", nil))
	if sel.props[0] != (vprop{name: "value", value: "a", live: true}) {
		t.Errorf("unknown select value must fall back to the first option, got %+v", sel.props)
	}
}

func TestDescribeFormEnterAndSubmit(t *testing.T) {
	var got map[string]string
	v := describeTree(Form(func(m map[string]string) Msg { got = m; return testMsg("sent") }, Input("a")))
	values := map[string]string{"a": "1"}

	ev := &fakeEvent{key: "Enter", tag: "INPUT", inputType: "text", form: values}
	if msg := v.on["keydown"](ev); msg != nil {
		t.Fatalf("keydown dispatched %v", msg)
	}
	if msg := v.on["keyup"](ev); msg != testMsg("sent") || !reflect.DeepEqual(got, values) {
		t.Fatalf("Enter keyup: msg %v values %v", msg, got)
	}
	if msg := v.on["keyup"](ev); msg != nil {
		t.Errorf("second keyup submitted again: %v", msg)
	}

	native := &fakeEvent{key: "Enter", tag: "INPUT", inputType: "text", form: values}
	v.on["keydown"](native)
	if msg := v.on["submit"](native); msg != testMsg("sent") || !native.prevented {
		t.Fatalf("submit: msg %v prevented %v", msg, native.prevented)
	}
	if msg := v.on["keyup"](native); msg != nil {
		t.Errorf("keyup after a native submit submitted again: %v", msg)
	}

	claimed := &fakeEvent{key: "Enter", tag: "INPUT", inputType: "text", prevented: true}
	v.on["keydown"](claimed)
	if msg := v.on["keyup"](claimed); msg != nil {
		t.Errorf("Enter claimed by an input's OnSubmit still submitted the form: %v", msg)
	}

	checkbox := &fakeEvent{key: "Enter", tag: "INPUT", inputType: "checkbox"}
	v.on["keydown"](checkbox)
	if msg := v.on["keyup"](checkbox); msg != nil {
		t.Errorf("Enter on a checkbox submitted the form: %v", msg)
	}
}

func TestDescribeFormWithoutOnSubmitCancelsNativeSubmit(t *testing.T) {
	v := describeTree(Form(nil, Input("a")))
	ev := &fakeEvent{}
	if msg := v.on["submit"](ev); msg != nil || !ev.prevented {
		t.Errorf("msg %v prevented %v; native submission would reload the page", msg, ev.prevented)
	}
}

func TestDescribeResponsiveNumbersInTreeOrder(t *testing.T) {
	r := func() Element { return Responsive(At(0, Text("a")), At(10, Text("b"))) }
	v := describeTree(Box(Column, r(), r()))
	for i, kid := range v.kids {
		inner := kid.kids[0]
		if want := responsiveClass(i, 0); inner.kids[1].attrs["class"] != want {
			t.Errorf("responsive %d first variant class %q, want %q", i, inner.kids[1].attrs["class"], want)
		}
	}
}

func TestDescribeStyleClassAndDividerClass(t *testing.T) {
	v := describeTree(Divider("", WithDividerStyle(NewStyle().Classed("mine"))))
	if v.attrs["class"] != "mine wui-divider" {
		t.Errorf("divider class = %q", v.attrs["class"])
	}
	if v := describeTree(Text("x")); len(v.attrs) != 0 {
		t.Errorf("unstyled text has attrs %v", v.attrs)
	}
}

func TestDescribeKeyedIsTransparent(t *testing.T) {
	plain := describeTree(Box(Row, Text("a", WithTextStyle(NewStyle().Grown(2)))))
	keyed := describeTree(Box(Row, Keyed("k1", Text("a", WithTextStyle(NewStyle().Grown(2))))))
	p, k := plain.kids[0], keyed.kids[0]
	if k.key != "keyed:k1" {
		t.Errorf("keyed child key = %q", k.key)
	}
	if p.tag != k.tag || !reflect.DeepEqual(p.attrs, k.attrs) || p.text != k.text {
		t.Errorf("Keyed changed the markup: %+v vs %+v", p, k)
	}
	spacer := describeTree(Box(Row, Keyed("s", Spacer(2))))
	if got := spacer.kids[0].attrs["style"]; got != spacerCSS(2, true) {
		t.Errorf("Keyed must pass the Row context through: spacer style %q", got)
	}
}

func TestDescribeResponsiveEmptyGapCancel(t *testing.T) {
	r := func() Element { return Responsive(At(0, Empty()), At(30, Text("wide"))) }
	col := describeTree(BoxStyled(Column, 2, Style{}, Text("a"), r())).kids[1]
	if _, ok := col.attrs[watchEmptyAttr]; !ok {
		t.Fatalf("wrapper in a gapped Column is not watched: %v", col.attrs)
	}
	inner := col.kids[0]
	if _, ok := inner.kids[1].attrs[emptyVariantAttr]; !ok {
		t.Errorf("the Empty variant is not marked: %v", inner.kids[1].attrs)
	}
	if _, ok := inner.kids[2].attrs[emptyVariantAttr]; ok {
		t.Errorf("the non-empty variant is marked as empty")
	}
	if css := inner.kids[0].text; !strings.Contains(css, "[data-wui-empty]{margin-bottom:-2em;margin-bottom:-2lh;}") {
		t.Errorf("missing the gap-cancel rule:\n%s", css)
	}

	for name, el := range map[string]Element{
		"row":           BoxStyled(Row, 2, Style{}, Text("a"), r()),
		"no gap":        BoxStyled(Column, 0, Style{}, Text("a"), r()),
		"no empty":      BoxStyled(Column, 2, Style{}, Text("a"), Responsive(At(0, Text("n")), At(30, Text("w")))),
		"outside a Box": Card("c", r()),
	} {
		var wrapper *vnode
		v := describeTree(el)
		for _, k := range append([]*vnode{v}, v.kids...) {
			if k.key == "responsive" {
				wrapper = k
			}
		}
		if wrapper == nil {
			t.Fatalf("%s: no responsive wrapper found", name)
		}
		if _, ok := wrapper.attrs[watchEmptyAttr]; ok {
			t.Errorf("%s: wrapper is watched but has no Column gap to cancel", name)
		}
	}
}
