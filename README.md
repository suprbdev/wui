# wui

A Go UI framework that renders the same component tree as a **terminal UI** (TUI) or as **semantic HTML** in the browser via WebAssembly. One codebase, two build targets, zero canvas.

```
make run-counter      # run counter example in terminal
make serve-counter    # build + serve counter in browser (auto-picks a free port)
make tui-counter      # run counter in terminal AND serve it in the browser
```

---

## How it works

wui follows the [Elm Architecture](https://guide.elm-lang.org/architecture/): your application defines a **Model** (state), an **Update** function (events → new state), and a **View** function (state → element tree). wui drives the loop on the appropriate platform.

```
          ┌──────────────────────────────────────────────────────────┐
          │  Your application (shared)                               │
          │                                                          │
          │   Model ──Update(Msg)──► (Model, Cmd) ──► View() ──►    │
          │                                              Element     │
          └──────────────────────┬───────────────────────┬──────────┘
                                 │                       │
                    ┌────────────▼──────┐   ┌────────────▼──────────┐
                    │   TUI Renderer    │   │   HTML Renderer        │
                    │  (bubbletea +     │   │  (syscall/js DOM)      │
                    │   lipgloss)       │   │                        │
                    │                  │   │  <button>, <input>,    │
                    │  [ Increment ]   │   │  <form>, <table>, <a>  │
                    └───────────────────┘   └────────────────────────┘
```

The HTML renderer maps every element to the correct semantic HTML tag — not canvas, not `<div>` soup. This means native browser behaviours work out of the box: tab focus, form submission, scroll, accessibility, link navigation.

By default the WASM build also injects a small terminal-look stylesheet (monospace type, dark background, `[ Button ]` chrome, `[x]` checkboxes, `- ` list markers, bordered tables, preserved whitespace so column-aligned text lines up like in a terminal) so the browser rendering visually matches the TUI. Disable it with `wui.WithoutBaseCSS()` if the host page brings its own styles.

The base stylesheet is themeable: every color, the font and the corner radius are CSS custom properties on `:root`, so a host page can restyle wui without dropping the defaults:

```css
:root {
  --wui-bg: #0b0e14;          /* page background */
  --wui-fg: #d8dee9;          /* text */
  --wui-muted: #7b8496;       /* placeholders, disabled controls, list markers */
  --wui-surface: #161b22;     /* input, table header and progress track fill */
  --wui-border: #30363d;      /* cards, inputs, tables, dividers */
  --wui-accent: #58a6ff;      /* focus rings, links, checked boxes, progress */
  --wui-font: "JetBrains Mono", monospace;
  --wui-radius: 0;            /* square corners */
  --wui-ansi-4: #4c8dff;      /* what Fg("4") resolves to */
}
```

A light palette ships too: `wui.WithTheme(wui.ThemeLight)` uses it always, and `wui.ThemeAuto` follows the browser's `prefers-color-scheme`, switching live with the system appearance. Dark stays the default. The theme is the `data-wui-theme` attribute on `<html>` (`dark`, `light` or `auto`), so a host page can also switch it.

ANSI color indices (`Fg("1")` … `Fg("15")`) resolve to `--wui-ansi-0` … `--wui-ansi-15`, tuned for each palette's background, so the same index stays readable in both renderers. Run `make serve-gallery` to see every element with the default theme.

### Element → HTML mapping

| wui element | HTML output | Native behaviour |
|---|---|---|
| `Text` | `<span>` | — |
| `Box(Row)` | `<div style="display:flex;flex-direction:row">` | — |
| `Box(Column)` | `<div style="display:flex;flex-direction:column">` | — |
| `Button` | `<button>` | focusable, keyboard-activatable |
| `Input` | `<input type="text/password">` | native caret, IME, autofill |
| `Checkbox` | `<label><input type="checkbox">` | focusable, Space toggles, label click |
| `Card` | `<fieldset><legend>` | — |
| `Form` | `<form>` | submit on Enter, `preventDefault` wired |
| `List(false)` | `<ul><li>…</li></ul>` | — |
| `List(true)` | `<ol><li>…</li></ul>` | — |
| `Scroll` | `<div style="overflow:auto">` | native scroll |
| `Link` | `<a href="…">` | right-click, open-in-new-tab, history |
| `Table` | `<table><thead><tbody>…` | — |
| `TextArea` | `<textarea>` | native caret, multi-line editing |
| `Select` | `<select><option>` | native dropdown, keyboard picking |
| `Progress` | `<progress>` | native semantics, screen-reader value |
| `Spinner` | `<span>` | — |
| `Divider` | `<hr>` / labelled `<div>` | — |
| `Spacer` / `Flex` | `<span style="flex:…">` | — |
| `Empty` | *(nothing)* | — |

---

## Installation

```bash
go get github.com/suprbdev/wui
```

Requires Go 1.24+. No CGO.

---

## Make targets

```
make help            # list all targets
make build           # build wui package (TUI)
make build-wasm      # build wui package (WASM)
make vet             # go vet both TUI and WASM targets
make test            # run tests
make e2e             # run browser tests of the WASM renderer (needs Chrome/Chromium)
make run-NAME        # run example NAME in terminal
make tui-NAME        # run example NAME in terminal + serve its web build (auto port)
make wasm-NAME       # build example NAME → example/NAME/web/
make serve-NAME      # build + serve example NAME in the browser (auto port)
make clean           # remove built WASM binaries
```

`NAME` is any of the examples: `counter`, `form`, `todo`, `timer`, `dashboard`, `layout`, `gallery` (every element, for comparing the two renderers). Both serving targets auto-pick the first free port in 8765–8864 (loopback only); pin one with `make serve-counter PORT=9000` (binds all interfaces).

---

## Quick start

```go
package main

import (
    "fmt"
    "github.com/suprbdev/wui"
)

// 1. Define your state.
type model struct{ count int }

// 2. Define your messages.
type incrementMsg struct{}

// 3. Implement wui.Model.
func (m model) Init() wui.Cmd { return nil }

func (m model) Update(msg wui.Msg) (wui.Model, wui.Cmd) {
    if _, ok := msg.(incrementMsg); ok {
        m.count++
    }
    return m, nil
}

func (m model) View() wui.Element {
    return wui.Box(wui.Column,
        wui.Text(fmt.Sprintf("Count: %d", m.count)),
        wui.Button("Increment", func() wui.Msg { return incrementMsg{} }),
    )
}

func main() {
    wui.NewProgram(model{}).Run()
}
```

**TUI** — `make run-counter`

**Browser** — `make serve-counter`, then open the printed URL

Renders as:
```html
<div style="display:flex;flex-direction:column;…">
  <span>Count: 0</span>
  <button>Increment</button>
</div>
```

---

## Core concepts

### Model

Your application state. Must be a value type (struct). `wui.Model` requires three methods:

```go
type Model interface {
    Init()           Cmd          // runs once on startup; return nil or a Cmd
    Update(Msg)      (Model, Cmd) // pure: old state + message → new state + optional Cmd
    View()           Element      // pure: state → element tree
}
```

`Init` and `Update` must be pure — no side effects. Side effects (HTTP calls, timers, file I/O) belong in a `Cmd`.

### Msg

Any Go value. Define your own types:

```go
type tickMsg time.Time
type loadedMsg struct{ data []Item }
type errMsg struct{ err error }
```

wui also emits built-in messages your `Update` can handle:

| Type | When |
|---|---|
| `wui.KeyMsg{Key, Rune}` | Key press on both platforms (key names: `"enter"`, `"ctrl+c"`, `"tab"`, `"backspace"`, `"up"`, `"down"`, etc.). In the browser, keys aimed at a focused input/textarea/select stay with that element and are not dispatched |
| `wui.ResizeMsg{Width, Height}` | Terminal or window resize |
| `wui.InputMsg{ID, Value}` | Input value changed with no `OnChange` callback set |
| `wui.ToggleMsg{ID, Checked}` | Checkbox toggled with no `OnToggle` callback set |
| `wui.SubmitMsg{FormValues}` | Form submitted with no `OnSubmit` callback set |
| `wui.ClickMsg{TargetID}` | Link clicked |
| `wui.NavigateMsg{Path}` | Browser URL hash names a path — initial load or back/forward (WASM only; see `wui.Pather`) |

### Cmd

A `func() Msg` run asynchronously. Use it for side effects:

```go
func fetchData() wui.Cmd {
    return func() wui.Msg {
        resp, err := http.Get("https://api.example.com/data")
        if err != nil {
            return errMsg{err}
        }
        // decode resp...
        return loadedMsg{data: items}
    }
}

func (m model) Init() wui.Cmd {
    return fetchData()
}
```

Return a `Cmd` from `Init` or `Update`. wui runs it in a goroutine and dispatches the resulting `Msg` back through `Update`.

---

## Elements

### Text

```go
wui.Text("Hello, world!")

// With style:
wui.Text("Warning", wui.WithTextStyle(wui.Style{FG: "#ff0000", Bold: true}))
```

Renders as `<span>` in HTML.

### Box

Flex container — `wui.Row` or `wui.Column`:

```go
wui.Box(wui.Row,
    wui.Text("Left"),
    wui.Text("Right"),
)

wui.Box(wui.Column,
    wui.Text("Top"),
    wui.Text("Bottom"),
)

// With gap and style:
wui.BoxStyled(wui.Column, 8, wui.Style{Border: true},
    wui.Text("Item 1"),
    wui.Text("Item 2"),
)
```

### Button

```go
wui.Button("Save", func() wui.Msg { return saveMsg{} })

// Disabled:
wui.Button("Save", nil, wui.Disabled())

// With style:
wui.Button("Delete", onDelete, wui.WithButtonStyle(wui.Style{FG: "#ff0000"}))

// With an explicit identity (needed when several buttons share a label,
// e.g. a per-row "✕" delete button):
wui.Button("✕", onDelete, wui.WithID("del-"+itemID))
```

**TUI**: rendered as `[ Label ]`, focusable via Tab, activated via Enter or Space.
**HTML**: `<button onclick=…>`.

A button's focus identity is its `WithID` value when set, else its label. Buttons that share a label *and* have no ID share TUI focus and a DOM id — give repeated buttons IDs.

### Input

Text inputs require a stable `id` string — wui uses it to maintain cursor/blink state in TUI and to identify the DOM element in HTML.

```go
wui.Input("username",
    wui.WithValue(m.username),
    wui.WithPlaceholder("Username"),
    wui.WithOnChange(func(val string) wui.Msg {
        return usernameChanged{val}
    }),
)

// Password field:
wui.Input("password",
    wui.WithPlaceholder("Password"),
    wui.WithPassword(),
    wui.WithOnSubmit(func(val string) wui.Msg {
        return loginMsg{password: val}
    }),
)
```

`OnChange` fires on every keystroke. `OnSubmit` fires on Enter, on both platforms.

Input values are **controlled with a twist**: in-progress typing is never clobbered by re-renders, but when your app changes `WithValue` programmatically (e.g. clearing a field after submit), the new value is applied. This works identically in TUI and HTML.

### Checkbox

```go
wui.Checkbox("done-42", "Buy milk", item.Done, func(checked bool) wui.Msg {
    return toggleMsg{id: 42, done: checked}
})

// Without a callback, toggling emits wui.ToggleMsg{ID, Checked}:
wui.Checkbox("opt-in", "Subscribe", m.optIn, nil)

// Disabled:
wui.Checkbox("locked", "Read-only", true, nil, wui.CheckboxDisabled())
```

**TUI**: rendered as `[x] Label` / `[ ] Label`, focusable via Tab, toggled via Enter or Space.
**HTML**: a real `<label><input type="checkbox">` — Space toggles, clicking the label toggles, screen readers announce it. The base CSS hides the native box and draws the same `[x]` mark as the TUI.

The `id` must be stable and unique per view (like `Input`).

### Card

A titled, bordered panel — the standard dashboard building block:

```go
wui.Card("Weather", body)

// With style (Border is implied; Padding, Margin, Width, BorderColor apply):
wui.Card("Weather", body, wui.WithCardStyle(wui.Style{Padding: [4]int{0, 1, 0, 1}}))
```

**TUI**: rounded border with the bold title embedded in the top border line:

```
╭ Weather ─────────╮
│ 21.3°C  clear    │
╰──────────────────╯
```

**HTML**: `<fieldset><legend>Weather</legend>…</fieldset>` — the semantic element for a titled group, styled by the base CSS to match.

### Form

Wraps inputs in a `<form>` (HTML) or a vertical container (TUI). The `OnSubmit` callback receives all input values by ID when the form is submitted.

```go
wui.Form(
    func(vals map[string]string) wui.Msg {
        return loginMsg{user: vals["user"], pass: vals["pass"]}
    },
    wui.Input("user", wui.WithPlaceholder("Username")),
    wui.Input("pass", wui.WithPlaceholder("Password"), wui.WithPassword()),
    wui.Button("Log in", nil), // nil OnClick inside a Form = submit button
)
```

Submission works the same on both platforms:
- A button with `nil` OnClick inside a Form acts as a **submit button** — like `<button type="submit">` in HTML; in TUI, Enter on the focused button submits the form.
- **Enter in an input** inside the form also submits it (unless the input has its own `OnSubmit`, which then takes precedence).

### List

```go
// Unordered:
wui.List(false,
    wui.Text("First item"),
    wui.Text("Second item"),
    wui.Button("Clickable item", onClick),
)

// Ordered:
wui.List(true,
    wui.Text("Step one"),
    wui.Text("Step two"),
)
```

Items can be any `Element`, not just text. Renders as `<ul>`/`<ol>` + `<li>` in HTML.

### ScrollArea

```go
wui.Scroll(
    wui.Box(wui.Column, items...),
    20, // max height in terminal rows, both platforms
)
```

**TUI**: `lipgloss.MaxHeight`. **HTML**: `overflow:auto; max-height:Nlh` (an `em` fallback covers browsers without `lh`).

### Link

```go
wui.Link("Docs", "https://pkg.go.dev/github.com/suprbdev/wui")
```

**HTML**: real `<a href="…">` — right-click works, opens in new tab, browser history, screen readers. **TUI**: underlined text, focusable via Tab.

### Table

```go
wui.Table(
    []string{"Name", "Version", "Status"},
    [][]string{
        {"bubbletea", "v1.3.10", "✓"},
        {"lipgloss",  "v1.1.0",  "✓"},
    },
)
```

**TUI**: lipgloss table with rounded borders. **HTML**: `<table><thead><tbody>`.

### TextArea

```go
wui.TextArea("notes",
    wui.WithAreaValue(m.notes),
    wui.WithAreaPlaceholder("what changed?"),
    wui.WithAreaRows(4),
    wui.WithAreaOnChange(func(v string) wui.Msg { return notesMsg{v} }),
)
```

Multi-line input. Enter inserts a newline rather than submitting (matching `<textarea>`), so a form containing one is submitted from its submit button. Like `Input`, in-progress typing survives re-renders and is only overwritten when the app changes the value itself.

### Select

```go
wui.Select("env",
    []wui.SelectOption{
        wui.Opt("dev", "Development"),
        wui.Opt("prd", "Production"),
    },
    m.env,
    func(v string) wui.Msg { return envMsg{v} },
)
```

**HTML**: a native `<select>`. **TUI**: a focusable `< Development >` field that cycles with ←/→ (or Space/Enter). `wui.Options("a", "b")` builds options whose labels are their values.

### Progress and Spinner

```go
wui.Progress(0.42, wui.WithProgressWidth(30), wui.WithProgressLabel())
wui.Spinner(m.frame, wui.WithSpinnerLabel("deploying"))
```

`Progress` clamps to 0–1. `Spinner` is deliberately stateless — the app owns the animation clock, so both renderers stay pure and the two platforms animate identically:

```go
case tickMsg:
    m.frame++
    return m, wui.Tick(100*time.Millisecond, func() wui.Msg { return tickMsg{} })
```

### Divider, Spacer, and Empty

```go
wui.Divider("Section")              // ── Section ──────  /  labelled <hr>
wui.Spacer(2)                       // 2 cells (Row) or 2 lines (Column)
wui.Flex()                          // stretches, pushing siblings apart
wui.Empty()                         // renders nothing
```

`Flex` is the idiom for pinning a child to the far end of a row:

```go
wui.BoxStyled(wui.Row, 0, wui.NewStyle().W(60),
    wui.Text("Deploy dashboard"),
    wui.Flex(),
    wui.Text(status),   // hard right
)
```

### Conditionals and lists

Views stay single expressions instead of being assembled imperatively:

```go
wui.If(m.err != "", wui.Text(m.err))            // or Empty()
wui.IfElse(m.loading, spinner, results)
wui.When(m.open, func() wui.Element { … })      // build called only if true

wui.List(false, wui.Map(m.items, func(i int, s string) wui.Element {
    return wui.Text(s)
})...)
```

`Group`, `HStack`, `VStack`, and `Center` cover the common layout shorthands.

### Layouts

Ready-made application layouts, built entirely from `Box` plus the flex
hints below — there are no dedicated layout element types:

```go
wui.Fullscreen(children...)          // Column filling the terminal/viewport
wui.AppShell(header, body, footer)   // pinned header/footer, body takes the rest
wui.Centered(child)                  // centered both axes — login box, splash
wui.Sidebar(side, main)              // fixed side pane + growing main pane
wui.Split(a, b, ...)                 // equal side-by-side shares
wui.Grow(1, child)                   // child takes n shares of leftover space
```

`Sidebar` is responsive: when the viewport is too narrow for the main
pane's minimum width, the panes collapse into a vertical stack (CSS
`flex-wrap` in the browser; the TUI re-lays the row out as a column).
Tune it with `SidebarWidth(n)`, `SidebarMinMain(n)`, `SidebarGap(n)`,
and `SidebarRight()`.

