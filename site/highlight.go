package main

import (
	"html/template"
	"strings"
	"unicode"
)

// highlight returns src as escaped HTML with a few spans for colour: comments,
// strings, keywords and called names. It is a small tokenizer for the snippets
// on this page (Go, shell, YAML and plain output), not a general highlighter.
func highlight(lang, src string) template.HTML {
	var b strings.Builder
	span := func(class, s string) {
		b.WriteString(`<span class="t-` + class + `">`)
		b.WriteString(template.HTMLEscapeString(s))
		b.WriteString(`</span>`)
	}
	if lang == "out" {
		for i, line := range strings.Split(src, "\n") {
			if i > 0 {
				b.WriteByte('\n')
			}
			switch {
			case strings.HasPrefix(line, "PASS"):
				span("ok", "PASS")
				b.WriteString(template.HTMLEscapeString(line[4:]))
			case strings.HasPrefix(line, "FAIL"):
				span("bad", "FAIL")
				b.WriteString(template.HTMLEscapeString(line[4:]))
			case strings.HasPrefix(strings.TrimSpace(line), "diff"):
				span("bad", line)
			case strings.HasPrefix(strings.TrimSpace(line), "ok "), strings.HasPrefix(line, "$"):
				span("dim", line)
			default:
				b.WriteString(template.HTMLEscapeString(line))
			}
		}
		return template.HTML(b.String())
	}

	if lang == "text" {
		return template.HTML(template.HTMLEscapeString(src))
	}

	keywords := map[string]bool{}
	comment := "//"
	switch lang {
	case "go":
		for _, k := range strings.Fields("func return type struct package import var const if nil err error string any map interface") {
			keywords[k] = true
		}
	case "sh", "yaml", "http":
		comment = "#"
	}
	if lang == "sh" {
		for _, k := range strings.Fields("go laravel cd cp parity") {
			keywords[k] = true
		}
	}

	r := []rune(src)
	for i := 0; i < len(r); {
		c := r[i]
		rest := string(r[i:])
		switch {
		case strings.HasPrefix(rest, comment) && (comment == "//" || i == 0 || unicode.IsSpace(r[i-1])):
			j := i
			for j < len(r) && r[j] != '\n' {
				j++
			}
			span("c", string(r[i:j]))
			i = j
		case c == '"' || c == '\'':
			j := i + 1
			for j < len(r) && r[j] != c && r[j] != '\n' {
				j++
			}
			if j < len(r) && r[j] == c {
				j++
			}
			span("s", string(r[i:j]))
			i = j
		case lang == "http" && (i == 0 || r[i-1] == '\n') && unicode.IsLetter(c):
			j := i
			for j < len(r) && r[j] != ':' && r[j] != '\n' {
				j++
			}
			span("k", string(r[i:j]))
			i = j
		case unicode.IsLetter(c) || c == '_':
			j := i
			for j < len(r) && (unicode.IsLetter(r[j]) || unicode.IsDigit(r[j]) || r[j] == '_') {
				j++
			}
			word := string(r[i:j])
			switch {
			case keywords[word] && (lang != "sh" || i == 0 || r[i-1] == '\n' || strings.HasSuffix(string(r[:i]), "&& ")):
				span("k", word)
			case lang == "go" && j < len(r) && r[j] == '(':
				span("f", word)
			default:
				b.WriteString(template.HTMLEscapeString(word))
			}
			i = j
		default:
			b.WriteString(template.HTMLEscapeString(string(c)))
			i++
		}
	}
	return template.HTML(b.String())
}
