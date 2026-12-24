package main

import (
	"encoding/json"
	"html"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

var (
	reMeta  = regexp.MustCompile(`<meta (?:name|property)="([^"]+)" content="([^"]*)"`)
	reLD    = regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)
	reCanon = regexp.MustCompile(`<link rel="canonical" href="([^"]+)">`)
)

// Every page has a description of its own, a full link preview and JSON-LD
// that parses and whose static files exist.
func TestEveryPageDescribesItself(t *testing.T) {
	s, err := load()
	if err != nil {
		t.Fatal(err)
	}
	h, err := handler(false)
	if err != nil {
		t.Fatal(err)
	}
	if len(docDescriptions) != len(s.docs.Pages) {
		t.Errorf("%d descriptions for %d docs pages", len(docDescriptions), len(s.docs.Pages))
	}
	types := map[string]string{"/": "Organization WebSite SoftwareApplication SoftwareSourceCode VideoObject"}
	types["/changelog/"] = "WebPage BreadcrumbList"
	types["/blog/"] = "Blog BreadcrumbList"
	paths := []string{"/", "/changelog/", "/blog/"}
	for _, p := range s.docs.Pages {
		path := "/docs/" + p.Slug + "/"
		paths = append(paths, path)
		types[path] = "TechArticle BreadcrumbList"
	}
	for _, p := range s.posts {
		path := "/blog/" + p.Slug + "/"
		paths = append(paths, path)
		types[path] = "BlogPosting BreadcrumbList"
	}
	seen := map[string]string{}
	for _, path := range paths {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		body := rec.Body.String()
		meta := map[string]string{}
		for _, m := range reMeta.FindAllStringSubmatch(body, -1) {
			meta[m[1]] = html.UnescapeString(m[2])
		}
		desc := meta["description"]
		if n := utf8.RuneCountInString(desc); n < 70 || n > 160 {
			t.Errorf("%s: its description is %d characters, want 70 to 160", path, n)
		}
		if other := seen[desc]; other != "" {
			t.Errorf("%s and %s share a description", path, other)
		}
		seen[desc] = path
		for _, name := range []string{"og:site_name", "og:title", "og:description", "og:type", "og:image", "og:image:width", "og:image:height", "og:image:alt", "twitter:image:alt"} {
			if meta[name] == "" {
				t.Errorf("%s has no %s", path, name)
			}
		}
		if meta["twitter:card"] != "summary_large_image" {
			t.Errorf("%s: twitter:card = %q", path, meta["twitter:card"])
		}
		canon := reCanon.FindStringSubmatch(body)
		if canon == nil || canon[1] != SiteURL+path || meta["og:url"] != SiteURL+path {
			t.Errorf("%s: canonical %v, og:url %q", path, canon, meta["og:url"])
		}

		blocks := reLD.FindAllStringSubmatch(body, -1)
		if len(blocks) != 1 {
			t.Fatalf("%s has %d JSON-LD blocks", path, len(blocks))
		}
		var graph struct {
			Context string           `json:"@context"`
			Graph   []map[string]any `json:"@graph"`
		}
		if err := json.Unmarshal([]byte(blocks[0][1]), &graph); err != nil {
			t.Fatalf("%s: JSON-LD: %v\n%s", path, err, blocks[0][1])
		}
		var got []string
		for _, n := range graph.Graph {
			got = append(got, n["@type"].(string))
			for _, v := range n {
				checkStatic(t, s, path, v)
			}
		}
		if graph.Context != "https://schema.org" || strings.Join(got, " ") != types[path] {
			t.Errorf("%s: JSON-LD of %q, want %q", path, got, types[path])
		}
		checkStatic(t, s, path, meta["og:image"])
	}
}

// checkStatic fails when v, or a value inside it, is a static file's address
// that the site does not serve.
func checkStatic(t *testing.T, s *site, page string, v any) {
	t.Helper()
	switch v := v.(type) {
	case map[string]any:
		for _, x := range v {
			checkStatic(t, s, page, x)
		}
	case string:
		rest, ok := strings.CutPrefix(v, SiteURL+"/static/")
		if !ok {
			return
		}
		file, hash, _ := strings.Cut(rest, "?v=")
		if hash == "" || s.version[file] != hash {
			t.Errorf("%s names %s, which is not in static/", page, v)
		}
	}
}

func TestShareImagesHaveTheSizesTheTagsSay(t *testing.T) {
	s, err := load()
	if err != nil {
		t.Fatal(err)
	}
	sizes := map[string]image.Point{
		"img/og.png": {X: 1200, Y: 630}, "brand/icon-512.png": {X: 512, Y: 512}, "brand/apple-touch-icon.png": {X: 180, Y: 180},
	}
	for _, p := range s.posts {
		sizes[p.Share()] = image.Point{X: 1200, Y: 630}
	}
	for file, want := range sizes {
		f, err := s.static.Open(file)
		if err != nil {
			t.Fatal(err)
		}
		c, _, err := image.DecodeConfig(f)
		_ = f.Close()
		if err != nil || c.Width != want.X || c.Height != want.Y {
			t.Errorf("%s is %dx%d (%v), want %v", file, c.Width, c.Height, err, want)
		}
	}
}
