package admin

import (
	"net/url"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/tungstengo/tungsten/admin/internal/def"
)

// Rich text is stored as HTML, so it is cleaned on the way in and again on
// the way out: only formatting tags survive, with no attributes except a
// link's http(s) or mailto href. Everything else (scripts, styles, event
// handlers, images, iframes) is dropped; the text inside an unknown tag is
// kept, the contents of script, style and similar tags are not.

var richTags = map[atom.Atom]bool{
	atom.P: true, atom.Br: true, atom.Strong: true, atom.B: true, atom.Em: true, atom.I: true,
	atom.U: true, atom.S: true, atom.H2: true, atom.H3: true, atom.Ul: true, atom.Ol: true,
	atom.Li: true, atom.A: true, atom.Blockquote: true, atom.Code: true, atom.Pre: true,
}

// dropped are tags whose contents are not text a reader wrote.
var dropped = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Iframe: true, atom.Object: true, atom.Embed: true,
	atom.Noscript: true, atom.Template: true, atom.Svg: true, atom.Math: true, atom.Title: true,
	atom.Textarea: true, atom.Select: true,
}

// cleanRichText cleans a rich text value on its way to a page: one HTML
// string, or each language of a translatable field. A value another app or
// a job wrote never reaches the editor or the record page as markup.
func cleanRichText(v any) any {
	switch t := deref(v).(type) {
	case string:
		return sanitizeHTML(t)
	case translations:
		out := make(translations, len(t))
		for lang, html := range t {
			out[lang] = sanitizeHTML(html)
		}
		return out
	}
	return v
}

// cleanRichColumns cleans the table's rich text columns on rows bound for a
// list or the dashboard, after expandTranslations: the page shows them as
// text, but a column component may draw them as markup.
func cleanRichColumns(cols []def.Column, rows []map[string]any) {
	for _, c := range cols {
		if c.Type != "rich_text" {
			continue
		}
		for _, row := range rows {
			if row[c.Name] != nil {
				row[c.Name] = cleanRichText(row[c.Name])
			}
		}
	}
}

// sanitizeHTML returns the allowed part of s, or "" when no text is left.
func sanitizeHTML(s string) string {
	nodes, err := html.ParseFragment(strings.NewReader(s), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return ""
	}
	var out strings.Builder
	for _, n := range nodes {
		writeClean(&out, n)
	}
	clean := strings.TrimSpace(out.String())
	if strings.TrimSpace(plainOf(clean)) == "" {
		return ""
	}
	return clean
}

func writeClean(out *strings.Builder, n *html.Node) {
	switch n.Type {
	case html.TextNode:
		out.WriteString(html.EscapeString(n.Data))
		return
	case html.ElementNode:
	default:
		return
	}
	if dropped[n.DataAtom] {
		return
	}
	keep := richTags[n.DataAtom]
	if keep {
		out.WriteString("<" + n.DataAtom.String())
		if n.DataAtom == atom.A {
			if href := safeHref(attr(n, "href")); href != "" {
				out.WriteString(` href="` + html.EscapeString(href) + `" rel="noopener noreferrer"`)
			}
		}
		out.WriteString(">")
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		writeClean(out, c)
	}
	if keep && n.DataAtom != atom.Br {
		out.WriteString("</" + n.DataAtom.String() + ">")
	}
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, key) {
			return strings.TrimSpace(a.Val)
		}
	}
	return ""
}

// safeHref keeps http, https and mailto links; javascript:, data: and the
// like are dropped.
func safeHref(href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "mailto":
		return u.String()
	}
	return ""
}

// plainOf is rich text without its tags, for tables and the activity log.
func plainOf(s string) string {
	z := html.NewTokenizer(strings.NewReader(s))
	var out strings.Builder
	for {
		switch z.Next() {
		case html.ErrorToken:
			return strings.Join(strings.Fields(out.String()), " ")
		case html.TextToken:
			out.Write(z.Text())
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			out.WriteString(" ")
		}
	}
}
