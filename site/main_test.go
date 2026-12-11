package main

import (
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
		modulePath() + "/admin/cmd/install@latest",
		"3.8×", "394", "461", "46&nbsp;MB",
		"Windows is not where either would run in production",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page is missing %q", want)
		}
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") {
		t.Errorf("CSP header = %q", csp)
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
	for _, f := range []string{"index.html", "static/css/site.css", "static/js/site.js", "static/img/list-light.webp", "static/fonts/ibm-plex-sans-latin.woff2"} {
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
