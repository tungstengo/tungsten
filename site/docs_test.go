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
		body := string(p.HTML)
		// Outside code, nothing of the Markdown is left.
		text := regexp.MustCompile(`(?s)<code>.*?</code>`).ReplaceAllString(body, "")
		if m := leftovers.FindString(text); m != "" {
			t.Errorf("%s: unconverted %q", p.Slug, m)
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
}

func TestExportWritesTheDocs(t *testing.T) {
	out := filepath.Join(t.TempDir(), "dist")
	if err := export(out); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"docs/index.html", "docs/introduction/index.html", "docs/tables/index.html", "llms-full.txt", "static/css/docs.css", "_headers"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(f))); err != nil {
			t.Errorf("export lacks %s", f)
		}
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
