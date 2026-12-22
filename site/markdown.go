package main

import (
	"fmt"
	"html/template"
	"regexp"
	"strings"
)

// The docs are Markdown, turned into HTML by this small converter: the
// subset the docs use, so the site keeps to
// the standard library. Headings, paragraphs, lists (a level of nesting),
// fenced code (highlighted), tables, notes ("> "), images on a line of
// their own, inline code, bold, italics and links. Tests check that no page leaves Markdown unconverted.

// heading is an h2 or h3 of a page, for its table of contents.
type heading struct {
	Level int
	ID    string
	Text  string
}

// doc is a converted page.
type doc struct {
	Title    string
	HTML     template.HTML
	Headings []heading
}

var (
	reLink   = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)
	reImage  = regexp.MustCompile(`^!\[([^\]]*)\]\(([^)\s]+)\)$`)
	reBold   = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	reEm     = regexp.MustCompile(`(^|[^\w*])\*([^*\s][^*]*?)\*`)
	reOL     = regexp.MustCompile(`^(\d+)\. (.*)$`)
	reTabSep = regexp.MustCompile(`^\|?(\s*:?-+:?\s*\|)+\s*:?-*:?\s*$`)
	reNonID  = regexp.MustCompile(`[^a-z0-9]+`)
)

// slug makes a heading's text into an id: "Sign-in and access" → "sign-in-and-access".
func slug(text string) string {
	return strings.Trim(reNonID.ReplaceAllString(strings.ToLower(text), "-"), "-")
}

// inline converts one line's inline Markdown. Code spans are taken out
// first, so nothing inside them is touched.
func inline(s string) string {
	var codes []string
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '`')
		if i < 0 {
			break
		}
		j := strings.IndexByte(s[i+1:], '`')
		if j < 0 {
			break
		}
		b.WriteString(s[:i])
		fmt.Fprintf(&b, codeMark, len(codes))
		codes = append(codes, s[i+1:i+1+j])
		s = s[i+2+j:]
	}
	b.WriteString(s)

	out := template.HTMLEscapeString(b.String())
	out = reLink.ReplaceAllStringFunc(out, func(m string) string {
		p := reLink.FindStringSubmatch(m)
		return `<a href="` + p[2] + `">` + p[1] + `</a>`
	})
	out = reBold.ReplaceAllString(out, "<strong>$1</strong>")
	out = reEm.ReplaceAllString(out, "$1<em>$2</em>")
	for i, c := range codes {
		out = strings.Replace(out, fmt.Sprintf(codeMark, i), "<code>"+template.HTMLEscapeString(c)+"</code>", 1)
	}
	return out
}

// codeMark holds a code span's place while the rest of a line is
// converted: private-use characters, which escaping leaves alone and no
// page contains.
const codeMark = "%d"

// plain is a heading's text without its Markdown, for ids and the contents.
func plain(s string) string {
	s = reLink.ReplaceAllString(s, "$1")
	return strings.NewReplacer("`", "", "**", "", "*", "").Replace(s)
}

