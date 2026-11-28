package wui

import (
	"html"
	"sort"
	"strings"
)

// RenderHTML renders an element tree to the HTML the browser build
// puts inside #wui-root, without a browser: the same semantic tags,
// classes and inline styles, with current values reflected as
// attributes and no event wiring. It works in every build.
//
// Use it for snapshot tests of the browser rendering (the counterpart
// of RenderTUI), or for static exports such as an HTML report from a
// terminal tool. Empty elements appear as <!----> placeholders, as they
// do in the live DOM. Attributes are written in sorted order, so the
// output is deterministic.
func RenderHTML(el Element) string {
	var b strings.Builder
	writeHTML(&b, describeTree(el))
	return b.String()
}

// RenderHTMLPage renders a complete, standalone HTML document: the base
// stylesheet (dark theme) and el inside #wui-root. The page is static;
// it does not load the WASM build.
func RenderHTMLPage(title string, el Element) string {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html data-wui-theme=\"dark\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n<title>")
	b.WriteString(html.EscapeString(title))
	b.WriteString("</title>\n<style id=\"wui-base-css\">")
	b.WriteString(baseCSS)
	b.WriteString("</style>\n</head>\n<body>\n<div id=\"wui-root\">")
	writeHTML(&b, describeTree(el))
	b.WriteString("</div>\n</body>\n</html>\n")
	return b.String()
}

// voidElements have no closing tag.
var voidElements = map[string]bool{"input": true, "hr": true, "br": true, "img": true}

// rawTextElements hold text that must not be entity-escaped.
var rawTextElements = map[string]bool{"style": true, "script": true}

func writeHTML(b *strings.Builder, v *vnode) {
	if v.tag == commentTag {
		b.WriteString("<!---->")
		return
	}

	attrs := make(map[string]string, len(v.attrs)+1)
	for k, val := range v.attrs {
		attrs[k] = val
	}
	text, selected := v.text, ""
	for _, p := range v.props {
		switch {
		case p.name == "value" && v.tag == "textarea":
			text, _ = p.value.(string)
		case p.name == "value" && v.tag == "select":
			selected, _ = p.value.(string)
		case p.name == "value":
			if s, _ := p.value.(string); s != "" {
				attrs["value"] = s
			}
		case p.name == "checked":
			if on, _ := p.value.(bool); on {
				attrs["checked"] = ""
			}
		}
	}

	b.WriteByte('<')
	b.WriteString(v.tag)
	names := make([]string, 0, len(attrs))
	for k := range attrs {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		b.WriteByte(' ')
		b.WriteString(k)
		if val := attrs[k]; val != "" {
			b.WriteString(`="`)
			b.WriteString(html.EscapeString(val))
			b.WriteByte('"')
		}
	}
	b.WriteByte('>')
	if voidElements[v.tag] {
		return
	}

	switch {
	case len(v.kids) > 0:
		for _, k := range v.kids {
			if v.tag == "select" && k.tag == "option" && k.attrs["value"] == selected {
				k = withAttr(k, "selected", "")
			}
			writeHTML(b, k)
		}
	case rawTextElements[v.tag]:
		b.WriteString(strings.ReplaceAll(text, "</", `<\/`))
	default:
		b.WriteString(html.EscapeString(text))
	}
	b.WriteString("</")
	b.WriteString(v.tag)
	b.WriteByte('>')
}

// withAttr returns a shallow copy of v with one more attribute.
func withAttr(v *vnode, name, value string) *vnode {
	c := *v
	c.attrs = make(map[string]string, len(v.attrs)+1)
	for k, val := range v.attrs {
		c.attrs[k] = val
	}
	c.attrs[name] = value
	return &c
}
