package admin_test

import (
	"regexp"
	"strings"
	"testing"
)

func TestAssetsAreCompressedAndCachedByVersion(t *testing.T) {
	client := newApp(t, allow)
	shell := client.Get("/admin").AssertOK().Body
	m := regexp.MustCompile(`src="(/admin/_assets/app\.js\?v=[0-9a-f]+)"`).FindStringSubmatch(shell)
	if m == nil {
		t.Fatalf("no versioned script in the shell: %s", shell)
	}

	br := client.WithHeader("Accept-Encoding", "gzip, deflate, br").Get(m[1]).AssertOK()
	if br.Header.Get("Content-Encoding") != "br" || br.Header.Get("Cache-Control") != "public, max-age=31536000, immutable" {
		t.Errorf("versioned script: encoding %q, cache %q", br.Header.Get("Content-Encoding"), br.Header.Get("Cache-Control"))
	}
	gz := client.WithHeader("Accept-Encoding", "gzip").Get(m[1]).AssertOK()
	if gz.Header.Get("Content-Encoding") != "gzip" {
		t.Errorf("gzip-only client got %q", gz.Header.Get("Content-Encoding"))
	}
	plain := client.WithHeader("Accept-Encoding", "").Get(m[1]).AssertOK()
	if plain.Header.Get("Content-Encoding") != "" || len(plain.Body) <= len(br.Body) {
		t.Errorf("a client without compression got %q, %d bytes", plain.Header.Get("Content-Encoding"), len(plain.Body))
	}

	// An old or missing version is checked again, so a deploy shows at once.
	if got := client.Get("/admin/_assets/app.js?v=old").Header.Get("Cache-Control"); got != "no-cache" {
		t.Errorf("stale version cached: %q", got)
	}
	client.Get("/admin/_assets/nope.js").AssertNotFound()
	// Fonts carry their hash in the name: cached for good, no version needed.
	font := regexp.MustCompile(`assets/ibm-plex-sans-latin-[A-Za-z0-9_-]{8}\.woff2`).FindString(client.Get("/admin/_assets/style.css").Body)
	if font == "" {
		t.Fatal("no hashed font in the stylesheet")
	}
	if got := client.Get("/admin/_assets/" + font).AssertOK().Header.Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("font cache = %q", got)
	}

	// An unversioned request revalidates with its ETag.
	etag := client.Get("/admin/_assets/app.js").Header.Get("ETag")
	if code := client.WithHeader("If-None-Match", etag).Get("/admin/_assets/app.js").Status; code != 304 {
		t.Errorf("revalidation answered %d", code)
	}
}

func TestShellCarriesTheSchemaForSignedInUsers(t *testing.T) {
	client := newApp(t, allow)
	client.Get("/admin").AssertOK().AssertSee(`data-boot="{&#34;schema&#34;:{&#34;brand&#34;:&#34;Directory&#34;`)
}

func TestListPageCarriesItsFirstAnswer(t *testing.T) {
	client := newApp(t, allow)
	seed(t, client, 30)

	page := client.Get("/admin/r/companies?search=Company%201&sort=name").AssertOK().Body
	for _, want := range []string{
		`&#34;list&#34;:{&#34;slug&#34;:&#34;companies&#34;`,
		`&#34;search&#34;:&#34;Company 1&#34;`,
		`&#34;per_page&#34;:&#34;25&#34;`,
		`&#34;total&#34;:10`, // Company 10–19
	} {
		if !strings.Contains(page, want) {
			t.Errorf("list page lacks %s", want)
		}
	}
	// A record's page and an unknown resource carry no list.
	for _, url := range []string{"/admin/r/companies/1", "/admin/r/nope", "/admin"} {
		if strings.Contains(client.Get(url).Body, "&#34;list&#34;:") {
			t.Errorf("%s carries a list", url)
		}
	}
}