The primitives underneath, usable on any element's `Style` / any `Box`:

- `wui.Fill` as a `Style` `Width`/`Height` fills the available space —
  the terminal (minus the status bar) or the browser viewport.
- `Style.Grow` gives a Box child a flex-grow share of leftover space
  along the Box's axis; `Style.MinWidth` floors its width.
- `BoxEl.Justify` distributes children along the main axis
  (`justify-content`); `BoxEl.Align` remains the cross axis.
- `BoxEl.Wrap` lets a Row collapse to a stack when its children don't
  fit.

---

## Keyboard shortcuts

Bindings are declared once and drive three things: dispatch in `Update`, generated help text, and the status bar's hints — so help can never drift from what the keys actually do.

```go
var (
    keyRun  = wui.NewBinding("run",  wui.Keys("r"),          wui.Help("r", "run job"))
    keyQuit = wui.NewBinding("quit", wui.Keys("q", "ctrl+c"), wui.Help("q", "quit"))
)

func (m model) keyMap() wui.KeyMap {
    return wui.NewKeyMap(
        // Disabled bindings match nothing and vanish from help.
        keyRun.SetEnabled(!m.running),
        keyQuit,
    )
}

func (m model) Update(msg wui.Msg) (wui.Model, wui.Cmd) {
    switch v := msg.(type) {
    case wui.KeyMsg:
        name, ok := m.keyMap().Match(v)
        if !ok {
            return m, nil
        }
        switch name {
        case "run":
            return m, startJob()
        case "quit":
            return m, wui.Quit()
        }
    }
    return m, nil
}
```

