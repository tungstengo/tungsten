package admin

import (
	"net/url"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/tungstengo/tungsten/admin/field"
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

// cleanRichFields cleans the values of a form's rich text fields on their
// way to its editor.
func cleanRichFields(fields []field.Field, values map[string]any) {
	for _, f := range fields {
		if s := fieldDef(f); s.Type == "rich_text" && values[s.Name] != nil {
			values[s.Name] = cleanRichText(values[s.Name])
		}
	}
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
// Markup no parser should be given, tangled or nested too deep, leaves its
// text alone.
func sanitizeHTML(s string) string {
	if tangled(s) {
		return onlyText(s)
	}
	nodes, err := html.ParseFragment(strings.NewReader(s), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return onlyText(s)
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

// onlyText is s as one paragraph without formatting, "" when it has no text.
func onlyText(s string) string {
	if s = plainOf(s); s == "" {
		return ""
	}
	return "<p>" + html.EscapeString(s) + "</p>"
}

// formatting are the tags that a parser opens again, all that are still
// open, where the element around them ended: "<b><p>a</p>" goes on in bold.
var formatting = map[atom.Atom]bool{
	atom.A: true, atom.B: true, atom.Big: true, atom.Code: true, atom.Em: true, atom.Font: true,
	atom.I: true, atom.Nobr: true, atom.S: true, atom.Small: true, atom.Strike: true,
	atom.Strong: true, atom.Tt: true, atom.U: true,
}

// maxReopened is how many tags a text may make the parser open again. What
// an editor writes closes its tags and stays near none, and a whole document
// in bold needs one or two a paragraph; this many take about 20 MB.
const maxReopened = 100_000

// tangled reports whether s would make the parser open more than maxReopened
// tags again. A few KB can ask for gigabytes: 400 formatting tags left open,
// then paragraphs, which each get all of them.
func tangled(s string) bool { return reopenedBy(s) > maxReopened }

// reopenedBy is how many tags s may make the parser open again, or a number
// over maxReopened once it is past that. It reads the tags alone, and counts
// what each end of an element may bring back.
func reopenedBy(s string) int {
	z := html.NewTokenizer(strings.NewReader(s))
	var open []atom.Atom
	// links are the open tags that do not hold another of their kind. They
	// are counted, as looking through all that is open for each link would
	// take the square of the text's length.
	links := map[atom.Atom]int{atom.A: 0, atom.Nobr: 0}
	reopened := 0
	for {
		kind := z.Next()
		if kind == html.ErrorToken || reopened > maxReopened {
			return reopened
		}
		if kind != html.StartTagToken && kind != html.EndTagToken && kind != html.SelfClosingTagToken {
			continue
		}
		name, _ := z.TagName()
		tag := atom.Lookup(name)
		last := len(open) - 1
		switch {
		case !formatting[tag]:
			// These start inside what is open and end nothing.
			if kind == html.EndTagToken || tag != atom.Br && tag != atom.Img && tag != atom.Wbr && tag != atom.Span {
				reopened += len(open)
			}
		case kind != html.EndTagToken:
			// A link in a link ends the first one.
			if n, ok := links[tag]; ok {
				if n > 0 {
					reopened += len(open)
				}
				links[tag] = n + 1
			}
			open = append(open, tag)
		case last >= 0 && open[last] == tag:
			open = open[:last]
			if n, ok := links[tag]; ok {
				links[tag] = n - 1
			}
		default:
			// Closed out of turn: those opened after it come back.
			reopened += len(open)
			for i := last; i >= 0; i-- {
				if open[i] == tag {
					open = slices.Delete(open, i, i+1)
					if n, ok := links[tag]; ok {
						links[tag] = n - 1
					}
					break
				}
			}
		}
	}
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
