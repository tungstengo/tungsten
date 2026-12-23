package main

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The changelog page, /changelog/: changelog.md, one part for each release,
// newest first.

// release is one release on the changelog page.
type release struct {
	Tag      string // "admin/v0.1.0-alpha.19"
	ID       string // its anchor: "admin-alpha-19"
	Product  string // "Panel", "Backups"
	Version  string // "0.1.0-alpha.19"
	Date     time.Time
	Security bool // it fixes a weakness
	Action   bool // some apps must do something when they upgrade
	HTML     template.HTML
}

// URL is the release on GitHub, with its full notes.
func (r release) URL() string { return RepoURL + "/releases/tag/" + r.Tag }

// products names what is released, by the tag's path.
var products = map[string]string{
	"admin": "Panel", "plugins/backup": "Backups plugin", "plugins/calendar": "Calendar plugin", "plugins/health": "System health plugin",
	"plugins/impersonate": "Impersonation plugin", "plugins/logs": "Log viewer plugin", "plugins/mcp": "AI assistants plugin", "plugins/queue": "Queue monitor plugin",
}

var reReleaseTag = regexp.MustCompile(`^([a-z/]+)/v(\d+\.\d+\.\d+(?:-([a-z]+)\.(\d+))?)$`)

const changelogDescription = "What changed in each release of the Tungsten admin panel for Laravel for Go and its plugins, newest first, with security fixes marked."

func loadChangelog(files fs.FS) ([]release, error) {
	raw, err := fs.ReadFile(files, "changelog.md")
	if err != nil {
		return nil, err
	}
	parts := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n## ")
	var out []release
	for _, part := range parts[1:] {
		tag, rest, _ := strings.Cut(part, "\n")
		meta, body, _ := strings.Cut(rest, "\n")
		m := reReleaseTag.FindStringSubmatch(tag)
		if m == nil || products[m[1]] == "" {
			return nil, fmt.Errorf("changelog: %q is not a release's tag", tag)
		}
		words := strings.Fields(meta)
		if len(words) == 0 {
			return nil, fmt.Errorf("changelog: %s has no date", tag)
		}
		r := release{Tag: tag, Product: products[m[1]], Version: m[2], HTML: markdown(body).HTML}
		r.ID = slug(strings.TrimPrefix(m[1], "plugins/") + " " + m[2])
		if r.Date, err = time.Parse(time.DateOnly, words[0]); err != nil {
			return nil, fmt.Errorf("changelog: %s: %w", tag, err)
		}
		for _, w := range words[1:] {
			switch w {
			case "security":
				r.Security = true
			case "action":
				r.Action = true
			default:
				return nil, fmt.Errorf("changelog: %s: unknown mark %q", tag, w)
			}
		}
		if n := len(out); n > 0 && r.Date.After(out[n-1].Date) {
			return nil, fmt.Errorf("changelog: %s is newer than the release above it", tag)
		}
		if slices.ContainsFunc(out, func(o release) bool { return o.Tag == tag }) {
			return nil, fmt.Errorf("changelog: %s is listed twice", tag)
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("changelog: no releases")
	}
	return out, nil
}

// changelogData is what templates/changelog.html reads.
type changelogData struct {
	CSP, Description, Site, Repo, ParityRepo, Root string
	YouTube, X                                     string
	LD                                             ld
	Releases                                       []release
}

func (s *site) renderChangelog() ([]byte, error) {
	url := SiteURL + "/changelog/"
	var buf bytes.Buffer
	err := s.tmpl.ExecuteTemplate(&buf, "changelog.html", changelogData{
		CSP: csp, Description: changelogDescription, Site: SiteURL, Repo: RepoURL, ParityRepo: ParityRepoURL, Root: "../",
		YouTube: YouTubeURL, X: XURL, Releases: s.releases,
		LD: ld{"@context": "https://schema.org", "@graph": []ld{
			{
				"@type": "WebPage", "@id": url + "#page", "name": "Changelog", "description": changelogDescription, "url": url,
				"inLanguage": "en", "dateModified": s.releases[0].Date.Format(time.DateOnly),
				"isPartOf": ld{"@type": "WebSite", "@id": SiteURL + "/#website", "name": "Tungsten", "url": SiteURL + "/"},
			},
			{"@type": "BreadcrumbList", "@id": url + "#breadcrumbs", "itemListElement": []ld{
				{"@type": "ListItem", "position": 1, "name": "Tungsten", "item": SiteURL + "/"},
				{"@type": "ListItem", "position": 2, "name": "Changelog", "item": url},
			}},
		}},
	})
	return buf.Bytes(), err
}