Help renders from the same map:

```go
m.keyMap().ShortHelp()          // "r run job • q quit"
m.keyMap().HelpView(wui.Column) // an Element, one row per binding
```

Register the map with `wui.WithKeyMap(km)` and the status bar shows the shortcuts automatically. wui never dispatches bindings for you — `Update` stays the single place state changes.

For table-driven dispatch, pair bindings with actions instead:

```go
handlers := []wui.Handler{
    wui.Bind(keyRun,  func() wui.Msg { return startMsg{} }),
    wui.Bind(keyQuit, func() wui.Msg { return wui.QuitMsg{} }),
}
if out, ok := wui.Dispatch(v, handlers...); ok {
    return m, wui.Send(out)
}
```

---

## Status line

Both platforms draw a one-line status strip: the bottom row in the TUI, a fixed bottom strip in the browser.

By default it shows the web URL (when `WithWebServer` is active) and the key map's short help. Supply your own with `WithStatus`:

```go
wui.NewProgram(m,
    wui.WithKeyMap(m.keyMap()),
    wui.WithStatus(func(cur wui.Model) wui.Status {
        d := cur.(model)
        return wui.NewStatus().
            Left("env:" + d.env).
            Right(d.keyMap().ShortHelp())
    }),
)
```

Left- and right-aligned segments are pushed apart; when the terminal is too narrow for both, the right side is dropped before the left is truncated. The web link is **prepended** to whatever you return, so adding your own segments never costs you the link to your own web build.

