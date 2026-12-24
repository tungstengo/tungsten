package main

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"regexp"
	"strings"
	"time"
)

// docsNav is the docs' order: sections and the pages in them, each a file
// docs/<slug>.md whose first "# " heading is its title.
var docsNav = []struct {
	Section string
	Pages   []string
}{
	{"Getting started", []string{"introduction", "installation", "quick-start", "first-resource", "ai-agents", "access", "coming-from-filament", "troubleshooting"}},
	{"Resources", []string{"resources", "tables", "forms", "filters-and-tabs", "actions", "detail-and-relations"}},
	{"Features", []string{"dashboard", "user-dashboards", "media", "languages", "tags-and-translations", "pages-and-settings"}},
	{"Appearance", []string{"branding", "themes"}},
	{"Security", []string{"security", "roles", "tenancy"}},
	{"Plugins", []string{"plugins", "events", "queue-monitor", "system-health", "log-viewer", "backups", "impersonation", "calendar", "mcp"}},
	{"Going further", []string{"performance", "production", "custom-components", "upgrading", "versions", "help"}},
	{"Parity", []string{"parity", "parity-scenarios"}},
}

// docPage is one page of the docs.
type docPage struct {
	Slug    string
	Section string
	Source  string // the Markdown, placeholders filled
	// Description is the page in a search result or a link preview.
	Description string
	doc
}

// docSection is a heading of the docs' navigation with its pages.
type docSection struct {
	Title string
	Pages []*docPage
}

// reStatic finds the images a page shows from static/.
var reStatic = regexp.MustCompile(`src="/static/[^"?]+"`)

// docSet is every page, in order.
type docSet struct {
	Sections []docSection
	Pages    []*docPage
	bySlug   map[string]*docPage
}

// fillPlaceholders puts the repositories' addresses into a page: the docs
// write {{module}} and {{repo}} for Tungsten, {{parity_module}} and
// {{parity_repo}} for parity, so that the GitHub names live in one place.
func fillPlaceholders(src string) string {
	return strings.NewReplacer(
		"{{module}}", modulePath(), "{{repo}}", RepoURL,
		"{{parity_module}}", parityModulePath(), "{{parity_repo}}", ParityRepoURL,
	).Replace(src)
}

// loadDocs reads the pages in docsNav. version holds each static file's
// hash, so an image a page shows gets the same ?v= as the templates' assets.
func loadDocs(files fs.FS, version map[string]string) (*docSet, error) {
	set := &docSet{bySlug: map[string]*docPage{}}
	for _, sec := range docsNav {
		section := docSection{Title: sec.Section}
		for _, slug := range sec.Pages {
			raw, err := fs.ReadFile(files, "docs/"+slug+".md")
			if err != nil {
				return nil, fmt.Errorf("docs: %w", err)
			}
			src := fillPlaceholders(string(raw))
			page := markdown(src)
			if page.HTML, err = placeImages(files, version, page.HTML, "docs/"+slug+".md"); err != nil {
				return nil, err
			}
			// The first picture is usually at the top of the page: load it
			// with the page, not when it scrolls into view.
			page.HTML = template.HTML(strings.Replace(string(page.HTML), `loading="lazy" decoding="async"`, `fetchpriority="high" decoding="async"`, 1))
			p := &docPage{Slug: slug, Section: sec.Section, Source: src, Description: docDescriptions[slug], doc: page}
			if p.Title == "" {
				return nil, fmt.Errorf("docs: %s.md has no \"# \" title", slug)
			}
			if p.Description == "" {
				return nil, fmt.Errorf("docs: %s has no description in seo.go", slug)
			}
			if set.bySlug[slug] != nil {
				return nil, fmt.Errorf("docs: %s is listed twice", slug)
			}
			set.bySlug[slug] = p
			set.Pages = append(set.Pages, p)
			section.Pages = append(section.Pages, p)
		}
		set.Sections = append(set.Sections, section)
	}
	return set, nil
}

// placeImages gives the pictures of a page two folders deep (/docs/<page>/,
// /blog/<post>/) their address, with the file's version, and their size. from
// is the Markdown file, for errors.
func placeImages(files fs.FS, version map[string]string, html template.HTML, from string) (template.HTML, error) {
	var missing error
	placed := reStatic.ReplaceAllStringFunc(string(html), func(m string) string {
		file := strings.TrimSuffix(strings.TrimPrefix(m, `src="/static/`), `"`)
		v, ok := version[file]
		if !ok {
			missing = fmt.Errorf("%s shows /static/%s, which is not in static/", from, file)
		}
		// Relative to the page, like the templates' assets.
		out := `src="../../static/` + file + "?v=" + v + `"`
		// Its size keeps the picture's place while it loads.
		if strings.HasSuffix(file, ".webp") {
			b, err := fs.ReadFile(files, "static/"+file)
			if err == nil {
				var w, h int
				if w, h, err = webpSize(b); err == nil {
					out += fmt.Sprintf(` width="%d" height="%d"`, w, h)
				}
			}
			if err != nil && missing == nil {
				missing = fmt.Errorf("%s shows /static/%s: %w", from, file, err)
			}
		}
		return out
	})
	return template.HTML(placed), missing
}

// docData is what templates/docs.html reads.
type docData struct {
	CSP        string
	Site       string
	Repo       string
	ParityRepo string
	YouTube, X string
	Year       int
	Root       string // from the page to the site's root: "../../"
	Sections   []docSection
	Page       *docPage
	LD         ld // the page's JSON-LD
	Prev       *docPage
	Next       *docPage
	EditURL    string
}

