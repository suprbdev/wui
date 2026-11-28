// Package e2e drives the WASM renderer in a real headless browser.
//
// The tests build ./probe for GOOS=js GOARCH=wasm, serve it, and load
// it in Chrome or Chromium through the DevTools protocol. They skip when
// no browser is found unless WUI_E2E=1, which CI sets so a missing
// browser fails loudly instead of passing silently. Set WUI_CHROME to
// pick a browser binary explicitly.
package e2e

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
)

var (
	serverURL string
	chromeBin string

	// browser is the context of the one Chrome every test opens tabs in.
	browser context.Context
)

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	chromeBin = findChrome()
	if chromeBin == "" {
		if os.Getenv("WUI_E2E") == "1" {
			fmt.Fprintln(os.Stderr, "e2e: WUI_E2E=1 but no Chrome/Chromium found; set WUI_CHROME")
			return 1
		}
		fmt.Fprintln(os.Stderr, "e2e: no Chrome/Chromium found; skipping (set WUI_CHROME or WUI_E2E=1)")
		return 0
	}

	dir, err := os.MkdirTemp("", "wui-e2e-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	if err := buildProbe(dir); err != nil {
		fmt.Fprintln(os.Stderr, "e2e: build probe:", err)
		return 1
	}
	srv := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer srv.Close()
	serverURL = srv.URL + "/"

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(chromeBin),
		chromedp.NoSandbox,
	)
	actx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancelAlloc()
	bctx, cancelBrowser := chromedp.NewContext(actx)
	defer cancelBrowser()
	started := make(chan error, 1)
	go func() { started <- chromedp.Do(bctx) }()
	select {
	case err := <-started:
		if err != nil {
			fmt.Fprintln(os.Stderr, "e2e: start browser:", err)
			return 1
		}
	case <-time.After(3 * time.Minute):
		fmt.Fprintln(os.Stderr, "e2e: browser did not start within 3 minutes")
		return 1
	}
	browser = bctx
	return m.Run()
}

func findChrome() string {
	if p := os.Getenv("WUI_CHROME"); p != "" {
		return p
	}
	for _, name := range []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "chrome"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

const indexHTML = `<!DOCTYPE html>
<html><head><meta charset="utf-8"><title>wui e2e</title></head>
<body><div id="wui-root">Loading…</div><script src="wasm_exec.js"></script><script>
const go = new Go();
WebAssembly.instantiateStreaming(fetch("main.wasm"), go.importObject).then(r => go.run(r.instance));
</script></body></html>`

func buildProbe(dir string) error {
	cmd := exec.Command("go", "build", "-o", filepath.Join(dir, "main.wasm"), "./probe")
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v\n%s", err, out)
	}
	goroot, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		return err
	}
	root := strings.TrimSpace(string(goroot))
	var js []byte
	for _, rel := range []string{"lib/wasm/wasm_exec.js", "misc/wasm/wasm_exec.js"} {
		if js, err = os.ReadFile(filepath.Join(root, rel)); err == nil {
			break
		}
	}
	if err != nil {
		return fmt.Errorf("wasm_exec.js not found under %s", root)
	}
	if err := os.WriteFile(filepath.Join(dir, "wasm_exec.js"), js, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "index.html"), []byte(indexHTML), 0o644)
}

// page opens the probe in a new tab of the shared browser at the given
// viewport width and returns a context for running actions against it.
func page(t *testing.T, width int) context.Context {
	t.Helper()
	tab, cancelTab := chromedp.NewContext(browser)
	t.Cleanup(cancelTab)
	if err := chromedp.Do(tab); err != nil {
		t.Fatalf("open tab: %v", err)
	}
	ctx, cancelTimeout := context.WithTimeout(tab, 60*time.Second)
	t.Cleanup(cancelTimeout)
	if err := chromedp.Do(ctx,
		chromedp.EmulateViewport(int64(width), 900),
		chromedp.Navigate(serverURL),
	); err != nil {
		t.Fatalf("load probe: %v", err)
	}
	waitJS(t, ctx, `!!document.getElementById("btn:click")`)
	if err := chromedp.Do(ctx, chromedp.Evaluate[chromedp.Void](helpersJS)); err != nil {
		t.Fatalf("install helpers: %v", err)
	}
	return ctx
}

