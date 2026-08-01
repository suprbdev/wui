// Command layout demonstrates the layout helpers: an AppShell frame
// with a collapsing Sidebar, a Split pair of panels, and a Centered
// login screen — switchable at runtime to compare them. Resize the
// terminal or browser window to watch the sidebar collapse.
//
// Run with -serve (TUI build) to also serve the web build and get a
// status bar linking to it.
package main

import (
	"flag"

	"github.com/suprbdev/wui"
)

var (
	keyNext = wui.NewBinding("next", wui.Keys("l"), wui.Help("l", "next layout"))
	keyQuit = wui.NewBinding("quit", wui.Keys("q", "ctrl+c"), wui.Help("q", "quit"))
)

var layouts = []string{"sidebar", "split", "centered"}

type model struct {
	layout int
	user   string
}

type nextLayoutMsg struct{}
type loginMsg struct{ user string }

func (m model) keyMap() wui.KeyMap {
	return wui.NewKeyMap(keyNext, keyQuit)
}

func (m model) Init() wui.Cmd { return nil }

func (m model) Update(msg wui.Msg) (wui.Model, wui.Cmd) {
	switch v := msg.(type) {
	case wui.KeyMsg:
		name, ok := m.keyMap().Match(v)
		if !ok {
			return m, nil
		}
		switch name {
		case "next":
			m.layout = (m.layout + 1) % len(layouts)
		case "quit":
			return m, wui.Quit()
		}

	case nextLayoutMsg:
		m.layout = (m.layout + 1) % len(layouts)

	case loginMsg:
		m.user = v.user
		m.layout = 0
	}
	return m, nil
}

func (m model) View() wui.Element {
	if layouts[m.layout] == "centered" {
		return m.loginView()
	}

	header := wui.BoxStyled(wui.Row, 0, wui.NewStyle().W(wui.Fill).Pad(0, 1),
		wui.Text("wui layouts", wui.WithTextStyle(wui.NewStyle().SetBold(true))),
		wui.Flex(),
		wui.Button("Next layout", func() wui.Msg { return nextLayoutMsg{} }),
	)
	footer := wui.Text("layout: "+layouts[m.layout],
		wui.WithTextStyle(wui.NewStyle().SetFaint(true).Pad(0, 1)))

	var body wui.Element
	if layouts[m.layout] == "split" {
		body = wui.Split(
			wui.Card("Left pane", wui.Text("Each pane takes an equal share\nof the width.")),
			wui.Card("Right pane", wui.Text("Compose Grow directly for\nunequal shares.")),
		)
	} else {
		body = wui.Sidebar(
			wui.Card("Nav", wui.List(false,
				wui.Text("overview"),
				wui.Text("deploys"),
				wui.Text("settings"),
			)),
			wui.Card("Main", wui.Group(
				wui.Text("Signed in as: "+orGuest(m.user)),
				wui.Text(""),
				wui.Text("The sidebar is 24 cells wide; this pane grows to"),
				wui.Text("take the rest. Narrow the window under ~66 cells"),
				wui.Text("and the panes collapse into a vertical stack."),
			)),
		)
	}

	return wui.AppShell(header, body, footer)
}

func (m model) loginView() wui.Element {
	return wui.Centered(
		wui.Card("Sign in",
			wui.Form(func(values map[string]string) wui.Msg {
				return loginMsg{user: values["user"]}
			},
				wui.Input("user", wui.WithPlaceholder("username"), wui.WithValue(m.user)),
				wui.Input("pass", wui.WithPassword()),
				wui.Button("Sign in", nil),
			),
		),
	)
}

func orGuest(user string) string {
	if user == "" {
		return "guest"
	}
	return user
}

func main() {
	serve := wui.ServeFlag("serve", "also serve the web build; picks a free port, or bind explicitly with -serve=:8765")
	flag.Parse()

	m := model{}
	opts := []wui.Option{
		wui.WithTitle("wui layouts"),
		wui.WithKeyMap(m.keyMap()),
	}
	if serve.Enabled {
		opts = append(opts, wui.WithWebServer(serve.Addr, "example/layout/web"))
	}

	if err := wui.NewProgram(m, opts...).Run(); err != nil {
		panic(err)
	}
}