// markdown converts a page. The first "# " heading is its title.
func markdown(src string) doc {
	var d doc
	var b strings.Builder
	lines := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	ids := map[string]int{}

	var para []string
	flush := func() {
		if len(para) > 0 {
			b.WriteString("<p>" + inline(strings.Join(para, " ")) + "</p>\n")
			para = nil
		}
	}

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trim := strings.TrimSpace(line)
		switch {
		case trim == "":
			flush()

		case strings.HasPrefix(trim, "```"):
			flush()
			lang := strings.TrimSpace(strings.TrimPrefix(trim, "```"))
			var code []string
			for i++; i < len(lines) && strings.TrimSpace(lines[i]) != "```"; i++ {
				code = append(code, lines[i])
			}
			label := ""
			if lang != "" && lang != "out" {
				label = ` data-lang="` + template.HTMLEscapeString(lang) + `"`
			}
			b.WriteString(`<pre class="doc-code"` + label + `><code>` + string(highlight(lang, strings.Join(code, "\n"))) + "</code></pre>\n")

		case strings.HasPrefix(line, "#"):
			flush()
			level := len(line) - len(strings.TrimLeft(line, "#"))
			text := strings.TrimSpace(line[level:])
			if level == 1 {
				d.Title = plain(text)
				continue
			}
			id := slug(plain(text))
			if n := ids[id]; n > 0 {
				id = fmt.Sprintf("%s-%d", id, n+1)
			}
			ids[id]++
			if level <= 3 {
				d.Headings = append(d.Headings, heading{level, id, plain(text)})
			}
			fmt.Fprintf(&b, `<h%d id="%s">%s<a class="anchor" href="#%s" aria-label="Link to this section">#</a></h%d>`+"\n", level, id, inline(text), id, level)

		case strings.HasPrefix(trim, "> "):
			flush()
			var note []string
			for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">"); i++ {
				note = append(note, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), ">")))
			}
			i--
			b.WriteString(`<aside class="note"><p>` + inline(strings.Join(note, " ")) + "</p></aside>\n")

		case strings.HasPrefix(trim, "|") && i+1 < len(lines) && reTabSep.MatchString(strings.TrimSpace(lines[i+1])):
			flush()
			cells := func(l string) []string {
				l = strings.Trim(strings.TrimSpace(l), "|")
				parts := strings.Split(l, "|")
				for k := range parts {
					parts[k] = strings.TrimSpace(parts[k])
				}
				return parts
			}
			// A first column of short names stays on one line; one of whole
			// phrases would push the others out of the page.
			class := ""
			for _, l := range lines[i+2:] {
				if !strings.HasPrefix(strings.TrimSpace(l), "|") {
					break
				}
				if len(plain(cells(l)[0])) > 45 {
					class = ` class="long-names"`
				}
			}
			b.WriteString(`<div class="table-wrap"><table` + class + `><thead><tr>`)
			for _, c := range cells(line) {
				b.WriteString("<th>" + inline(c) + "</th>")
			}
			b.WriteString("</tr></thead><tbody>\n")
			for i += 2; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|"); i++ {
				b.WriteString("<tr>")
				for _, c := range cells(lines[i]) {
					b.WriteString("<td>" + inline(c) + "</td>")
				}
				b.WriteString("</tr>\n")
			}
			i--
			b.WriteString("</tbody></table></div>\n")

		case reImage.MatchString(trim):
			flush()
			m := reImage.FindStringSubmatch(trim)
			fmt.Fprintf(&b, `<figure class="doc-figure"><img src="%s" alt="%s" loading="lazy" decoding="async"></figure>`+"\n",
				template.HTMLEscapeString(m[2]), template.HTMLEscapeString(m[1]))

		case isItem(trim):
			flush()
			i = list(&b, lines, i, indentOf(line)) - 1

		default:
			para = append(para, trim)
		}
	}
	flush()
	d.HTML = template.HTML(b.String())
	return d
}

func indentOf(line string) int { return len(line) - len(strings.TrimLeft(line, " ")) }

func isItem(trim string) bool {
	return strings.HasPrefix(trim, "- ") || reOL.MatchString(trim)
}

// list writes the list starting at lines[i] (items indented by indent)
// and returns the index of the first line after it. A more indented item
// starts a nested list; other indented lines continue the item's text.
func list(b *strings.Builder, lines []string, i, indent int) int {
	ordered := !strings.HasPrefix(strings.TrimSpace(lines[i]), "- ")
	tag := "ul"
	if ordered {
		tag = "ol"
	}
	b.WriteString("<" + tag + ">\n")
	for i < len(lines) {
		line := lines[i]
		trim := strings.TrimSpace(line)
		if trim == "" {
			// A blank line ends the list unless an item of it follows.
			if i+1 < len(lines) && isItem(strings.TrimSpace(lines[i+1])) && indentOf(lines[i+1]) >= indent {
				i++
				continue
			}
			break
		}
		if !isItem(trim) || indentOf(line) < indent {
			break
		}
		if indentOf(line) == indent && strings.HasPrefix(trim, "- ") == ordered {
			break // the other kind of list starts
		}
		if indentOf(line) > indent {
			break // handled by the item before it
		}
		text := strings.TrimPrefix(trim, "- ")
		if m := reOL.FindStringSubmatch(trim); ordered && m != nil {
			text = m[2]
		}
		i++
		var more []string
		for i < len(lines) {
			next := lines[i]
			nt := strings.TrimSpace(next)
			if nt == "" || indentOf(next) <= indent || isItem(nt) {
				break
			}
			more = append(more, nt)
			i++
		}
		b.WriteString("<li>" + inline(strings.Join(append([]string{text}, more...), " ")))
		if i < len(lines) && isItem(strings.TrimSpace(lines[i])) && indentOf(lines[i]) > indent {
			b.WriteString("\n")
			i = list(b, lines, i, indentOf(lines[i]))
		}
		b.WriteString("</li>\n")
	}
	b.WriteString("</" + tag + ">\n")
	return i
}