// waitJS polls until the JavaScript expression is true.
func waitJS(t *testing.T, ctx context.Context, expr string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if ok, err := chromedp.Run(ctx, chromedp.Evaluate[bool](expr)); err == nil && ok {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", expr)
}

// do runs a JavaScript statement for its side effects.
func do(t *testing.T, ctx context.Context, js string) {
	t.Helper()
	if err := chromedp.Do(ctx, chromedp.Evaluate[chromedp.Void](js)); err != nil {
		t.Fatalf("run %s: %v", js, err)
	}
}

// typeInto focuses the element with the given id and types s as real
// key events, so input listeners fire as they would for a user.
func typeInto(t *testing.T, ctx context.Context, id, s string) {
	t.Helper()
	do(t, ctx, fmt.Sprintf("document.getElementById(%q).focus()", id))
	if err := chromedp.Do(ctx, chromedp.KeyEvent(s)); err != nil {
		t.Fatalf("type %q: %v", s, err)
	}
}

// helpersJS installs lookups the tests share. byText finds the
// innermost element whose own text is exactly s.
const helpersJS = `
window.byText = (s) => [...document.querySelectorAll('#wui-root *')]
  .find(e => e.childElementCount === 0 && e.textContent === s);
window.visible = (s) => { const e = byText(s); return !!e && e.getClientRects().length > 0; };
window.css = (s, prop) => getComputedStyle(byText(s))[prop];
true`

func eval[T any](t *testing.T, ctx context.Context, js string) T {
	t.Helper()
	out, err := chromedp.Run(ctx, chromedp.Evaluate[T](js))
	if err != nil {
		t.Fatalf("eval %s: %v", js, err)
	}
	return out
}

// waitText polls until an element with exactly text s exists.
func waitText(t *testing.T, ctx context.Context, s string) {
	t.Helper()
	waitJS(t, ctx, fmt.Sprintf("!!byText(%q)", s))
}

func TestResponsiveShowsOneVariantPerWidth(t *testing.T) {
	cases := []struct {
		width           int
		shown, hidden   string
		rShown, rHidden string
	}{
		{1000, "resp-wide", "resp-narrow", "row-wide", "row-narrow"},
		{300, "resp-narrow", "resp-wide", "row-narrow", "row-wide"},
	}
	for _, c := range cases {
		t.Run(fmt.Sprint(c.width), func(t *testing.T) {
			ctx := page(t, c.width)
			for s, want := range map[string]bool{c.shown: true, c.hidden: false, c.rShown: true, c.rHidden: false} {
				if got := eval[bool](t, ctx, fmt.Sprintf("visible(%q)", s)); got != want {
					t.Errorf("width %d: %s visible = %v, want %v", c.width, s, got, want)
				}
			}
			if sw := eval[float64](t, ctx, "document.documentElement.scrollWidth"); sw > float64(c.width)+1 {
				t.Errorf("width %d: page overflows horizontally (scrollWidth %v)", c.width, sw)
			}
		})
	}
}

func TestStyleFieldsReachCSS(t *testing.T) {
	ctx := page(t, 1000)
	if got := eval[string](t, ctx, `css("style-strike", "textDecorationLine")`); !strings.Contains(got, "line-through") || !strings.Contains(got, "underline") {
		t.Errorf("strike+underline text-decoration = %q", got)
	}
	if got := eval[string](t, ctx, `css("style-right", "textAlign")`); got != "right" {
		t.Errorf("AlignEnd text-align = %q, want right", got)
	}
	if faint, plain := eval[string](t, ctx, `css("style-faint", "color")`), eval[string](t, ctx, `css("clicks=0", "color")`); faint == plain {
		t.Errorf("faint color %q equals plain color", faint)
	}
	if got := eval[string](t, ctx, `css("style-ansi", "color")`); got == "rgb(0, 0, 128)" {
		t.Errorf("Fg(\"4\") still resolves to the unreadable classic navy")
	}
	if got := eval[string](t, ctx,
		`getComputedStyle(document.querySelector('#wui-root progress')).getPropertyValue('--wui-progress-fill')`); !strings.Contains(got, "#00ff00") {
		t.Errorf("progress fill variable = %q, want the FG color", got)
	}
}

func TestStylesheetAndClassHooks(t *testing.T) {
	ctx := page(t, 1000)
	if got := eval[string](t, ctx, `css("style-class", "color")`); got != "rgb(1, 2, 3)" {
		t.Errorf("Style.Class rule from WithStylesheet not applied: color %q", got)
	}
	if got := eval[string](t, ctx, `getComputedStyle(document.documentElement).getPropertyValue("--wui-accent").trim()`); got != "rgb(4, 5, 6)" {
		t.Errorf("WithStylesheet did not override the base theme variable: %q", got)
	}
}

func TestThemeAttributeSwitchesPalette(t *testing.T) {
	ctx := page(t, 1000)
	if got := eval[string](t, ctx, `document.documentElement.dataset.wuiTheme`); got != "dark" {
		t.Fatalf("default data-wui-theme = %q, want dark", got)
	}
	dark := eval[string](t, ctx, `getComputedStyle(document.body).backgroundColor`)
	do(t, ctx, `document.documentElement.dataset.wuiTheme = "light"`)
	light := eval[string](t, ctx, `getComputedStyle(document.body).backgroundColor`)
	if dark == light {
		t.Fatalf("light theme left the background at %s", dark)
	}
	if got := eval[string](t, ctx, `css("style-ansi", "color")`); got != "rgb(11, 92, 213)" {
		t.Errorf("Fg(\"4\") under the light theme = %s, want the light palette's rgb(11, 92, 213)", got)
	}
}

func TestSpacerInRowAddsNoHeight(t *testing.T) {
	ctx := page(t, 1000)
	a := eval[float64](t, ctx, `byText("spacer-a").getBoundingClientRect().height`)
	row := eval[float64](t, ctx, `byText("spacer-a").parentElement.getBoundingClientRect().height`)
	if row > a+1 {
		t.Errorf("row with Spacer(3) is %vpx tall, its text %vpx", row, a)
	}
	gap := eval[float64](t, ctx, `byText("spacer-b").getBoundingClientRect().left - byText("spacer-a").getBoundingClientRect().right`)
	if gap <= 0 {
		t.Errorf("Spacer(3) adds no horizontal space (gap %v)", gap)
	}
}

func TestEventsDispatch(t *testing.T) {
	ctx := page(t, 1000)
	do(t, ctx, `document.getElementById("btn:click").click()`)
	waitText(t, ctx, "clicks=1")

	typeInto(t, ctx, "text", "hey")
	waitText(t, ctx, "text=hey")

	do(t, ctx, `const s = document.getElementById("env"); s.value = "prod"; s.dispatchEvent(new Event("change"))`)
	waitText(t, ctx, "env=prod")

	do(t, ctx, `document.querySelector("label.wui-checkbox").click()`)
	waitText(t, ctx, "checked=true")

	do(t, ctx, `document.getElementById("btn:submit").click()`)
	waitText(t, ctx, "submitted=form-env=b&form-name=ada&form-other=x")
	waitText(t, ctx, "submits=1 cancels=0")
}

func TestFormButtonsAndEnter(t *testing.T) {
	ctx := page(t, 1000)
	do(t, ctx, `document.getElementById("btn:cancel").click()`)
	waitText(t, ctx, "submits=0 cancels=1")

	typeInto(t, ctx, "form-name", "\r")
	waitText(t, ctx, "submits=1 cancels=1")

	do(t, ctx, `window.marker = 1; document.getElementById("btn:bare").click()`)
	typeInto(t, ctx, "bare-input", "\r")
	time.Sleep(200 * time.Millisecond)
	if !eval[bool](t, ctx, `window.marker === 1`) {
		t.Fatal("a Form without OnSubmit reloaded the page")
	}
}

func TestRenderPreservesBrowserState(t *testing.T) {
	ctx := page(t, 1000)
	eval[bool](t, ctx, `byText('scroll line 0').closest('[style*=overflow]').scrollTop = 120; document.querySelector('#area').scrollTop = 60; true`)

	typeInto(t, ctx, "text", "abcdef")
	waitText(t, ctx, "text=abcdef")
	if got := eval[float64](t, ctx, `byText('scroll line 0').closest('[style*=overflow]').scrollTop`); got != 120 {
		t.Errorf("scroll area scrollTop after re-render = %v, want 120", got)
	}
	if got := eval[float64](t, ctx, `document.querySelector('#area').scrollTop`); got != 60 {
		t.Errorf("textarea scrollTop after re-render = %v, want 60", got)
	}

	eval[bool](t, ctx, `const a = document.querySelector('#area'); a.focus(); a.setSelectionRange(4, 4); true`)
	if err := chromedp.Do(ctx, chromedp.KeyEvent("Q")); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if got := eval[string](t, ctx, `document.querySelector('#area').value.slice(0, 6)`); got != "areaQ " {
		t.Errorf("textarea starts %q, want %q", got, "areaQ ")
	}
	if got := eval[float64](t, ctx, `document.querySelector('#area').selectionStart`); got != 5 {
		t.Errorf("caret at %v after typing, want 5", got)
	}
	if got := eval[string](t, ctx, `document.activeElement.id`); got != "area" {
		t.Errorf("focus moved to %q, want area", got)
	}
}

func TestRenderPatchesInsteadOfReplacing(t *testing.T) {
	ctx := page(t, 1000)
	do(t, ctx, `window.btn = document.getElementById("btn:click"); window.lbl = byText("clicks=0"); window.lbl.wuiMark = 1`)
	typeInto(t, ctx, "uncontrolled", "kept")
	do(t, ctx, `document.getElementById("btn:click").click()`)
	waitText(t, ctx, "clicks=1")
	waitText(t, ctx, "odd-clicks")

	if !eval[bool](t, ctx, `document.getElementById("btn:click") === window.btn`) {
		t.Error("button DOM node was recreated by a re-render")
	}
	if !eval[bool](t, ctx, `byText("clicks=1").wuiMark === 1`) {
		t.Error("text node was recreated instead of having its text patched")
	}
	if got := eval[string](t, ctx, `document.getElementById("uncontrolled").value`); got != "kept" {
		t.Errorf("input after a toggled If lost its typed value: %q", got)
	}
	do(t, ctx, `document.getElementById("btn:click").click()`)
	waitText(t, ctx, "clicks=2")
	if eval[bool](t, ctx, `!!byText("odd-clicks")`) {
		t.Error("If(false) still renders its element")
	}
	if got := eval[string](t, ctx, `document.getElementById("uncontrolled").value`); got != "kept" {
		t.Errorf("input lost its typed value when the If above it turned off: %q", got)
	}
}

func TestInsertedSiblingsKeepStatefulNodes(t *testing.T) {
	ctx := page(t, 1000)
	if eval[bool](t, ctx, `document.getElementById("wui-root").textContent.includes("Loading…")`) {
		t.Error("host placeholder inside #wui-root survived the first render")
	}
	for _, id := range []string{"after-banner", "boxed-input", "in-card"} {
		typeInto(t, ctx, id, "typed-"+id)
	}
	do(t, ctx, `document.getElementById("btn:click").click()`)
	waitText(t, ctx, "banner-shown")
	for _, id := range []string{"after-banner", "boxed-input", "in-card"} {
		if got := eval[string](t, ctx, fmt.Sprintf("document.getElementById(%q).value", id)); got != "typed-"+id {
			t.Errorf("%s lost its typed value when a sibling was inserted before it: %q", id, got)
		}
	}
}

func TestKeyedRowsMoveInsteadOfRepatching(t *testing.T) {
	ctx := page(t, 1000)
	do(t, ctx, `byText("row-r1").wuiMark = "r1"; byText("row-r2").wuiMark = "r2"`)
	do(t, ctx, `document.getElementById("btn:prepend").click()`)
	waitText(t, ctx, "row-r3")
	for _, r := range []string{"r1", "r2"} {
		if got := eval[string](t, ctx, fmt.Sprintf(`String(byText("row-%s").wuiMark)`, r)); got != r {
			t.Errorf("row %s was re-patched from another row's node (mark %q)", r, got)
		}
	}
	order := eval[string](t, ctx, `[...byText("row-r3").closest("ul").children].map(li => li.textContent).join(",")`)
	if order != "row-r3,row-r2,row-r1" {
		t.Errorf("row order = %q", order)
	}
}

func TestColumnGapIsOneLineAndSkipsEmpty(t *testing.T) {
	ctx := page(t, 1000)
	line := eval[float64](t, ctx, `byText("gap-a").getBoundingClientRect().height`)
	space := func(a, b string) float64 {
		return eval[float64](t, ctx, fmt.Sprintf(
			`byText(%q).getBoundingClientRect().top - byText(%q).getBoundingClientRect().bottom`, b, a))
	}
	plain, withEmpty := space("gap-a", "gap-b"), space("gap-c", "gap-d")
	if diff := plain - line; diff < -1 || diff > 1 {
		t.Errorf("Gap:1 column leaves %.1fpx between lines %.1fpx tall, want one line", plain, line)
	}
	if diff := withEmpty - plain; diff < -0.5 || diff > 0.5 {
		t.Errorf("a hidden When adds space: %.1fpx with it, %.1fpx without", withEmpty, plain)
	}
}

func TestResponsiveEmptyPickTakesNoSlot(t *testing.T) {
	ctx := page(t, 1000)
	vgap := func(a, b string) float64 {
		return eval[float64](t, ctx, fmt.Sprintf(
			`byText(%q).getBoundingClientRect().top - byText(%q).getBoundingClientRect().bottom`, b, a))
	}
	near := func(got, want float64) bool { return got-want > -1 && got-want < 1 }
	line := vgap("gap-a", "gap-b")

	if !eval[bool](t, ctx, `visible("rg-wide")`) {
		t.Fatal("wide variant not shown at 1000px")
	}
	wideTop := eval[float64](t, ctx, `byText("rg-wide").parentElement.getBoundingClientRect().top`)
	aBottom := eval[float64](t, ctx, `byText("rg-a").getBoundingClientRect().bottom`)
	if got := wideTop - aBottom; !near(got, line) {
		t.Errorf("gap before the visible wide variant = %.1fpx, want one gap (%.1fpx)", got, line)
	}

	if err := chromedp.Do(ctx, chromedp.EmulateViewport(300, 900)); err != nil {
		t.Fatal(err)
	}
	waitJS(t, ctx, `!visible("rg-wide")`)
	time.Sleep(50 * time.Millisecond)
	if got := vgap("rg-a", "rg-b"); !near(got, line) {
		t.Errorf("Column: an empty Responsive pick leaves %.1fpx between its siblings, want one gap (%.1fpx)", got, line)
	}
}