Return `wui.NewStatus().Hide()` to suppress the bar for a frame, or pass `wui.WithoutStatusBar()` to turn it off entirely.

---

## Platform-conditional content

Sometimes the same idea needs different wording — the TUI has a focus ring, the browser has clicks. `Current()`, `IsTUI()`, and `IsWeb()` are build-time constants, so branches cost nothing at runtime.

```go
// Different wording, same instruction:
wui.Text(wui.PlatformText("press q to quit", "close this tab to quit"))

// Different elements:
wui.OnPlatform(
    wui.Text("Tab moves focus • Enter activates"),
    wui.Text("Click anything, or Tab through the page"),
)

// Only on one platform:
wui.TUIOnly(wui.Text("Ctrl+C also works"))
wui.WebOnly(wui.Link("Docs", "/docs"))

// Any value, not just Elements:
width := wui.PlatformValue(80, 1200)
```

---

## Styling

`wui.Style` is a platform-agnostic style struct:

```go
type Style struct {
    FG, BG      Color    // hex "#ff0000", CSS color name "red", or ANSI index "9"
    Bold        bool
    Italic      bool
    Underline   bool
    Faint       bool
    Strike      bool
    Padding     [4]int   // top, right, bottom, left — cells
    Margin      [4]int   // top, right, bottom, left — cells
    Width       int      // 0 = auto — cells
    Height      int      // 0 = auto — cells
    Border      bool
    BorderColor Color
    Align       Align    // text alignment within Width
    Class       string   // CSS class names on the HTML node (WASM only)
}
```

