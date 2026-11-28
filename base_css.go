package wui

// baseCSS is the default stylesheet injected by WASM builds (disable
// with WithoutBaseCSS). It styles the semantic HTML output to visually
// match the TUI renderer: monospace type on a dark background, buttons
// drawn as "[ Label ]" that reverse-video on focus, "[x]" checkboxes,
// unordered lists with "- " markers, and rounded box-drawn borders.
//
// Every color, the font and the corner radius are CSS custom properties
// on :root, so a host page can re-theme wui by overriding the --wui-*
// variables in its own stylesheet without giving up the base styles.
// ANSI color indices in a Style resolve to the --wui-ansi-N variables,
// which keeps Fg("4") readable on the chosen background.
//
// The light palette applies when <html data-wui-theme> is "light", or
// "auto" with a light system color scheme; see WithTheme.
const baseCSS = baseDarkCSS +
	`:root[data-wui-theme="light"] {` + baseLightVars + "}\n" +
	`@media (prefers-color-scheme: light) { :root[data-wui-theme="auto"] {` + baseLightVars + "} }\n" +
	baseElementCSS

// baseDarkCSS defines the default (dark) theme variables.
const baseDarkCSS = `
:root {
  color-scheme: dark;
  --wui-bg: #14151a;
  --wui-fg: #e6e6e6;
  --wui-muted: #8b8fa0;
  --wui-surface: #1f2128;
  --wui-surface-hover: #282b34;
  --wui-border: #3a3d46;
  --wui-accent: #7aa2f7;
  --wui-accent-fg: #14151a;
  --wui-selection: #33467c;
  --wui-font: ui-monospace, SFMono-Regular, Menlo, Consolas, "Liberation Mono", monospace;
  --wui-font-size: 14px;
  --wui-line-height: 1.4;
  --wui-radius: 4px;
  --wui-ansi-0: #1d1f26;
  --wui-ansi-1: #e06c75;
  --wui-ansi-2: #98c379;
  --wui-ansi-3: #d7ba7d;
  --wui-ansi-4: #61afef;
  --wui-ansi-5: #c678dd;
  --wui-ansi-6: #56b6c2;
  --wui-ansi-7: #c8ccd4;
  --wui-ansi-8: #6b7080;
  --wui-ansi-9: #ff7b86;
  --wui-ansi-10: #b5e890;
  --wui-ansi-11: #f0d58c;
  --wui-ansi-12: #82c0ff;
  --wui-ansi-13: #dc98f0;
  --wui-ansi-14: #7fd6e0;
  --wui-ansi-15: #ffffff;
}
`

// baseLightVars are the light theme's values for the theme variables.
const baseLightVars = `
  color-scheme: light;
  --wui-bg: #fafaf7;
  --wui-fg: #1f2328;
  --wui-muted: #6e7781;
  --wui-surface: #eef0f3;
  --wui-surface-hover: #e2e5ea;
  --wui-border: #c8ccd2;
  --wui-accent: #0b5cd5;
  --wui-accent-fg: #ffffff;
  --wui-selection: #bcd4fb;
  --wui-ansi-0: #1f2328;
  --wui-ansi-1: #c4302b;
  --wui-ansi-2: #2a7d2e;
  --wui-ansi-3: #8a6100;
  --wui-ansi-4: #0b5cd5;
  --wui-ansi-5: #8a3fb8;
  --wui-ansi-6: #0f7b83;
  --wui-ansi-7: #8c959f;
  --wui-ansi-8: #57606a;
  --wui-ansi-9: #d1242f;
  --wui-ansi-10: #1a7f37;
  --wui-ansi-11: #9a6700;
  --wui-ansi-12: #0969da;
  --wui-ansi-13: #a347d6;
  --wui-ansi-14: #1b7c83;
  --wui-ansi-15: #6e7781;
`

