package main

import (
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"
	"unicode/utf8"
)

// Every post renders whole, with nothing of the Markdown left, a title that
// fits a search result and links to pages of the site that exist.
func TestEveryPost(t *testing.T) {
	s, err := load()
	if err != nil {
		t.Fatal(err)
	}
	h, err := handler(false)
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		return rec
	}
	list := get("/blog/").Body.String()
	link := regexp.MustCompile(`<a [^>]*href="([^"]+)"`)
	for _, p := range s.posts {
		if !strings.Contains(list, `<a href="`+p.Slug+`/">`) {
			t.Errorf("/blog/ does not list %s", p.Slug)
		}
		if n := utf8.RuneCountInString(p.SearchTitle); n > 60 {
			t.Errorf("%s: its search-title is %d characters, want 60 at most", p.Slug, n)
		}
		page := get("/blog/" + p.Slug + "/")
		if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "<title>"+p.SearchTitle+" · Tungsten</title>") {
			t.Fatalf("GET %s = %d", p.URL(), page.Code)
		}
		if text := regexp.MustCompile(`(?s)<code>.*?</code>`).ReplaceAllString(string(p.HTML), ""); leftovers.MatchString(text) {
			t.Errorf("%s: unconverted %q", p.Slug, leftovers.FindString(text))
		}
		for _, m := range link.FindAllStringSubmatch(string(p.HTML), -1) {
			to, anchor, _ := strings.Cut(m[1], "#")
			switch {
			case to == "":
				if !strings.Contains(string(p.HTML), `id="`+anchor+`"`) {
					t.Errorf("%s links to a missing heading #%s", p.Slug, anchor)
				}
			case strings.HasPrefix(to, "../../"):
				to = "/" + strings.TrimPrefix(to, "../../")
			case strings.HasPrefix(to, "../"):
				to = "/blog/" + strings.TrimPrefix(to, "../")
			case strings.HasPrefix(to, SiteURL):
				t.Errorf("%s: write %s from where the post is, ../../ or ../", p.Slug, to)
			case !strings.HasPrefix(to, "https://"):
				t.Errorf("%s links to %q", p.Slug, to)
			}
			if strings.HasPrefix(to, "/") {
				if code := get(to).Code; code != http.StatusOK {
					t.Errorf("%s links to %s, which answers %d", p.Slug, m[1], code)
				}
			}
		}
	}
	for path, code := range map[string]int{"/blog": http.StatusMovedPermanently, "/blog/" + blogPosts[0]: http.StatusMovedPermanently, "/blog/nothing/": http.StatusNotFound} {
		if got := get(path).Code; got != code {
			t.Errorf("GET %s = %d, want %d", path, got, code)
		}
	}
	if home := get("/").Body.String(); !strings.Contains(home, `<a href="blog/`+blogPosts[0]+`/">`) {
		t.Error("the home page lacks the newest post")
	}
	if index := get("/llms.txt").Body.String(); !strings.Contains(index, "("+s.posts[0].URL()+"): ") {
		t.Error("llms.txt lacks the newest post")
	}
}

// A feed reader shows a post away from the site, so nothing in it may be
// relative.
func TestFeed(t *testing.T) {
	s, err := load()
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.blogFeed()
	if err != nil {
		t.Fatal(err)
	}
	var feed struct {
		Items []struct {
			Title   string `xml:"title"`
			Link    string `xml:"link"`
			Date    string `xml:"pubDate"`
			Content string `xml:"http://purl.org/rss/1.0/modules/content/ encoded"`
		} `xml:"channel>item"`
	}
	if err := xml.Unmarshal(b, &feed); err != nil {
		t.Fatal(err)
	}
	if len(feed.Items) != len(s.posts) {
		t.Fatalf("%d items for %d posts", len(feed.Items), len(s.posts))
	}
	relative := regexp.MustCompile(`(?:href|src)="[^h][^"]*"`)
	for i, item := range feed.Items {
		p := s.posts[i]
		if item.Title != p.Title || item.Link != p.URL() || item.Date != p.Date.Format(time.RFC1123Z) {
			t.Errorf("item %d = %q %q %q", i, item.Title, item.Link, item.Date)
		}
		if m := relative.FindString(item.Content); m != "" || strings.Contains(item.Content, `class="anchor"`) {
			t.Errorf("%s: the feed has %s, or a heading's own link", p.Slug, m)
		}
	}
	tutorial := (&post{Slug: "x", doc: markdown("## A\n\n[b](../y/) [c](../../docs/z/) [d](#a)")}).feedHTML()
	for _, want := range []string{SiteURL + "/blog/y/", SiteURL + "/docs/z/", SiteURL + "/blog/x/#a", `<h2 id="a">A</h2>`} {
		if !strings.Contains(tutorial, want) {
			t.Errorf("the feed lacks %q:\n%s", want, tutorial)
		}
	}
}

func TestAPostSaysWhatItLacks(t *testing.T) {
	whole := "---\ndate: 2026-12-23\ntopics: Go, Security\nsearch-title: S\ndescription: D: with a colon\nimage: i\nimage-alt: a\ncaption: c\nlead: L\n---\n\n# Title\n\nText.\n"
	p, err := parsePost("x", whole)
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "Title" || p.Description != "D: with a colon" || len(p.Topics) != 2 || p.Minutes != 1 {
		t.Errorf("post = %+v", p)
	}
	for want, src := range map[string]string{
		"has no lead":           strings.Replace(whole, "lead: L\n", "", 1),
		`unknown detail "tag: `: strings.Replace(whole, "lead: L", "lead: L\ntag: y", 1),
		"between two --- lines": "# Title\n\nText.\n",
		"title":                 strings.Replace(whole, "# Title", "Title", 1),
		"cannot parse \"soon\"": strings.Replace(whole, "2026-12-23", "soon", 1),
	} {
		if _, err := parsePost("x", src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want %q", err, want)
		}
	}
	if _, err := loadBlog(fstest.MapFS{"blog/forgotten.md": {Data: []byte(whole)}}, nil); err == nil || !strings.Contains(err.Error(), "not in blogPosts") {
		t.Errorf("a post that is not listed: %v", err)
	}
}

func TestExportWritesTheBlog(t *testing.T) {
	out := filepath.Join(t.TempDir(), "dist")
	if err := export(out); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"blog/index.html", "blog/feed.xml", "blog/" + blogPosts[0] + "/index.html"} {
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(f))); err != nil {
			t.Errorf("export lacks %s", f)
		}
	}
	s, err := load()
	if err != nil {
		t.Fatal(err)
	}
	sitemap, _ := os.ReadFile(filepath.Join(out, "sitemap.xml"))
	if p := s.posts[0]; !strings.Contains(string(sitemap), "<loc>"+p.URL()+"</loc><lastmod>"+p.Date.Format(time.DateOnly)+"</lastmod>") {
		t.Errorf("the sitemap lacks the newest post:\n%s", sitemap)
	}
}
