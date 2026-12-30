package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestMarkdown(t *testing.T) {
	d := markdown("# Title\n\nSome **bold**, *em* and `a < b` with a [link](../x/).\n\n## A part\n\n- one\n- two `code`\n  continued\n  - nested\n\n1. first\n2. second\n\n```go\nfunc main() {}\n```\n\n| A | B |\n| --- | --- |\n| `x` | y |\n\n> Note: careful.\n\n![A <b>shot</b>](/static/img/x.webp)\n")
	if d.Title != "Title" {
		t.Errorf("title = %q", d.Title)
	}
	html := string(d.HTML)
	for _, want := range []string{
		"<strong>bold</strong>", "<em>em</em>", "<code>a &lt; b</code>", `<a href="../x/">link</a>`,
		`<h2 id="a-part">`, "<li>two <code>code</code> continued\n<ul>\n<li>nested</li>", "<ol>\n<li>first</li>",
		`<pre class="doc-code" data-lang="go">`, "<th>A</th>", "<td><code>x</code></td>",
		`<aside class="note"><p>Note: careful.</p></aside>`,
		`<figure class="doc-figure"><img src="/static/img/x.webp" alt="A &lt;b&gt;shot&lt;/b&gt;" loading="lazy" decoding="async"></figure>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("markdown lacks %q:\n%s", want, html)
		}
	}
	if len(d.Headings) != 1 || d.Headings[0].ID != "a-part" {
		t.Errorf("headings = %+v", d.Headings)
	}
}

func TestMarkdownDoesNotTouchCode(t *testing.T) {
	html := string(markdown("Use `**not bold**` and `[not](a link)`.").HTML)
	if strings.Contains(html, "<strong>") || strings.Contains(html, "<a ") {
		t.Errorf("code was converted: %s", html)
	}
}

var leftovers = regexp.MustCompile("\\*\\*|```|\\]\\(|\\{\\{")

// Every page renders, with no Markdown left over and every link inside the
// docs pointing at a page and a heading that exist.
// A table keeps short names on one line, and wraps a first column of whole
// phrases, which would push the other columns out of the page.
func TestMarkdownTables(t *testing.T) {
	short := markdown("| Method | What |\n| --- | --- |\n| `.VisibleTo(fn)` | Only for some |\n").HTML
	if !strings.Contains(string(short), "<table><thead>") {
		t.Errorf("a table of short names is marked: %s", short)
	}
	long := markdown("| Was | Now |\n| --- | --- |\n| `a` | b |\n| " + strings.Repeat("`field.Spec`, ", 6) + " | gone |\n\nAfter.\n").HTML
	if !strings.Contains(string(long), `<table class="long-names"><thead>`) {
		t.Errorf("a table of long names is not marked: %s", long)
	}
}

func TestEveryDocPage(t *testing.T) {
	s, err := load()
	if err != nil {
		t.Fatal(err)
	}
	h, err := handler(false)
	if err != nil {
		t.Fatal(err)
	}
	href := regexp.MustCompile(`href="\.\./([a-z0-9-]+)/(?:#([a-z0-9-]+))?"|href="#([a-z0-9-]+)"`)
	for _, p := range s.docs.Pages {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/docs/"+p.Slug+"/", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /docs/%s/ = %d", p.Slug, rec.Code)
		}
		if page := rec.Body.String(); !strings.Contains(page, `<body class="docs-body"><!--email_off-->`) || !strings.Contains(page, "<!--/email_off--></body>") {
			t.Errorf("%s: Cloudflare would hide its commands and addresses from crawlers", p.Slug)
		}
		body := string(p.HTML)
		// Outside code, nothing of the Markdown is left.
		text := regexp.MustCompile(`(?s)<code>.*?</code>`).ReplaceAllString(body, "")
		if m := leftovers.FindString(text); m != "" {
			t.Errorf("%s: unconverted %q", p.Slug, m)
		}
		// Written as a file, a link works where the sources lie and nowhere here.
		if m := regexp.MustCompile(`href="[a-z0-9./-]+\.md[#"]`).FindString(rec.Body.String()); m != "" {
			t.Errorf("%s links to a file, not a page: %s", p.Slug, m)
		}
		for _, m := range href.FindAllStringSubmatch(rec.Body.String(), -1) {
			target, anchor := m[1], m[2]
			if target == "" {
				target, anchor = p.Slug, m[3]
			}
			if anchor == "main" {
				continue // the page's skip link
			}
			to := s.docs.bySlug[target]
			if to == nil {
				t.Errorf("%s links to a missing page %q", p.Slug, target)
				continue
			}
			if anchor != "" && !strings.Contains(string(to.HTML), `id="`+anchor+`"`) {
				t.Errorf("%s links to a missing heading %s#%s", p.Slug, target, anchor)
			}
		}
	}

	for path, code := range map[string]int{"/docs/": http.StatusFound, "/docs/tables": http.StatusMovedPermanently, "/docs/nothing/": http.StatusNotFound} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != code {
			t.Errorf("GET %s = %d, want %d", path, rec.Code, code)
		}
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/llms-full.txt", nil))
	full := rec.Body.String()
	for _, p := range s.docs.Pages {
		if !strings.Contains(full, "# "+p.Title+"\n") {
			t.Errorf("llms-full.txt lacks %q", p.Title)
		}
	}
	if strings.Contains(full, "{{module}}") || !strings.Contains(full, modulePath()+"/admin") {
		t.Error("llms-full.txt placeholders are not filled")
	}

	// llms.txt lists every page, each with a sentence of its own.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/llms.txt", nil))
	index := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.HasPrefix(index, "# Tungsten\n\n> ") || !strings.Contains(index, SiteURL+"/llms-full.txt") {
		t.Fatalf("llms.txt = %d:\n%s", rec.Code, index)
	}
	for _, p := range s.docs.Pages {
		line := "- [" + p.Title + "](" + SiteURL + "/docs/" + p.Slug + "/): "
		i := strings.Index(index, line)
		if i < 0 {
			t.Errorf("llms.txt lacks %q with a description", p.Title)
			continue
		}
		desc, _, _ := strings.Cut(index[i+len(line):], "\n")
		if len(desc) < 20 || strings.ContainsAny(desc, "`{}") && !strings.Contains(desc, "{id}") {
			t.Errorf("llms.txt describes %q as %q", p.Title, desc)
		}
	}
}

func TestFirstSentence(t *testing.T) {
	for src, want := range map[string]string{
		"# Tables\n\n`Table()` describes the list. Every column names one.":               "Table() describes the list.",
		"# Media\n\n```go\nx := 1\n\ny := 2\n```\n\nA [field](../forms/) attaches files.": "A field attaches files.",
		"# Tags\n\nRun `go run . migrate` after the first one. Then tag.":                 "Run go run . migrate after the first one.",
		"# Empty\n\n- only a list": "",
	} {
		if got := firstSentence(src); got != want {
			t.Errorf("firstSentence(%q) = %q, want %q", src, got, want)
		}
	}
}

func TestExportWritesTheDocs(t *testing.T) {
	out := filepath.Join(t.TempDir(), "dist")
	if err := export(out); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"docs/index.html", "docs/introduction/index.html", "docs/tables/index.html", "llms.txt", "llms-full.txt", "static/css/docs.css", "_headers", "_redirects", "docs/search.json"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(f))); err != nil {
			t.Errorf("export lacks %s", f)
		}
	}
	if redirects, _ := os.ReadFile(filepath.Join(out, "_redirects")); string(redirects) != "/docs /docs/introduction/ 302\n/docs/ /docs/introduction/ 302\n" {
		t.Errorf("_redirects = %q", redirects)
	}
	page, err := os.ReadFile(filepath.Join(out, "docs", "tables", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	// Relative asset paths, so the export works in a subfolder too.
	if !strings.Contains(string(page), `href="../../static/css/docs.css?v=`) {
		t.Error("a docs page's stylesheet path is not relative to the site's root")
	}
}