// baseElementCSS styles the rendered elements in terms of the theme
// variables.
const baseElementCSS = `html, body { height: 100%; }
body {
  margin: 0;
  background: var(--wui-bg);
  color: var(--wui-fg);
  font-family: var(--wui-font);
  font-size: var(--wui-font-size);
  line-height: var(--wui-line-height);
  -webkit-font-smoothing: antialiased;
  scrollbar-color: var(--wui-border) transparent;
}
::selection { background: var(--wui-selection); }
/* pre-wrap: runs of spaces are significant in a terminal (column
   alignment via %-Ns etc.) and must survive in HTML too.
   The root is a full-viewport flex column so a top-level element with
   Height: Fill (Fullscreen, AppShell, Centered) can grow to take the
   whole screen; align-items keeps children at their natural width,
   matching the TUI. */
#wui-root {
  padding: 1em 1ch;
  white-space: pre-wrap;
  box-sizing: border-box;
  min-height: 100vh;
  min-height: 100dvh;
  display: flex;
  flex-direction: column;
  align-items: flex-start;
}
#wui-root * { scrollbar-width: thin; scrollbar-color: var(--wui-border) transparent; }
#wui-root :focus-visible { outline: 1px solid var(--wui-accent); outline-offset: 1px; }

#wui-root button {
  font: inherit;
  color: inherit;
  background: none;
  border: none;
  border-radius: 0;
  padding: 0;
  cursor: pointer;
  width: fit-content;
  white-space: pre;
}
#wui-root button::before { content: "[ "; }
#wui-root button::after { content: " ]"; }
#wui-root button:hover:not(:disabled) { background: var(--wui-surface-hover); }
#wui-root button:focus-visible,
#wui-root button:active:not(:disabled) {
  background: var(--wui-fg);
  color: var(--wui-bg);
  outline: none;
}
#wui-root button:disabled { color: var(--wui-muted); cursor: not-allowed; }

#wui-root input:not([type="checkbox"]),
#wui-root textarea,
#wui-root select {
  font: inherit;
  color: inherit;
  background: var(--wui-surface);
  border: 1px solid var(--wui-border);
  border-radius: var(--wui-radius);
  padding: 0 1ch;
  margin: 0;
  box-sizing: border-box;
}
#wui-root input:not([type="checkbox"]) { min-width: 20ch; }
#wui-root input::placeholder,
#wui-root textarea::placeholder { color: var(--wui-muted); opacity: 1; }
#wui-root input:not([type="checkbox"]):hover:not(:disabled),
#wui-root textarea:hover:not(:disabled),
#wui-root select:hover:not(:disabled) { border-color: var(--wui-muted); }
#wui-root input:not([type="checkbox"]):focus,
#wui-root textarea:focus,
#wui-root select:focus { outline: none; border-color: var(--wui-accent); }
#wui-root input:disabled,
#wui-root textarea:disabled,
#wui-root select:disabled { color: var(--wui-muted); cursor: not-allowed; }
/* No border by default, matching the TUI: a TextArea inside a Card
   must not draw a second frame inside the card's. Opt in with
   Style.Border. */
#wui-root textarea {
  border-color: transparent;
  resize: vertical;
  width: 100%;
}
#wui-root select { cursor: pointer; padding-right: 0.5ch; }
#wui-root option { background: var(--wui-surface); color: var(--wui-fg); }

#wui-root label.wui-checkbox { cursor: pointer; width: fit-content; position: relative; }
#wui-root label.wui-checkbox input {
  position: absolute;
  opacity: 0;
  width: 1px;
  height: 1px;
  margin: 0;
}
#wui-root .wui-checkbox-mark::before { content: "[ ]"; }
#wui-root input:checked + .wui-checkbox-mark::before { content: "[x]"; }
#wui-root input:checked + .wui-checkbox-mark { color: var(--wui-accent); }
#wui-root label.wui-checkbox:hover input:not(:disabled) + .wui-checkbox-mark { background: var(--wui-surface-hover); }
#wui-root input:focus-visible + .wui-checkbox-mark {
  background: var(--wui-fg);
  color: var(--wui-bg);
}
#wui-root label.wui-checkbox:has(input:disabled) { color: var(--wui-muted); cursor: not-allowed; }
#wui-root input:disabled + .wui-checkbox-mark { color: inherit; }

#wui-root fieldset {
  border: 1px solid var(--wui-border);
  border-radius: var(--wui-radius);
  margin: 0;
  padding: 0.25lh 1ch;
  min-width: 0;
  width: fit-content;
  box-sizing: border-box;
}
#wui-root legend { font-weight: bold; padding: 0 1ch; }

#wui-root a { color: var(--wui-accent); text-underline-offset: 0.2em; }
#wui-root a:hover { text-decoration-thickness: 2px; }
#wui-root a:focus-visible {
  background: var(--wui-accent);
  color: var(--wui-accent-fg);
  outline: none;
}

#wui-root ul { list-style: none; margin: 0; padding: 0; }
#wui-root ul > li::before { content: "- "; color: var(--wui-muted); }
#wui-root ol { margin: 0; padding: 0; list-style-position: inside; }
#wui-root ol > li::marker { color: var(--wui-muted); }

#wui-root table {
  border-collapse: separate;
  border-spacing: 0;
  border: 1px solid var(--wui-border);
  border-radius: var(--wui-radius);
  overflow: hidden;
}
#wui-root th, #wui-root td {
  padding: 0 1ch;
  text-align: left;
  border-right: 1px solid var(--wui-border);
}
#wui-root th:last-child, #wui-root td:last-child { border-right: none; }
#wui-root th { background: var(--wui-surface); border-bottom: 1px solid var(--wui-border); }
#wui-root tbody tr:hover { background: var(--wui-surface); }

#wui-root hr.wui-divider {
  border: none;
  border-top: 1px solid var(--wui-border);
  margin: calc(0.5lh - 0.5px) 0;
  width: 100%;
  align-self: stretch;
}
/* A labelled divider is the label with a rule running off each side,
   matching the TUI's "── Label ──────". */
#wui-root .wui-divider-labeled {
  display: flex;
  align-items: center;
  gap: 1ch;
  width: 100%;
  align-self: stretch;
  color: var(--wui-muted);
}
#wui-root .wui-divider-labeled::before,
#wui-root .wui-divider-labeled::after {
  content: "";
  border-top: 1px solid var(--wui-border);
  flex: 1 1 auto;
}
#wui-root .wui-divider-labeled::before { flex-grow: 0; width: 2ch; }

#wui-root .wui-progress { display: inline-flex; align-items: center; }
#wui-root progress {
  -webkit-appearance: none;
  appearance: none;
  height: 1lh;
  border: none;
  border-radius: 0;
  background: var(--wui-progress-track, var(--wui-surface));
  vertical-align: middle;
}
#wui-root progress::-webkit-progress-bar { background: var(--wui-progress-track, var(--wui-surface)); }
#wui-root progress::-webkit-progress-value { background: var(--wui-progress-fill, var(--wui-accent)); }
#wui-root progress::-moz-progress-bar { background: var(--wui-progress-fill, var(--wui-accent)); }

/* Status bar: a fixed strip across the bottom of the viewport,
   mirroring the TUI's reverse-video bottom row. */
body.wui-has-status #wui-root { padding-bottom: 3lh; }
#wui-status {
  position: fixed;
  left: 0;
  right: 0;
  bottom: 0;
  display: flex;
  justify-content: space-between;
  gap: 2ch;
  padding: 0 1ch;
  background: var(--wui-fg);
  color: var(--wui-bg);
  font-family: inherit;
  font-size: inherit;
  line-height: 1.6;
  white-space: pre;
  overflow: hidden;
}
#wui-status .wui-status-side { display: flex; gap: 0; min-width: 0; }
#wui-status .wui-status-sep { opacity: 0.5; }
#wui-status .wui-status-right { justify-content: flex-end; }
`
