package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The release the versions page calls current is the panel's newest here,
// so publishing one without the other fails.
func TestTheChangelogHasTheCurrentRelease(t *testing.T) {
	s, err := load()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("docs/versions.md")
	if err != nil {
		t.Fatal(err)
	}
	current := regexp.MustCompile("(?m)^\\| `(admin/v[^`]+)` \\|.*\\| Current \\|").FindStringSubmatch(string(raw))
	if current == nil {
		t.Fatal("docs/versions.md names no current release")
	}
	for _, r := range s.releases {
		if r.Product == "Panel" {
			if r.Tag != current[1] {
				t.Errorf("the changelog's newest panel release is %s, the versions page's %s", r.Tag, current[1])
			}
			break
		}
	}
}

// A plugin's page and its README name the oldest panel it needs, as the
// versions page does.
func TestPluginsNeedThePanelTheVersionsPageNames(t *testing.T) {
	read := func(path string) string {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	pages, err := filepath.Glob("docs/*.md")
	if err != nil {
		t.Fatal(err)
	}
	needs, checked := regexp.MustCompile("[Nn]eeds the (?:admin )?panel (?:at )?`v0\\.1\\.0-([^`]+)`"), 0
	for _, row := range regexp.MustCompile("(?m)^\\| [^|]+ \\| `plugins/([a-z]+)/v[^`]+` \\| `([^`]+)` \\|").FindAllStringSubmatch(read("docs/versions.md"), -1) {
		install := regexp.MustCompile(`(?m)^go get \S+/plugins/` + row[1] + `\s*$`)
		for _, path := range append([]string{"../plugins/" + row[1] + "/README.md"}, pages...) {
			text := read(path)
			if path != "../plugins/"+row[1]+"/README.md" && !install.MatchString(text) {
				continue
			}
			for _, m := range needs.FindAllStringSubmatch(text, -1) {
				checked++
				if m[1] != row[2] {
					t.Errorf("%s says the %s plugin needs %s, docs/versions.md %s", path, row[1], m[1], row[2])
				}
			}
		}
	}
	if checked < 4 {
		t.Errorf("only %d places name the panel a plugin needs: has their wording changed?", checked)
	}
}

// CHANGELOG.md has a part for each release the page lists, in its order and
// with its day: scripts/apidiff.sh reads what is new since a release there.
func TestTheRepositorysChangelogHasTheSameReleases(t *testing.T) {
	page, err := os.ReadFile("changelog.md")
	if err != nil {
		t.Fatal(err)
	}
	full, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	var listed, kept []string
	for _, m := range regexp.MustCompile(`(?m)^## (\S+)\r?\n(\d{4}-\d\d-\d\d)`).FindAllStringSubmatch(string(page), -1) {
		listed = append(listed, m[1]+" ("+m[2]+")")
	}
	for _, m := range regexp.MustCompile(`(?m)^## (\S+ \(\d{4}-\d\d-\d\d\))`).FindAllStringSubmatch(string(full), -1) {
		kept = append(kept, m[1])
	}
	if len(listed) == 0 || !slices.Equal(listed, kept) {
		t.Errorf("the page lists\n%s\nCHANGELOG.md has\n%s", strings.Join(listed, "\n"), strings.Join(kept, "\n"))
	}
}

// Every release has something to say, no Markdown is left over, and links
// into the docs point at a page and a heading that exist.
func TestTheChangelogPage(t *testing.T) {
	s, err := load()
	if err != nil {
		t.Fatal(err)
	}
	h, err := handler(false)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/changelog/", nil))
	body := rec.Body.String()
	ids := map[string]bool{}
	for _, r := range s.releases {
		if ids[r.ID] {
			t.Errorf("two releases have the anchor %s", r.ID)
		}
		ids[r.ID] = true
		if strings.TrimSpace(string(r.HTML)) == "" {
			t.Errorf("%s says nothing", r.Tag)
		}
		if !strings.Contains(body, `id="`+r.ID+`"`) || !strings.Contains(body, r.URL()) {
			t.Errorf("the page lacks %s", r.Tag)
		}
		text := regexp.MustCompile(`(?s)<code>.*?</code>`).ReplaceAllString(string(r.HTML), "")
		if m := leftovers.FindString(text); m != "" {
			t.Errorf("%s: unconverted %q", r.Tag, m)
		}
		for _, m := range regexp.MustCompile(`href="/docs/([a-z-]+)/(?:#([a-z0-9-]+))?"`).FindAllStringSubmatch(string(r.HTML), -1) {
			to := s.docs.bySlug[m[1]]
			if to == nil || m[2] != "" && !strings.Contains(string(to.HTML), `id="`+m[2]+`"`) {
				t.Errorf("%s links to %s, which does not exist", r.Tag, m[0])
			}
		}
	}
}

// Every page's footer leads to the changelog, YouTube and X.
func TestEveryFooterHasTheSameLinks(t *testing.T) {
	h, err := handler(false)
	if err != nil {
		t.Fatal(err)
	}
	for path, root := range map[string]string{"/": "", "/docs/introduction/": "../../", "/changelog/": "../"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		_, footer, _ := strings.Cut(rec.Body.String(), `<footer class="footer">`)
		for _, want := range []string{YouTubeURL, XURL, root + "changelog/", root + "docs/"} {
			if !strings.Contains(footer, `href="`+want+`"`) {
				t.Errorf("%s: its footer has no link to %s", path, want)
			}
		}
	}
}

// The README names the Laravel for Go version the panel is built against,
// in its badge and in its text.
func TestTheReadmeNamesTheFrameworkVersion(t *testing.T) {
	mod, err := os.ReadFile("../admin/go.mod")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`go\.laravel\.com v(\d+\.\d+)\.\d+`).FindSubmatch(mod)
	if m == nil {
		t.Fatal("admin/go.mod does not name go.laravel.com")
	}
	readme, err := os.ReadFile("../README.md")
	if err != nil {
		t.Fatal(err)
	}
	full, minor := strings.TrimPrefix(string(m[0]), "go.laravel.com "), string(m[1])
	for _, want := range []string{"tested with " + full, "Laravel%20for%20Go-v" + minor + "-"} {
		if !strings.Contains(string(readme), want) {
			t.Errorf("README.md does not say %q", want)
		}
	}
}
