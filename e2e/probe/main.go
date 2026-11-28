// Command probe is the WASM app the end-to-end tests drive. It renders
// one instance of each behaviour under test, labelled with distinctive
// text so the tests can locate elements without relying on structure.
package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/suprbdev/wui"
)

type model struct {
	clicks    int
	text      string
	area      string
	submitted string
	env       string
	checked   bool
	cancels   int
	submits   int
	rows      []string
}

type clickMsg struct{}
type textMsg string
type areaMsg string
type submitMsg map[string]string
type envMsg string
type checkMsg bool
type cancelMsg struct{}
type prependMsg struct{}

func (m model) Init() wui.Cmd { return nil }

func (m model) Update(msg wui.Msg) (wui.Model, wui.Cmd) {
	switch v := msg.(type) {
	case clickMsg:
		m.clicks++
	case textMsg:
		m.text = string(v)
	case areaMsg:
		m.area = string(v)
	case envMsg:
		m.env = string(v)
	case checkMsg:
		m.checked = bool(v)
	case cancelMsg:
		m.cancels++
	case prependMsg:
		m.rows = append([]string{fmt.Sprintf("r%d", len(m.rows)+1)}, m.rows...)
	case submitMsg:
		m.submits++
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, k+"="+v[k])
		}
		m.submitted = strings.Join(parts, "&")
	}
	return m, nil
}

func (m model) View() wui.Element {
	lines := make([]wui.Element, 40)
	for i := range lines {
		lines[i] = wui.Text(fmt.Sprintf("scroll line %d", i))
	}
	areaLines := make([]string, 40)
	for i := range areaLines {
		areaLines[i] = fmt.Sprintf("area line %d", i)
	}
	area := m.area
	if area == "" {
		area = strings.Join(areaLines, "\n")
	}

	var banner []wui.Element
	cardTitle := ""
	if m.clicks > 0 {
		banner = append(banner, wui.Text("banner-shown"))
		cardTitle = "Saving"
	}
	shifting := wui.Box(wui.Column, append(banner,
		wui.Input("after-banner"),
		wui.Box(wui.Row, wui.Input("boxed-input")),
		wui.Card(cardTitle, wui.Input("in-card")),
	)...)

	return wui.Box(wui.Column,
		shifting,
		wui.BoxStyled(wui.Column, 1, wui.Style{}, wui.Text("gap-a"), wui.Text("gap-b")),
		wui.BoxStyled(wui.Column, 1, wui.Style{},
			wui.Text("rg-a"), wui.Responsive(wui.At(0, wui.Empty()), wui.At(60, wui.Text("rg-wide"))), wui.Text("rg-b")),
		wui.BoxStyled(wui.Column, 1, wui.Style{},
			wui.Text("gap-c"), wui.When(false, func() wui.Element { return wui.Text("hidden") }), wui.Text("gap-d")),
		wui.Button("Prepend", func() wui.Msg { return prependMsg{} }, wui.WithID("prepend")),
		wui.List(false, wui.Map(m.rows, func(_ int, r string) wui.Element {
			return wui.Keyed(r, wui.Text("row-"+r))
		})...),
		wui.Responsive(wui.At(0, wui.Text("resp-narrow")), wui.At(60, wui.Text("resp-wide"))),
		wui.Box(wui.Row,
			wui.Text("[row]"),
			wui.Responsive(wui.At(0, wui.Text("row-narrow")), wui.At(30, wui.Text("row-wide"))),
		),
		wui.Text("style-faint", wui.WithTextStyle(wui.NewStyle().SetFaint(true))),
		wui.Text("style-strike", wui.WithTextStyle(wui.NewStyle().SetStrike(true).SetUnderline(true))),
		wui.Text("style-right", wui.WithTextStyle(wui.NewStyle().W(30).Aligned(wui.AlignEnd))),
		wui.Text("style-ansi", wui.WithTextStyle(wui.NewStyle().Fg("4"))),
		wui.Box(wui.Row, wui.Text("spacer-a"), wui.Spacer(3), wui.Text("spacer-b")),
		wui.Text("style-class", wui.WithTextStyle(wui.NewStyle().Classed("probe-class"))),
		wui.Progress(0.5, wui.WithProgressStyle(wui.NewStyle().Fg("#00ff00"))),

		wui.Button("Click", func() wui.Msg { return clickMsg{} }, wui.WithID("click")),
		wui.Text(fmt.Sprintf("clicks=%d", m.clicks)),
		wui.If(m.clicks%2 == 1, wui.Text("odd-clicks")),
		wui.Input("uncontrolled"),
		wui.Input("text", wui.WithValue(m.text), wui.WithOnChange(func(s string) wui.Msg { return textMsg(s) })),
		wui.Text("text="+m.text),
		wui.TextArea("area", wui.WithAreaValue(area), wui.WithAreaRows(3),
			wui.WithAreaOnChange(func(s string) wui.Msg { return areaMsg(s) })),
		wui.Scroll(wui.Box(wui.Column, lines...), 4),
		wui.Select("env", wui.Options("dev", "prod"), m.env, func(s string) wui.Msg { return envMsg(s) }),
		wui.Text("env="+m.env),
		wui.Checkbox("check", "Check me", m.checked, func(b bool) wui.Msg { return checkMsg(b) }),
		wui.Text(fmt.Sprintf("checked=%v", m.checked)),

		wui.Form(func(v map[string]string) wui.Msg { return submitMsg(v) },
			wui.Input("form-name", wui.WithValue("ada")),
			wui.Select("form-env", wui.Options("a", "b"), "b", nil),
			wui.Input("form-other", wui.WithValue("x")),
			wui.Button("Cancel", func() wui.Msg { return cancelMsg{} }, wui.WithID("cancel")),
			wui.Button("Submit", nil, wui.WithID("submit")),
		),
		wui.Text("submitted="+m.submitted),
		wui.Text(fmt.Sprintf("submits=%d cancels=%d", m.submits, m.cancels)),
		wui.Form(nil, wui.Input("bare-input"), wui.Button("Bare submit", nil, wui.WithID("bare"))),
	)
}

func main() {
	sheet := wui.WithStylesheet(`.probe-class { color: rgb(1, 2, 3); } :root { --wui-accent: rgb(4, 5, 6); }`)
	if err := wui.NewProgram(model{env: "dev", rows: []string{"r2", "r1"}}, sheet).Run(); err != nil {
		panic(err)
	}
}
