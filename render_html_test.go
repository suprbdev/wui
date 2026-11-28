package wui

import (
	"strings"
	"testing"
)

func TestRenderHTMLElements(t *testing.T) {
	nop := func() Msg { return nil }
	tests := []struct {
		name string
		el   Element
		want string
	}{
		{"text escaped", Text(`a < b & "c"`), `<span>a &lt; b &amp; &#34;c&#34;</span>`},
		{"styled text", Text("hi", WithTextStyle(NewStyle().SetBold(true).Classed("x"))),
			`<span class="x" style="font-weight:bold;">hi</span>`},
		{"button", Button("Go", nop), `<button id="btn:Go" type="button">Go</button>`},
		{"submit button", Button("Send", nil, Disabled()), `<button disabled id="btn:Send" type="submit">Send</button>`},
		{"input value", Input("q", WithValue(`say "hi"`), WithPlaceholder("Search")),
			`<input id="q" placeholder="Search" type="text" value="say &#34;hi&#34;">`},
		{"empty input value omitted", Input("q"), `<input id="q" type="text">`},
		{"textarea value as text", TextArea("t", WithAreaValue("a<b"), WithAreaRows(2)),
			`<textarea id="t" rows="2">a&lt;b</textarea>`},
		{"checkbox checked", Checkbox("c", "Done", true, nil),
			`<label class="wui-checkbox"><input checked id="c" type="checkbox"><span class="wui-checkbox-mark"></span><span> Done</span></label>`},
		{"select marks the selected option", Select("s", Options("a", "b"), "b", nil),
			`<select id="s"><option value="a">a</option><option selected value="b">b</option></select>`},
		{"empty placeholder", Box(Column, Empty()),
			`<div style="display:flex;flex-direction:column;align-items:flex-start;"><!----></div>`},
		{"divider", Divider(""), `<hr class="wui-divider">`},
		{"link", Link("Docs", "https://x.test/?a=1&b=2"),
			`<a href="https://x.test/?a=1&amp;b=2" id="link:https://x.test/?a=1&amp;b=2">Docs</a>`},
		{"table", Table([]string{"A"}, [][]string{{"1"}}),
			`<table><thead><tr><th>A</th></tr></thead><tbody><tr><td>1</td></tr></tbody></table>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := RenderHTML(tt.el); got != tt.want {
				t.Errorf("RenderHTML =\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestRenderHTMLResponsiveStyleIsRaw(t *testing.T) {
	got := RenderHTML(Responsive(At(0, Text("a")), At(40, Text("b"))))
	if !strings.Contains(got, "<style>.wui-bp-0-0{display:none;}@container (not (width >= 40ch))") {
		t.Errorf("container-query CSS must not be entity-escaped:\n%s", got)
	}
}

func TestRenderHTMLDeterministic(t *testing.T) {
	el := Text("x", WithTextStyle(NewStyle().Fg("1").Bg("2").W(10).Classed("a", "b")))
	first := RenderHTML(el)
	for i := 0; i < 20; i++ {
		if got := RenderHTML(el); got != first {
			t.Fatalf("output changed between calls:\n%s\n%s", first, got)
		}
	}
}

func TestRenderHTMLPage(t *testing.T) {
	got := RenderHTMLPage("Report <1>", Text("body"))
	for _, want := range []string{
		"<!DOCTYPE html>",
		`<html data-wui-theme="dark">`,
		"<title>Report &lt;1&gt;</title>",
		`<style id="wui-base-css">`,
		`<div id="wui-root"><span>body</span></div>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("page missing %q", want)
		}
	}
}
