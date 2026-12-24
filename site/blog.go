package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The blog, /blog/ and /blog/<post>/: blog/*.md, newest first. A post starts
// with what it says about itself between two "---" lines:
//
//	date: 2026-12-23
//	topics: Go, Security
//	search-title: What a search result shows, in up to 60 characters
//	description: The line under it, in 70 to 160
//	image: ipv6-network          (static/img/blog/ipv6-network.webp, and -og.jpg for link previews)
//	image-alt: What the picture shows
//	caption: The line under the picture
//	lead: The sentence or two under the title

// blogPosts is the order posts are listed in, newest first.
var blogPosts = []string{
	"ai-or-ready-made-admin-panel",
	"who-should-use-tungsten",
	"date-filter-timezone-bug",
	"ipv6-rate-limiter-go",
	"laravel-go-admin-panel-tutorial",
	"go-optional-interface-never-called",
}

const (
	blogTitle       = "Blog"
	blogDescription = "Bugs, fixes and how-tos from building the Tungsten admin panel in Go: permissions, rate limits, time zones and testing, with code you can run."
	// Author writes the posts.
	Author = "DadModeCoding"
)

// post is one post of the blog.
type post struct {
	Slug        string
	Date        time.Time
	Topics      []string
	SearchTitle string // the <title>, for search results; Title is the headline
	Description string
	Lead        string
	Image       string // its name in static/img/blog/, without an extension
	ImageAlt    string
	Caption     string
	ImageW      int
	ImageH      int
	Minutes     int // to read it
	doc
}

// URL is the post's address.
func (p *post) URL() string { return SiteURL + "/blog/" + p.Slug + "/" }

// Cover and Share are its picture on the page and in link previews.
func (p *post) Cover() string { return "img/blog/" + p.Image + ".webp" }
func (p *post) Share() string { return "img/blog/" + p.Image + "-og.jpg" }

func loadBlog(files fs.FS, version map[string]string) ([]*post, error) {
	written, err := fs.Glob(files, "blog/*.md")
	if err != nil {
		return nil, err
	}
	for _, f := range written {
		if slug := strings.TrimSuffix(path.Base(f), ".md"); !slices.Contains(blogPosts, slug) {
			return nil, fmt.Errorf("blog: %s is not in blogPosts", f)
		}
	}
	var out []*post
	for _, slug := range blogPosts {
		raw, err := fs.ReadFile(files, "blog/"+slug+".md")
		if err != nil {
			return nil, fmt.Errorf("blog: %w", err)
		}
		p, err := parsePost(slug, string(raw))
		if err != nil {
			return nil, err
		}
		if p.HTML, err = placeImages(files, version, p.HTML, "blog/"+slug+".md"); err != nil {
			return nil, err
		}
		for _, f := range []string{p.Cover(), p.Share()} {
			if version[f] == "" {
				return nil, fmt.Errorf("blog: %s: static/%s is missing", slug, f)
			}
		}
		b, err := fs.ReadFile(files, "static/"+p.Cover())
		if err != nil {
			return nil, err
		}
		if p.ImageW, p.ImageH, err = webpSize(b); err != nil {
			return nil, fmt.Errorf("blog: %s: %w", p.Cover(), err)
		}
		if n := len(out); n > 0 && p.Date.After(out[n-1].Date) {
			return nil, fmt.Errorf("blog: %s is newer than the post above it", slug)
		}
		out = append(out, p)
	}
	return out, nil
}

func parsePost(slug, src string) (*post, error) {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	rest, ok := strings.CutPrefix(src, "---\n")
	head, body, found := strings.Cut(rest, "\n---\n")
	if !ok || !found {
		return nil, fmt.Errorf("blog: %s does not start with its details between two --- lines", slug)
	}
	p := &post{Slug: slug}
	var date, topics string
	keys := map[string]*string{
		"date": &date, "topics": &topics, "search-title": &p.SearchTitle, "description": &p.Description, "lead": &p.Lead,
		"image": &p.Image, "image-alt": &p.ImageAlt, "caption": &p.Caption,
	}
	for line := range strings.SplitSeq(head, "\n") {
		key, value, _ := strings.Cut(line, ": ")
		if keys[key] == nil {
			return nil, fmt.Errorf("blog: %s: unknown detail %q", slug, line)
		}
		*keys[key] = strings.TrimSpace(value)
	}
	for key, value := range keys {
		if *value == "" {
			return nil, fmt.Errorf("blog: %s has no %s", slug, key)
		}
	}
	var err error
	if p.Date, err = time.Parse(time.DateOnly, date); err != nil {
		return nil, fmt.Errorf("blog: %s: %w", slug, err)
	}
	p.Topics = strings.Split(topics, ", ")
	p.doc = markdown(body)
	if p.Title == "" {
		return nil, fmt.Errorf("blog: %s has no \"# \" title", slug)
	}
	p.Minutes = max(1, (len(strings.Fields(body))+110)/220)
	return p, nil
}

// blogData is what templates/blog.html reads: the list when Post is nil,
// else that post.
type blogData struct {
	CSP, Site, Repo, ParityRepo, Root string
	YouTube, X, Author                string
	Title, Heading, Description, URL  string
	OGType, Image, ImageAlt           string
	LD                                ld
	Posts                             []*post
	Post, Newer, Older                *post
}

func (s *site) blogPage(root string) blogData {
	return blogData{
		CSP: csp, Site: SiteURL, Repo: RepoURL, ParityRepo: ParityRepoURL, Root: root, YouTube: YouTubeURL, X: XURL, Author: Author, Posts: s.posts,
	}
}

func (s *site) renderBlog() ([]byte, error) {
	d := s.blogPage("../")
	d.Title, d.Heading, d.Description, d.URL = blogTitle, blogTitle, blogDescription, SiteURL+"/blog/"
	d.OGType, d.Image = "website", "img/og.png"
	d.ImageAlt = "Tungsten, the admin panel for Laravel for Go, beside a list of records in the panel"
	d.LD = s.blogLD()
	var buf bytes.Buffer
	err := s.tmpl.ExecuteTemplate(&buf, "blog.html", d)
	return buf.Bytes(), err
}

func (s *site) renderPost(slug string) ([]byte, error) {
	i := slices.IndexFunc(s.posts, func(p *post) bool { return p.Slug == slug })
	if i < 0 {
		return nil, fmt.Errorf("blog: no post %q", slug)
	}
	p := s.posts[i]
	d := s.blogPage("../../")
	d.Title, d.Heading, d.Description, d.URL = p.SearchTitle, p.Title, p.Description, p.URL()
	d.OGType, d.Image, d.ImageAlt = "article", p.Share(), p.ImageAlt
	d.Post, d.LD = p, s.postLD(p)
	if i > 0 {
		d.Newer = s.posts[i-1]
	}
	if i+1 < len(s.posts) {
		d.Older = s.posts[i+1]
	}
	var buf bytes.Buffer
	err := s.tmpl.ExecuteTemplate(&buf, "blog.html", d)
	return buf.Bytes(), err
}

// The feed, /blog/feed.xml: RSS 2.0 with each post whole.
type rss struct {
	XMLName xml.Name `xml:"rss"`
	Version string   `xml:"version,attr"`
	Atom    string   `xml:"xmlns:atom,attr"`
	Content string   `xml:"xmlns:content,attr"`
	Channel rssChannel
}

type rssChannel struct {
	XMLName     xml.Name  `xml:"channel"`
	Title       string    `xml:"title"`
	Link        string    `xml:"link"`
	Description string    `xml:"description"`
	Language    string    `xml:"language"`
	Self        rssSelf   `xml:"atom:link"`
	Items       []rssItem `xml:"item"`
}

type rssSelf struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
	Type string `xml:"type,attr"`
}

type rssItem struct {
	Title       string   `xml:"title"`
	Link        string   `xml:"link"`
	GUID        string   `xml:"guid"`
	PubDate     string   `xml:"pubDate"`
	Categories  []string `xml:"category"`
	Description string   `xml:"description"`
	Content     string   `xml:"content:encoded"`
}

func (s *site) blogFeed() ([]byte, error) {
	url := SiteURL + "/blog/"
	feed := rss{Version: "2.0", Atom: "http://www.w3.org/2005/Atom", Content: "http://purl.org/rss/1.0/modules/content/", Channel: rssChannel{
		Title: "Tungsten blog", Link: url, Description: blogDescription, Language: "en",
		Self: rssSelf{Href: url + "feed.xml", Rel: "self", Type: "application/rss+xml"},
	}}
	for _, p := range s.posts {
		cover := `<p><img src="` + s.absolute(p.Cover()) + `" alt="` + template.HTMLEscapeString(p.ImageAlt) + `"></p>` + "\n"
		feed.Channel.Items = append(feed.Channel.Items, rssItem{
			Title: p.Title, Link: p.URL(), GUID: p.URL(), PubDate: p.Date.Format(time.RFC1123Z), Categories: p.Topics,
			Description: p.Description, Content: cover + p.feedHTML(),
		})
	}
	b, err := xml.MarshalIndent(feed, "", "  ")
	return append([]byte(xml.Header), append(b, '\n')...), err
}

var (
	reAnchor  = regexp.MustCompile(`<a class="anchor"[^>]*>#</a>`)
	reAddress = regexp.MustCompile(`(href|src)="(#|(?:\.\./)+)`)
)

// feedHTML is the post for a feed reader, which shows it away from the site:
// whole addresses, and no link beside each heading.
func (p *post) feedHTML() string {
	html := reAnchor.ReplaceAllString(string(p.HTML), "")
	return reAddress.ReplaceAllStringFunc(html, func(m string) string {
		attr, to, _ := strings.Cut(m, `="`)
		switch to {
		case "#":
			to = p.URL() + "#"
		case "../":
			to = SiteURL + "/blog/"
		default:
			to = SiteURL + "/"
		}
		return attr + `="` + to
	})
}

func (s *site) blogLD() ld {
	url := SiteURL + "/blog/"
	var posts []ld
	for _, p := range s.posts {
		posts = append(posts, ld{"@type": "BlogPosting", "@id": p.URL() + "#article", "headline": p.Title, "url": p.URL(), "datePublished": p.Date.Format(time.DateOnly)})
	}
	return ld{"@context": "https://schema.org", "@graph": []ld{
		{
			"@type": "Blog", "@id": url + "#blog", "name": "Tungsten blog", "description": blogDescription, "url": url, "inLanguage": "en",
			"publisher": orgLD(), "blogPost": posts,
		},
		{"@type": "BreadcrumbList", "@id": url + "#breadcrumbs", "itemListElement": []ld{
			{"@type": "ListItem", "position": 1, "name": "Tungsten", "item": SiteURL + "/"},
			{"@type": "ListItem", "position": 2, "name": blogTitle, "item": url},
		}},
	}}
}

func (s *site) postLD(p *post) ld {
	return ld{"@context": "https://schema.org", "@graph": []ld{
		{
			"@type": "BlogPosting", "@id": p.URL() + "#article", "headline": p.Title, "description": p.Description, "url": p.URL(), "mainEntityOfPage": p.URL(),
			"datePublished": p.Date.Format(time.DateOnly), "inLanguage": "en", "keywords": strings.Join(p.Topics, ", "),
			"image": s.absolute(p.Share()), "author": ld{"@type": "Person", "name": Author, "url": XURL}, "publisher": orgLD(),
			"isPartOf": ld{"@type": "Blog", "@id": SiteURL + "/blog/#blog", "name": "Tungsten blog", "url": SiteURL + "/blog/"},
		},
		{"@type": "BreadcrumbList", "@id": p.URL() + "#breadcrumbs", "itemListElement": []ld{
			{"@type": "ListItem", "position": 1, "name": "Tungsten", "item": SiteURL + "/"},
			{"@type": "ListItem", "position": 2, "name": blogTitle, "item": SiteURL + "/blog/"},
			{"@type": "ListItem", "position": 3, "name": p.Title, "item": p.URL()},
		}},
	}}
}

// exportBlog writes the list, each post and the feed to dir.
func (s *site) exportBlog(dir string) error {
	write := func(name string, b []byte, err error) error {
		if err != nil {
			return err
		}
		name = filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			return err
		}
		return os.WriteFile(name, b, 0o644)
	}
	page, err := s.renderBlog()
	if err := write("index.html", page, err); err != nil {
		return err
	}
	for _, p := range s.posts {
		page, err := s.renderPost(p.Slug)
		if err := write(p.Slug+"/index.html", page, err); err != nil {
			return err
		}
	}
	feed, err := s.blogFeed()
	return write("feed.xml", feed, err)
}
