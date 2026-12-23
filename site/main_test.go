package main

import (
	"html"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPageRendersEveryClaimSection(t *testing.T) {
	h, err := handler(false)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="panel"`, `id="speed"`, `id="deploy"`, `id="security"`, `id="parity"`, `id="start"`,
		modulePath() + "/admin/cmd/install",
		"10×", "148", "159", "74&nbsp;MB", "Filament 4.17 on Octane",
		"read the ratios rather than the milliseconds",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page is missing %q", want)
		}
	}
	if !strings.Contains(body, "<body><!--email_off-->") || !strings.Contains(body, "<!--/email_off--></body>") {
		t.Error("Cloudflare would hide the page's commands and addresses from crawlers")
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") {
		t.Errorf("CSP header = %q", csp)
	}
}

// The home page gives an agent the text of the Installation page, whole and
// with the package's address in it.
func TestTheAgentsInstallTextIsOnBothPages(t *testing.T) {
	h, err := handler(false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(agentPrompt, "Install the Tungsten") || !strings.HasSuffix(agentPrompt, "panel's address.") ||
		!strings.Contains(agentPrompt, "go get "+modulePath()+"/admin@latest") || strings.Contains(agentPrompt, "{{") {
		t.Fatalf("the text for an agent is %q", agentPrompt)
	}
	for _, page := range []string{"/", "/docs/installation/"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", page, nil))
		if !strings.Contains(html.UnescapeString(rec.Body.String()), "<code>"+agentPrompt+"</code>") {
			t.Errorf("%s does not show the text whole", page)
		}
	}
}

func TestAssetsAreServedWithVersions(t *testing.T) {
	h, err := handler(false)
	if err != nil {
		t.Fatal(err)
	}
	s, err := load()
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/static/css/site.css?v="+s.version["css/site.css"], nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("site.css: %d %q", rec.Code, rec.Header().Get("Cache-Control"))
	}
}

func TestExportWritesAStaticSite(t *testing.T) {
	out := filepath.Join(t.TempDir(), "dist")
	if err := export(out); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"index.html", "static/css/site.css", "static/js/site.js", "static/img/list-light.webp", "static/fonts/ibm-plex-sans-latin.woff2", "static/img/og.png", "robots.txt", "sitemap.xml", "404.html"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(f))); err != nil {
			t.Errorf("export is missing %s", f)
		}
	}
	f, err := os.Open(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b, _ := io.ReadAll(f)
	if strings.Contains(string(b), `="/static/`) {
		t.Error("exported page uses root-absolute asset paths; static hosts in a subfolder would break")
	}
	sitemap, _ := os.ReadFile(filepath.Join(out, "sitemap.xml"))
	if !strings.Contains(string(sitemap), "<loc>"+SiteURL+"/docs/production/</loc>") {
		t.Errorf("sitemap lacks the docs:\n%s", sitemap)
	}
	themes, _ := os.ReadFile(filepath.Join(out, "docs", "themes", "index.html"))
	if !strings.Contains(string(themes), `src="../../static/img/themes/appearance.webp?v=`) {
		t.Error("the themes page does not show its versioned screenshot")
	}
}

func TestExportRefusesTheCurrentFolder(t *testing.T) {
	if err := export("."); err == nil {
		t.Error("export . should be refused")
	}
}

func TestHighlightEscapes(t *testing.T) {
	got := string(highlight("go", `x := "<b>" // <i>`))
	if strings.Contains(got, "<b>") || strings.Contains(got, "<i>") {
		t.Errorf("not escaped: %s", got)
	}
}