func (s *site) renderDoc(set *docSet, slug string) ([]byte, error) {
	p := set.bySlug[slug]
	if p == nil {
		return nil, fmt.Errorf("docs: no page %q", slug)
	}
	d := docData{
		CSP: csp, Site: SiteURL, Repo: RepoURL, ParityRepo: ParityRepoURL, YouTube: YouTubeURL, X: XURL, Year: pageData().Year, Root: "../../",
		Sections: set.Sections, Page: p, LD: s.docLD(p, set.Pages[0].Slug),
		EditURL: RepoURL + "/edit/main/site/docs/" + slug + ".md",
	}
	for i, q := range set.Pages {
		if q == p {
			if i > 0 {
				d.Prev = set.Pages[i-1]
			}
			if i+1 < len(set.Pages) {
				d.Next = set.Pages[i+1]
			}
		}
	}
	var buf bytes.Buffer
	err := s.tmpl.ExecuteTemplate(&buf, "docs.html", d)
	return buf.Bytes(), err
}

// llmsFull is every page's Markdown, in order, for AI agents: /llms-full.txt.
func (set *docSet) llmsFull() []byte {
	var b strings.Builder
	b.WriteString("# Tungsten documentation\n\n> The admin panel for Laravel for Go (" + modulePath() + "/admin). Every page of " + RepoURL + " docs, in order. Laravel for Go is not Laravel PHP: never guess its APIs from PHP.\n")
	for _, p := range set.Pages {
		b.WriteString("\n---\n\n")
		b.WriteString(strings.TrimSpace(p.Source))
		b.WriteString("\n")
	}
	return []byte(b.String())
}

// llmsIndex is the short guide for AI agents at /llms.txt, in the
// llmstxt.org format: what Tungsten is, where the whole documentation is,
// each page with its first sentence, and the blog's posts.
func (s *site) llmsIndex() []byte {
	var b strings.Builder
	b.WriteString("# Tungsten\n\n> The admin panel for Laravel for Go (" + modulePath() + "/admin): describe a model in Go and get a full admin panel at /admin, compiled into the app's binary. Other projects are also called Tungsten: install this one by its path, " + "`go get " + modulePath() + "/admin@latest`" + " then " + "`go run " + modulePath() + "/admin/cmd/install`" + ". Laravel for Go is not Laravel PHP: never guess its APIs from PHP.\n\n")
	b.WriteString("- Every page below in one file: " + SiteURL + "/llms-full.txt\n")
	b.WriteString("- The agent skill, the panel's rules in one page, which the installer copies to .agents/skills/admin-panel/SKILL.md: " + RepoURL + "/blob/main/admin/.agents/skills/admin-panel/SKILL.md\n")
	b.WriteString("- The Go API: https://pkg.go.dev/" + modulePath() + "/admin\n")
	b.WriteString("- What changed in each release: " + SiteURL + "/changelog/\n")
	for _, sec := range s.docs.Sections {
		b.WriteString("\n## " + sec.Title + "\n\n")
		for _, p := range sec.Pages {
			b.WriteString("- [" + p.Title + "](" + SiteURL + "/docs/" + p.Slug + "/)")
			if s := firstSentence(p.Source); s != "" {
				b.WriteString(": " + s)
			}
			b.WriteString("\n")
		}
	}
	b.WriteString("\n## Blog\n\n")
	for _, p := range s.posts {
		b.WriteString("- [" + p.Title + "](" + p.URL() + "): " + p.Description + "\n")
	}
	return []byte(b.String())
}

// firstSentence is the first sentence of a page's first paragraph, without
// Markdown: what the page is about, in a line.
func firstSentence(src string) string {
	src = reFence.ReplaceAllString(src, "")
	for para := range strings.SplitSeq(src, "\n\n") {
		para = strings.TrimSpace(para)
		if para == "" || reNotProse.MatchString(para) {
			continue
		}
		text := reLink.ReplaceAllString(strings.Join(strings.Fields(para), " "), "$1")
		text = strings.NewReplacer("`", "", "**", "").Replace(text)
		if loc := reSentenceEnd.FindStringIndex(text); loc != nil {
			text = text[:loc[0]+1]
		}
		return text
	}
	return ""
}

var (
	reFence       = regexp.MustCompile("(?ms)^```.*?^```[ \t]*$")
	reNotProse    = regexp.MustCompile(`^(#|\||!\[|- |\d+\. |<|>)`)
	reSentenceEnd = regexp.MustCompile(`[.:]\s+[A-Z(]`)
)

// docsRedirect is /docs/ in an exported site, which has no server to
// redirect: a page that sends the browser to the first page.
func docsRedirect(first string) []byte {
	u := template.HTMLEscapeString(first + "/")
	return []byte(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta http-equiv="refresh" content="0; url=` + u + `"><title>Tungsten docs</title></head><body><a href="` + u + `">Tungsten docs</a></body></html>`)
}

// sitemap lists every page for search engines, and when each post was written.
func (s *site) sitemap() []byte {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<urlset xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\">\n")
	b.WriteString("  <url><loc>" + SiteURL + "/</loc></url>\n")
	b.WriteString("  <url><loc>" + SiteURL + "/changelog/</loc></url>\n")
	for _, p := range s.docs.Pages {
		b.WriteString("  <url><loc>" + SiteURL + "/docs/" + p.Slug + "/</loc></url>\n")
	}
	b.WriteString("  <url><loc>" + SiteURL + "/blog/</loc></url>\n")
	for _, p := range s.posts {
		b.WriteString("  <url><loc>" + p.URL() + "</loc><lastmod>" + p.Date.Format(time.DateOnly) + "</lastmod></url>\n")
	}
	b.WriteString("</urlset>\n")
	return []byte(b.String())
}
