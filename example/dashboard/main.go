// Command dashboard exercises the framework features that make wui
// pleasant to build with: declarative key bindings with generated help,
// a custom status line, platform-conditional content, and the layout
// and feedback elements (Divider, Spacer, Progress, Spinner, Select,
// TextArea).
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

// Bindings are declared once and drive three things: dispatch in
// Update, the help panel, and the status bar's shortcut hints.
var (
	keyRun   = wui.NewBinding("run", wui.Keys("r"), wui.Help("r", "run job"))
	keyReset = wui.NewBinding("reset", wui.Keys("x"), wui.Help("x", "reset"))
	keyHelp  = wui.NewBinding("help", wui.Keys("?"), wui.Help("?", "toggle help"))
	keyQuit  = wui.NewBinding("quit", wui.Keys("q", "ctrl+c"), wui.Help("q", "quit"))
)

type model struct {
	progress float64
	running  bool
	frame    int
	env      string
	notes    string
	showHelp bool
}

// keyMap rebuilds the map each frame so bindings reflect current state:
// "run" is unavailable while a job is in flight, and drops out of the
// help line automatically.
func (m model) keyMap() wui.KeyMap {
	return wui.NewKeyMap(
		keyRun.SetEnabled(!m.running),
		keyReset.SetEnabled(m.progress > 0 && !m.running),
		keyHelp,
		keyQuit,
	)
}

func (m model) Init() wui.Cmd { return nil }

type tickMsg struct{}
type startMsg struct{}
type resetMsg struct{}
type envMsg struct{ value string }
type notesMsg struct{ value string }
type toggleHelpMsg struct{}

func tick() wui.Cmd {
	return wui.Tick(100*time.Millisecond, func() wui.Msg { return tickMsg{} })
}

func (m model) Update(msg wui.Msg) (wui.Model, wui.Cmd) {
	switch v := msg.(type) {
	case wui.KeyMsg:
		// One lookup covers every shortcut; disabled bindings never
		// match, so no extra guards are needed here.
		name, ok := m.keyMap().Match(v)
		if !ok {
			return m, nil
		}
		switch name {
		case "run":
			return m.Update(startMsg{})
		case "reset":
			return m.Update(resetMsg{})
		case "help":
			m.showHelp = !m.showHelp
		case "quit":
			return m, wui.Quit()
		}

	case startMsg:
		if m.running {
			return m, nil
		}
		m.running = true
		m.progress = 0
		return m, tick()

	case tickMsg:
		if !m.running {
			return m, nil
		}
		m.frame++
		m.progress += 0.04
		if m.progress >= 1 {
			m.progress = 1
			m.running = false
			return m, nil
		}
		return m, tick()

	case resetMsg:
		m.progress = 0
		m.running = false

	case envMsg:
		m.env = v.value

	case notesMsg:
		m.notes = v.value

	case toggleHelpMsg:
		m.showHelp = !m.showHelp
	}
	return m, nil
}

func (m model) View() wui.Element {
	status := "idle"
	if m.running {
		status = "running"
	} else if m.progress >= 1 {
		status = "done"
	}

	return wui.BoxStyled(wui.Column, 1, wui.NewStyle().Pad(1, 2),
		// A Flex spacer pushes the status chip to the right edge.
		wui.BoxStyled(wui.Row, 0, wui.NewStyle().W(60),
			wui.Text("Deploy dashboard", wui.WithTextStyle(wui.NewStyle().SetBold(true))),
			wui.Flex(),
			wui.Text(status, wui.WithTextStyle(wui.NewStyle().SetFaint(true))),
		),
		wui.Divider("job", wui.WithDividerStyle(wui.NewStyle().W(60))),

		wui.BoxStyled(wui.Row, 2, wui.Style{},
			wui.Progress(m.progress, wui.WithProgressWidth(30), wui.WithProgressLabel()),
			// Only spin while there is something to wait for.
			wui.If(m.running, wui.Spinner(m.frame, wui.WithSpinnerLabel("deploying"))),
		),

		wui.BoxStyled(wui.Row, 1, wui.Style{},
			wui.Text("Environment:"),
			wui.Select("env",
				[]wui.SelectOption{
					wui.Opt("dev", "Development"),
					wui.Opt("stg", "Staging"),
					wui.Opt("prd", "Production"),
				},
				m.env,
				func(v string) wui.Msg { return envMsg{value: v} },
			),
		),

		wui.Card("Release notes",
			wui.TextArea("notes",
				wui.WithAreaValue(m.notes),
				wui.WithAreaPlaceholder("what changed?"),
				wui.WithAreaRows(3),
				wui.WithAreaOnChange(func(v string) wui.Msg { return notesMsg{value: v} }),
			),
		),

		wui.BoxStyled(wui.Row, 1, wui.Style{},
			wui.Button("Run", func() wui.Msg { return startMsg{} }, wui.WithID("run")),
			wui.Button("Reset", func() wui.Msg { return resetMsg{} }, wui.WithID("reset")),
			wui.Button("Help", func() wui.Msg { return toggleHelpMsg{} }, wui.WithID("help")),
		),

		// The same instruction, worded for whichever platform is
		// actually running — the TUI has a focus ring, the browser has
		// clicks and native tab order.
		wui.OnPlatform(
			wui.Text("Tab moves focus • Enter activates • ←/→ changes the dropdown",
				wui.WithTextStyle(wui.NewStyle().SetFaint(true))),
			wui.Text("Click anything, or Tab through the page",
				wui.WithTextStyle(wui.NewStyle().SetFaint(true))),
		),

		// Help is generated from the key map, so it can never drift
		// from what the bindings actually do — including the bindings
		// currently disabled, which drop out on their own.
		wui.If(m.showHelp,
			wui.Card("Shortcuts "+wui.PlatformText("(terminal)", "(browser)"),
				m.keyMap().HelpView(wui.Row))),
	)
}

func main() {
	serve := wui.ServeFlag("serve", "also serve the web build; picks a free port, or bind explicitly with -serve=:8765")
	flag.Parse()

	m := model{env: "dev"}

	opts := []wui.Option{
		wui.WithTitle("wui dashboard"),
		// Registering the key map means the status bar shows the
		// shortcuts without any further wiring.
		wui.WithKeyMap(m.keyMap()),
		wui.WithStatus(func(cur wui.Model) wui.Status {
			d := cur.(model)
			s := wui.NewStatus().Left("env:" + d.env)
			if d.running {
				s = s.Left(fmt.Sprintf("%.0f%%", d.progress*100))
			}
			return s.Right(d.keyMap().ShortHelp())
		}),
	}
	if serve.Enabled {
		opts = append(opts, wui.WithWebServer(serve.Addr, "example/dashboard/web"))
	}

	if err := wui.NewProgram(m, opts...).Run(); err != nil {
		panic(err)
	}
}
