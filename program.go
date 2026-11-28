package wui

// Model is the user-implemented Elm Architecture model.
type Model interface {
	Init() Cmd
	Update(Msg) (Model, Cmd)
	View() Element
}

// Pather is an optional interface a Model can implement to expose its
// current logical location as a path such as "/" or "/settings".
//
// When the TUI runs with WithWebServer, the status bar link points at
// the equivalent web location ("http://host/#/settings"). In the
// browser, the path is mirrored into location.hash after every update,
// and a NavigateMsg is dispatched on initial load and whenever the
// hash changes (e.g. back/forward navigation), so both platforms stay
// addressable at the same locations.
type Pather interface {
	Path() string
}

type config struct {
	serveEnabled bool
	serveAddr    string
	webDir       string
	noBaseCSS    bool
	stylesheets  []string
	theme        Theme
	keyMap       KeyMap
	status       StatusFunc
	noStatusBar  bool
	title        string
	noAltScreen  bool
	noMouse      bool
}

// Option configures a Program at construction time.
type Option func(*config)

// WithWebServer serves dir — a WASM build of the same app (index.html,
// main.wasm, wasm_exec.js) — over HTTP for as long as the TUI runs,
// and displays a status bar at the bottom of the TUI linking to the
// equivalent web page.
//
// addr is the listen address, e.g. ":8765" (all interfaces) or
// "127.0.0.1:8765". Pass "" to bind the loopback interface only, on
// the first free port in 8765–8864 (falling back to an OS-assigned
// port if the whole range is busy).
//
// It has no effect in WASM builds, so it is safe to pass
// unconditionally from shared code.
func WithWebServer(addr, dir string) Option {
	return func(c *config) {
		c.serveEnabled = true
		c.serveAddr = addr
		c.webDir = dir
	}
}

// WithoutBaseCSS disables injection of wui's default terminal-like
// stylesheet in WASM builds. Use it when the host page provides its
// own styling. It has no effect in TUI builds.
func WithoutBaseCSS() Option {
	return func(c *config) { c.noBaseCSS = true }
}

// WithStylesheet adds CSS to the page in WASM builds, after wui's base
// stylesheet so its rules win at equal specificity. Use it to override
// the --wui-* theme variables or to style elements tagged with
// Style.Class. It works with WithoutBaseCSS too, and may be passed more
// than once; sheets are added in order. It has no effect in TUI builds.
func WithStylesheet(css string) Option {
	return func(c *config) { c.stylesheets = append(c.stylesheets, css) }
}

// Theme selects the base stylesheet's color palette in WASM builds.
type Theme int

const (
	// ThemeDark is the default: light text on a dark background, like
	// a terminal.
	ThemeDark Theme = iota
	// ThemeLight is dark text on a light background, with the ANSI
	// palette remapped to colors that stay readable on it.
	ThemeLight
	// ThemeAuto follows the browser's prefers-color-scheme setting,
	// switching live when the system appearance changes.
	ThemeAuto
)

// String returns the theme's name as used in the data-wui-theme
// attribute: "dark", "light" or "auto".
func (t Theme) String() string {
	switch t {
	case ThemeLight:
		return "light"
	case ThemeAuto:
		return "auto"
	}
	return "dark"
}

// WithTheme picks the base stylesheet's palette in WASM builds. Apps
// that choose ANSI colors with a dark terminal in mind should check
// them under ThemeLight and ThemeAuto. Hosts can also set the
// data-wui-theme attribute on <html> themselves. It has no effect in
// TUI builds or with WithoutBaseCSS.
func WithTheme(t Theme) Option {
	return func(c *config) { c.theme = t }
}

// WithKeyMap registers the app's key map with the runtime. wui does not
// dispatch it for you — Update stays the single place where state
// changes — but registering it means the status bar shows the shortcuts
// automatically, and Program.KeyMap can be consulted when building a
// help view.
func WithKeyMap(km KeyMap) Option {
	return func(c *config) { c.keyMap = km }
}

// WithStatus supplies the status line content, replacing wui's default
// (the web URL plus the key map's short help). It is called on every
// frame with the current model:
//
//	wui.WithStatus(func(m wui.Model) wui.Status {
//	    return wui.NewStatus().
//	        Left(m.(model).file).
//	        Right(fmt.Sprintf("%d items", len(m.(model).items)))
//	})
//
// Returning a Status with no items falls back to the default bar;
// return NewStatus().Hide() to suppress the bar for a frame.
//
// The bar renders in both TUI and WASM builds. In the browser it is a
// fixed strip at the bottom of the viewport.
func WithStatus(f StatusFunc) Option {
	return func(c *config) { c.status = f }
}

// WithoutStatusBar suppresses the status line on both platforms, even
// when WithWebServer or WithKeyMap would otherwise populate it.
func WithoutStatusBar() Option {
	return func(c *config) { c.noStatusBar = true }
}

// WithTitle sets the application title. In WASM builds it becomes
// document.title; in the TUI it sets the terminal window title.
func WithTitle(title string) Option {
	return func(c *config) { c.title = title }
}

// WithoutAltScreen runs the TUI inline in the terminal's normal buffer
// instead of the alternate screen, so the final frame stays in the
// scrollback after exit. It has no effect in WASM builds.
func WithoutAltScreen() Option {
	return func(c *config) { c.noAltScreen = true }
}

// WithoutMouse disables TUI mouse tracking, leaving click and scroll
// events to the terminal (so text selection works normally). It has no
// effect in WASM builds.
func WithoutMouse() Option {
	return func(c *config) { c.noMouse = true }
}

// Program is the wui runtime. Construct with NewProgram and call Run.
type Program struct {
	model Model
	cfg   config
	platformState
}

// NewProgram creates a Program for the given model.
func NewProgram(m Model, opts ...Option) *Program {
	var cfg config
	for _, opt := range opts {
		opt(&cfg)
	}
	return newProgram(m, cfg)
}

// Run starts the program loop, blocking until the program exits.
func (p *Program) Run() error {
	return p.run()
}

// KeyMap returns the key map registered with WithKeyMap, or the zero
// KeyMap when none was set.
func (p *Program) KeyMap() KeyMap { return p.cfg.keyMap }

// pathSuffix returns the model's current Path as a URL hash fragment
// ("#/settings"), or "" when the model is not a Pather or sits at the
// root. Both platforms use it to keep TUI and browser addressable at
// the same locations.
func (p *Program) pathSuffix() string {
	pather, ok := p.model.(Pather)
	if !ok {
		return ""
	}
	if path := pather.Path(); path != "" && path != "/" {
		return "#" + path
	}
	return ""
}
