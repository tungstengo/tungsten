package main

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"regexp"
	"strings"
)

// docsNav is the docs' order: sections and the pages in them, each a file
// docs/<slug>.md whose first "# " heading is its title.
var docsNav = []struct {
	Section string
	Pages   []string
}{
	{"Getting started", []string{"introduction", "installation", "first-resource", "access", "coming-from-filament"}},
	{"Resources", []string{"resources", "tables", "forms", "filters-and-tabs", "actions", "detail-and-relations"}},
	{"Features", []string{"dashboard", "user-dashboards", "media", "tags-and-translations", "pages-and-settings"}},
	{"Appearance", []string{"branding", "themes"}},
	{"Security", []string{"security", "roles", "tenancy"}},
	{"Going further", []string{"performance", "production", "plugins", "custom-components"}},
	{"Parity", []string{"parity", "parity-scenarios"}},
}

// docPage is one page of the docs.
type docPage struct {
	Slug    string
	Section string
	Source  string // the Markdown, placeholders filled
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
			var missing error
			page.HTML = template.HTML(reStatic.ReplaceAllStringFunc(string(page.HTML), func(m string) string {
				file := strings.TrimSuffix(strings.TrimPrefix(m, `src="/static/`), `"`)
				v, ok := version[file]
				if !ok {
					missing = fmt.Errorf("docs: %s.md shows /static/%s, which is not in static/", slug, file)
				}
				// Relative to the page (/docs/<slug>/), like the templates' assets.
				return `src="../../static/` + file + "?v=" + v + `"`
			}))
			if missing != nil {
				return nil, missing
			}
			p := &docPage{Slug: slug, Section: sec.Section, Source: src, doc: page}
			if p.Title == "" {
				return nil, fmt.Errorf("docs: %s.md has no \"# \" title", slug)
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

// docData is what templates/docs.html reads.
type docData struct {
	CSP      string
	Site     string
	Repo     string
	Year     int
	Root     string // from the page to the site's root: "../../"
	Sections []docSection
	Page     *docPage
	Prev     *docPage
	Next     *docPage
	EditURL  string
}

func (s *site) renderDoc(set *docSet, slug string) ([]byte, error) {
	p := set.bySlug[slug]
	if p == nil {
		return nil, fmt.Errorf("docs: no page %q", slug)
	}
	d := docData{
		CSP: csp, Site: SiteURL, Repo: RepoURL, Year: pageData().Year, Root: "../../",
		Sections: set.Sections, Page: p,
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

// docsRedirect is /docs/ in an exported site, which has no server to
// redirect: a page that sends the browser to the first page.
func docsRedirect(first string) []byte {
	u := template.HTMLEscapeString(first + "/")
	return []byte(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta http-equiv="refresh" content="0; url=` + u + `"><title>Tungsten docs</title></head><body><a href="` + u + `">Tungsten docs</a></body></html>`)
}

// sitemap lists the home page and every doc page for search engines.
func (set *docSet) sitemap() []byte {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<urlset xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\">\n")
	b.WriteString("  <url><loc>" + SiteURL + "/</loc></url>\n")
	for _, p := range set.Pages {
		b.WriteString("  <url><loc>" + SiteURL + "/docs/" + p.Slug + "/</loc></url>\n")
	}
	b.WriteString("</urlset>\n")
	return []byte(b.String())
}