Struct literals get verbose fast, so `Style` also composes. Every method returns a copy:

```go
wui.NewStyle().SetBold(true).Fg("6").Pad(1, 2)   // CSS-style shorthand
wui.NewStyle().W(40).Aligned(wui.AlignCenter)
wui.NewStyle().Bordered("#3a3d46")
```

`Pad` and `Mar` take 1–4 values with CSS semantics (all / vertical-horizontal / top-horizontal-bottom / top-right-bottom-left).

`Merge` layers a variant over a base — useful for theme-ish reuse:

```go
base   := wui.NewStyle().Pad(0, 1)
danger := base.Merge(wui.Style{FG: "9", Bold: true})
```

**Color values**:
- Hex strings (`"#ff0000"`) work on both platforms.
- Named CSS colors (`"red"`, `"cornflowerblue"`) work on both platforms.
- ANSI indices `"0"`–`"15"` resolve to the base stylesheet's `--wui-ansi-N` variables in HTML (classic hex when the base CSS is off), and are passed to lipgloss as-is for TUI.

**Browser-only styling**: `Class` tags an element's HTML node with CSS classes, and `wui.WithStylesheet` ships the rules for them from Go. The sheet is added after the base stylesheet, so it can also override the `--wui-*` theme variables. The TUI ignores both.

