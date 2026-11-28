// Command gallery shows every built-in element with the default styles,
// side by side with its interactive state, so the terminal and browser
// renderings can be compared at a glance.
//
// Run with -serve (TUI build) to also serve the web build and get a
// status bar linking to it.
package main

import (
	"flag"
	"fmt"
	"time"

	"github.com/suprbdev/wui"
)

var keyQuit = wui.NewBinding("quit", wui.Keys("ctrl+c"), wui.Help("ctrl+c", "quit"))

type model struct {
	clicks   int
	name     string
	remember bool
	env      string
	notes    string
	frame    int
	progress float64
}

type clickMsg struct{}
type nameMsg string
type rememberMsg bool
type envMsg string
type notesMsg string
type tickMsg struct{}

func tick() wui.Cmd {
	return wui.Tick(120*time.Millisecond, func() wui.Msg { return tickMsg{} })
}

func (m model) Init() wui.Cmd { return tick() }

func (m model) Update(msg wui.Msg) (wui.Model, wui.Cmd) {
	switch v := msg.(type) {
	case wui.KeyMsg:
		if name, ok := wui.NewKeyMap(keyQuit).Match(v); ok && name == "quit" {
			return m, wui.Quit()
		}
	case clickMsg:
		m.clicks++
	case nameMsg:
		m.name = string(v)
	case rememberMsg:
		m.remember = bool(v)
	case envMsg:
		m.env = string(v)
	case notesMsg:
		m.notes = string(v)
	case tickMsg:
		m.frame++
		m.progress += 0.01
		if m.progress > 1 {
			m.progress = 0
		}
		return m, tick()
	}
	return m, nil
}

func section(title string, children ...wui.Element) wui.Element {
	return wui.Card(title, wui.BoxStyled(wui.Column, 1, wui.Style{}, children...),
		wui.WithCardStyle(wui.NewStyle().W(wui.Fill)))
}

func (m model) View() wui.Element {
	faint := wui.NewStyle().SetFaint(true)

	controls := section("Controls",
		wui.HStack(
			wui.Button("Click me", func() wui.Msg { return clickMsg{} }, wui.WithID("click")),
			wui.Button("Disabled", nil, wui.WithID("off"), wui.Disabled()),
			wui.Text(pluralClicks(m.clicks), wui.WithTextStyle(faint)),
		),
		wui.Input("name",
			wui.WithValue(m.name),
			wui.WithPlaceholder("Your name"),
			wui.WithOnChange(func(s string) wui.Msg { return nameMsg(s) }),
		),
		wui.Input("password", wui.WithValue("hunter2"), wui.WithPassword()),
		wui.Checkbox("remember", "Remember me", m.remember,
			func(b bool) wui.Msg { return rememberMsg(b) }),
		wui.Checkbox("locked", "Disabled checkbox", true, nil, wui.CheckboxDisabled()),
		wui.HStack(
			wui.Text("Environment:"),
			wui.Select("env",
				[]wui.SelectOption{wui.Opt("dev", "Development"), wui.Opt("stg", "Staging"), wui.Opt("prd", "Production")},
				m.env, func(v string) wui.Msg { return envMsg(v) }),
		),
		wui.TextArea("notes",
			wui.WithAreaValue(m.notes),
			wui.WithAreaPlaceholder("Release notes…"),
			wui.WithAreaRows(3),
			wui.WithAreaOnChange(func(s string) wui.Msg { return notesMsg(s) }),
		),
	)

	text := section("Text",
		wui.Text("Plain text"),
		wui.HStack(
			wui.Text("bold", wui.WithTextStyle(wui.NewStyle().SetBold(true))),
			wui.Text("italic", wui.WithTextStyle(wui.NewStyle().SetItalic(true))),
			wui.Text("underline", wui.WithTextStyle(wui.NewStyle().SetUnderline(true))),
			wui.Text("strike", wui.WithTextStyle(wui.NewStyle().SetStrike(true))),
			wui.Text("faint", wui.WithTextStyle(faint)),
		),
		wui.HStack(
			wui.Text("red", wui.WithTextStyle(wui.NewStyle().Fg("9"))),
			wui.Text("green", wui.WithTextStyle(wui.NewStyle().Fg("10"))),
			wui.Text("blue", wui.WithTextStyle(wui.NewStyle().Fg("12"))),
			wui.Text(" inverse ", wui.WithTextStyle(wui.NewStyle().Fg("0").Bg("7"))),
		),
		wui.Text("bordered", wui.WithTextStyle(wui.NewStyle().Bordered("4").Pad(0, 1))),
		wui.Link("A link to example.com", "https://example.com"),
	)

	collections := section("Collections",
		wui.Split(
			wui.List(false, wui.Text("unordered"), wui.Text("items")),
			wui.List(true, wui.Text("ordered"), wui.Text("items")),
		),
		wui.Table([]string{"Service", "Status", "Uptime"}, [][]string{
			{"api", "healthy", "99.98%"},
			{"worker", "degraded", "97.10%"},
			{"db", "healthy", "99.99%"},
		}),
		wui.Scroll(wui.Box(wui.Column, wui.Map(make([]struct{}, 12), func(i int, _ struct{}) wui.Element {
			return wui.Text(fmt.Sprintf("scrollable line %d", i+1))
		})...), 4),
	)

	feedback := section("Feedback",
		wui.Divider(""),
		wui.Divider("Labelled divider"),
		wui.Progress(m.progress, wui.WithProgressWidth(30), wui.WithProgressLabel()),
		wui.Progress(0.7, wui.WithProgressWidth(30),
			wui.WithProgressStyle(wui.NewStyle().Fg("10"))),
		wui.Spinner(m.frame, wui.WithSpinnerLabel("working")),
	)

	return wui.Constrain(100,
		wui.BoxStyled(wui.Column, 1, wui.NewStyle().W(wui.Fill),
			wui.Text("wui gallery", wui.WithTextStyle(wui.NewStyle().SetBold(true))),
			wui.Sidebar(controls, wui.BoxStyled(wui.Column, 1, wui.Style{}, text, collections, feedback),
				wui.SidebarWidth(44), wui.SidebarMinMain(40)),
		),
	)
}

func pluralClicks(n int) string {
	switch n {
	case 0:
		return "not clicked yet"
	case 1:
		return "clicked once"
	}
	return fmt.Sprintf("clicked %d times", n)
}

func main() {
	serve := wui.ServeFlag("serve", "also serve the web build; picks a free port, or bind explicitly with -serve=:8765")
	flag.Parse()

	opts := []wui.Option{
		wui.WithTitle("wui gallery"),
		wui.WithKeyMap(wui.NewKeyMap(keyQuit)),
	}
	if serve.Enabled {
		opts = append(opts, wui.WithWebServer(serve.Addr, "example/gallery/web"))
	}
	if err := wui.NewProgram(model{env: "dev"}, opts...).Run(); err != nil {
		panic(err)
	}
}