```go
wui.Text("3 failing", wui.WithTextStyle(wui.NewStyle().Fg("9").Classed("pulse")))

wui.NewProgram(m, wui.WithStylesheet(`
  :root { --wui-accent: #ff9e64; }
  .pulse { animation: pulse 1s ease-in-out infinite alternate; }
  @keyframes pulse { to { opacity: 0.4; } }
`))
```

**Units**: all sizing values (`Width`, `Height`, `Padding`, `Margin`, `Box` gap) are terminal cells. The HTML renderer translates them to the closest CSS analogues — `ch` horizontally and `lh` (line height, with an `em` fallback) vertically — so the same numbers produce visually similar layouts on both platforms.

---

## Keyboard navigation (TUI)

| Key | Action |
|---|---|
| `Tab` | Focus next focusable element |
| `Shift+Tab` | Focus previous focusable element |
| `Enter` / `Space` | Activate focused button, link, or checkbox; Enter submits a focused input (its `OnSubmit`, else the enclosing form) |
| `←` / `→` | Cycle a focused `Select` through its options (also `↑`/`↓`) |
| `Esc` | Blur the focused element; the key is also forwarded to `Update` |
| `Ctrl+C` | Quit (intercepted by wui, not forwarded to `Update`) |

A focused element only consumes the keys it actually uses (text editing for inputs, Enter/Space for buttons and checkboxes, arrows for selects); everything else falls through to `Update`, so app-level shortcuts keep working while something is focused. Esc always blurs first — an input can never trap the keyboard.

Mouse clicks are also wired in the TUI: clicking a button, link, checkbox, or input activates it and moves keyboard focus to it, like the browser.

Focusable elements are collected in tree order: text inputs, text areas, selects, checkboxes, buttons, and links. Button focus keys derive from `WithID` when set, else from the label — give repeated buttons IDs.

Your `Update` receives `wui.KeyMsg` for any key that isn't consumed by focus management or input editing — in the TUI and in the browser alike (WASM builds listen on `document` and skip keys aimed at an editable element; alt/meta chords and unmapped named keys stay with the browser, and space, backspace, `'`, `/`, and tab have their page defaults suppressed so they behave like the TUI). Use it for global shortcuts:

```go
case wui.KeyMsg:
    if v.Key == "q" {
        // return a Cmd that signals quit, or transition to a done state
    }
```

---

## Commands (async work)

```go
func (m model) Init() wui.Cmd {
    return wui.Tick(time.Second, func() wui.Msg { return tickMsg{} })
}

func (m model) Update(msg wui.Msg) (wui.Model, wui.Cmd) {
    switch msg.(type) {
    case tickMsg:
        m.elapsed++
        // Reschedule.
        return m, wui.Tick(time.Second, func() wui.Msg { return tickMsg{} })
    }
    return m, nil
}
```

Each `Cmd` runs in its own goroutine. The returned `Msg` is dispatched back through `Update` on the main loop.

| Helper | Purpose |
|---|---|
| `Tick(d, build)` | deliver a Msg once, after `d` elapses |
| `Every(d, build)` | same, but aligned to the wall clock so repeated ticks don't drift |
| `Batch(cmds…)` | run cmds concurrently; every resulting Msg is delivered |
| `Sequence(cmds…)` | run cmds in order, when a later one depends on an earlier |
| `Send(msg)` | wrap a value you already have as a Cmd |
| `Do(f)` | run `f` in the background (the plain-function form) |
| `Quit()` | end the program — restores the terminal properly, unlike `os.Exit` |

Use `Every` rather than `Tick` for anything displaying a real clock: `Tick` drifts by however long `Update` takes, `Every` re-aligns each period.

`Batch` and `Sequence` deliver their results as a `BatchMsg`, which the runtime unpacks and feeds through `Update` one Msg at a time — so `Update` never has to know a batch happened, and batches nest safely.

---

## Program options

| Option | Effect |
|---|---|
| `WithWebServer(addr, dir)` | Serve a WASM build of the same app while the TUI runs, and link to it from the status bar. No effect in WASM builds, so it is safe to pass unconditionally |
| `WithKeyMap(km)` | Register the app's key map so the status bar shows its shortcuts; also readable via `Program.KeyMap()` |
| `WithStatus(f)` | Supply the status line content (see [Status line](#status-line)) |
| `WithoutStatusBar()` | Suppress the status line on both platforms |
| `WithTitle(s)` | Set `document.title` (WASM) / the terminal window title (TUI) |
| `WithoutBaseCSS()` | Skip wui's default stylesheet in WASM builds |
| `WithTheme(t)` | Base stylesheet palette in WASM builds: `ThemeDark` (default), `ThemeLight`, `ThemeAuto` |
| `WithStylesheet(css)` | Add CSS after the base stylesheet in WASM builds (theme overrides, rules for `Style.Class`) |
| `WithoutAltScreen()` | Run the TUI inline so the final frame stays in scrollback after exit |
| `WithoutMouse()` | Disable TUI mouse tracking, leaving click and text selection to the terminal |

---

## Running TUI and web together

A TUI program can serve the WASM build of the same app over HTTP while it runs:

```go
wui.NewProgram(model{}, wui.WithWebServer(":8765", "example/counter/web")).Run()

// Or pass "" to pick a port automatically: binds loopback only, on the
// first free port in 8765-8864 (OS-assigned as a last resort).
wui.NewProgram(model{}, wui.WithWebServer("", "example/counter/web")).Run()
```

The examples expose this as a `-serve` flag via the `wui.ServeFlag` helper:

```bash
make tui-counter                        # builds the WASM bundle, then:
go run ./example/counter -serve         # auto-pick a free port (loopback only)
go run ./example/counter -serve=:8765   # explicit address
```

Note the `=` in the explicit form — because bare `-serve` is allowed, the flag package treats it as boolean-style, so `-serve :8765` would not parse. In your own main:

```go
serve := wui.ServeFlag("serve", "also serve the web build")
flag.Parse()
var opts []wui.Option
if serve.Enabled {
    opts = append(opts, wui.WithWebServer(serve.Addr, "path/to/web"))
}
```

While serving, the TUI always shows a **status bar** pinned to the bottom of the screen with the URL of the equivalent web page:

```
 web ⇒ http://localhost:8765/
```

`WithWebServer` is a no-op in WASM builds, so shared `main` code can pass it unconditionally.

### Equivalent paths (Pather)

If your model implements `wui.Pather`, both platforms agree on *where* in the app you are:

```go
func (m model) Path() string {
    if m.state == stateResult {
        return "/result"
    }
    return "/"
}
```

- **TUI**: the status bar link includes the path — `http://localhost:8765/#/result`.
- **Browser**: `location.hash` is kept in sync with `Path()` after every update, and a `wui.NavigateMsg{Path}` is dispatched on initial load and on hash changes (back/forward), so deep links and history work:

```go
case wui.NavigateMsg:
    if v.Path == "/result" && m.message != "" {
        m.state = stateResult
    } else {
        m.state = stateForm
    }
```

---

## WASM build

### Quick start

```bash
make serve-counter   # builds WASM + copies wasm_exec.js + serves on a free port
make serve-form
```

Or manually:

```bash
GOOS=js GOARCH=wasm go build -o web/main.wasm .
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" web/
```

### HTML harness

```html
<!DOCTYPE html>
<html>
<head><meta charset="utf-8"></head>
<body>
<script src="wasm_exec.js"></script>
<script>
  const go = new Go();
  WebAssembly.instantiateStreaming(fetch("main.wasm"), go.importObject)
    .then(r => go.run(r.instance));
</script>
</body>
</html>
```

wui mounts a `<div id="wui-root">` into `document.body` automatically.

### Serving

`make serve-counter` and `make serve-form` handle the WASM MIME type automatically. For production or custom setups, ensure the server sets `Content-Type: application/wasm` for `.wasm` files — most servers (Caddy, nginx, Go's `net/http`) do this by default. For ad-hoc local serving:

```bash
# npx serve web
# caddy file-server --root web
```

### Build constraints

All bubbletea/lipgloss/bubbles code is behind `//go:build !js`. All `syscall/js` DOM code is behind `//go:build js`. Standard Go build tags select the right renderer automatically — no manual configuration needed.

---

## Testing views

A View is a pure function of the model, so both renderings can be tested in plain `go test`, with no terminal or browser:

```go
func TestEmptyState(t *testing.T) {
    view := model{}.View()

    tui := wui.RenderTUISized(view, 60, 10)   // what the terminal shows
    if !strings.Contains(tui, "Nothing to do") { t.Fatal(tui) }

    html := wui.RenderHTML(view)               // what the browser build puts in #wui-root
    if !strings.Contains(html, `<input id="new-todo"`) { t.Fatal(html) }
}
```

`RenderHTML` produces the same semantic HTML the WASM renderer builds: tags, classes and inline styles, with current values reflected as attributes, and no event wiring. Attributes are sorted, so the output is stable enough for golden files. `RenderHTMLPage(title, el)` wraps it in a standalone document with the base stylesheet, for static exports such as an HTML report from a terminal tool.

The browser behaviour itself (events, focus, patching) is covered by the browser tests in `e2e/` (`make e2e`).

---

## Architecture

```
wui/
├── element.go        Element interface + all concrete types + constructors
├── style.go          Style struct (shared, no platform deps)
├── msg.go            Msg, Cmd, and built-in message types
├── program.go        Model interface + Program (NewProgram / Run)
├── program_tui.go    //go:build !js — bubbletea adapter + key routing
├── program_wasm.go   //go:build js  — DOM event loop + dispatch
├── render_tui.go     //go:build !js — element tree → lipgloss string
├── render_wasm.go    //go:build js  — element tree → DOM nodes
├── focus_tui.go      //go:build !js — Tab ring (index-based)
├── focus_wasm.go     //go:build js  — Tab ring (delegates to browser)
├── key.go            Binding / KeyMap / help generation (shared)
├── cmd.go            Cmd helpers: Batch, Sequence, Tick, Every, Quit
├── status.go         Status line model + shared line layout
├── platform.go       Platform detection + conditional helpers (shared)
├── platform_tui.go   //go:build !js — currentPlatform = PlatformTUI
└── platform_wasm.go  //go:build js  — currentPlatform = PlatformWeb
```

The `element.go`, `style.go`, `msg.go`, `program.go`, `key.go`, `cmd.go`, `status.go`, and `platform.go` files have **no build tags and no platform dependencies** — they are the shared contract between your app and both renderers.

### Re-render strategy

**TUI**: bubbletea calls `View()` on every state change and diffs the output string to minimise redraws.

**HTML**: every state change describes the new tree as lightweight virtual nodes and **patches** `#wui-root` in place. Children are matched by identity: controls with an ID (inputs, buttons, selects, checkboxes, text areas, links) find their old node wherever it moved, and other nodes reuse the next old sibling with the same tag. A node is replaced only when nothing matches, so a banner inserted above a form does not rebuild the inputs below it. Because the DOM nodes persist, browser-owned state survives updates without any bookkeeping: keyboard focus, caret and selection, scroll offsets, in-progress typing, and an open native dropdown. `Empty()` and false `If`/`When` branches render as invisible placeholders, so toggling one never shifts its siblings onto each other's nodes.

For lists whose rows have no ID'd controls, give each row a key with `wui.Keyed`. The renderer then moves existing rows and inserts only the new one, instead of re-patching every row from the insertion point down, and per-row browser state stays with its row:

```go
wui.List(false, wui.Map(m.todos, func(_ int, t Todo) wui.Element {
    return wui.Keyed(t.ID, row(t))
})...)
```

`Keyed` adds no markup or layout, and the TUI renders the child unchanged.

Event listeners are attached once per node and swap their handler on each patch, so a re-render allocates no new `js.Func`s for unchanged elements.

---

## Examples

Every example runs three ways:

```bash
make run-NAME     # terminal
make serve-NAME   # browser, auto-picked free port (printed on start)
make tui-NAME     # terminal + web server + status bar link
```

### Counter (`example/counter/`)

Minimal example: increment/decrement/reset buttons, styled title, row layout.

### Contact form (`example/form/`)

Two text inputs, validation, form submission via submit button or Enter, result view with a data table. Implements `wui.Pather` — the result screen lives at `#/result` in the browser and the TUI status bar links to it.

TUI interaction:
- `Tab` to cycle between Name input, Email input, Submit button
- `Enter` on the Submit button (or in an input) to submit
- `q` or Back button to return to the form

### Todo (`example/todo/`)

Add items via input + submit button (or Enter), remove items with per-item buttons, scrollable list, programmatic input clearing after submit.

### Dashboard (`example/dashboard/`)

Exercises the framework features rather than a domain: declarative key bindings with generated help (including bindings that disable themselves mid-run), a custom status line, platform-conditional wording, and the layout/feedback elements — `Divider`, `Flex`, `Progress`, `Spinner`, `Select`, `TextArea`.

### Timer (`example/timer/`)

A stopwatch: Cmd-driven self-rescheduling ticks, start/stop/reset, bordered display.

### Layout (`example/layout/`)

The layout helpers side by side, switchable at runtime: an `AppShell` frame with a collapsing `Sidebar`, a `Split` pair of panes, and a `Centered` login screen. Resize the terminal or browser window to watch the sidebar collapse.

### Gallery (`example/gallery/`)

Every built-in element with live state and the default styles, for comparing the terminal and browser renderings, or for checking a theme.

---

## Dependencies

| Package | Used by | Purpose |
|---|---|---|
| `github.com/charmbracelet/bubbletea` | TUI only | Event loop, alt-screen, key input |
| `github.com/charmbracelet/lipgloss` | TUI only | Layout, styling, borders, tables |
| `github.com/charmbracelet/bubbles` | TUI only | Text input widget (cursor, blink, echo modes) |
| `syscall/js` | WASM only | DOM manipulation (Go standard library) |

The WASM binary includes none of the charmbracelet packages. The TUI binary includes no `syscall/js` code. Both are enforced by `//go:build` constraints.

---

## Limitations (v1)

- **Responsive in a browser Row reserves its widest breakpoint** — the browser picks a variant with container queries, which need a box whose width does not depend on the variant shown, so inside a Row the wrapper takes up to its largest `MinWidth` (shrinking when the row is tight) whatever variant is visible, including an `Empty()` one. The TUI sizes it to the variant drawn. In a Column the two match, and an `Empty()` variant takes no space in either.
- **Button focus keys derive from labels by default** — two buttons with the same label and no `WithID` in one view share TUI focus; give repeated buttons IDs.
- **No theme system** — style is applied per-element inline (`Style.Merge` helps compose variants); in the browser the base stylesheet's `--wui-*` custom properties, `WithStylesheet` and `Style.Class` are the global styling hooks.
- **TextArea editing is basic in the TUI** — typing, Enter, and Backspace append and delete at the end of the buffer; there is no cursor movement within the text. The browser build uses a native `<textarea>` with full editing.
- **ANSI color fidelity** — ANSI indices 0–15 map to fixed hex values in HTML; exact colours depend on the terminal's colour scheme in TUI.

---

## License

MIT
