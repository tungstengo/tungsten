// Command site is the landing page for Tungsten and parity. The page, its CSS,
// script, fonts and screenshots are embedded, so the whole site is this one
// binary:
//
//	go run .                    # serve on http://127.0.0.1:8090
//	go run . -addr :8080        # another address
//	go run . -dev               # read files from disk on each request
//	go run . export             # write static files to ./dist
//	go run . export -out public # or elsewhere
//	go run . module-docs        # the docs as Markdown in ../admin/docs
//
// The docs are docs/*.md, in the order docs.go lists them, at /docs/. The
// blog is blog/*.md, in the order blog.go lists them, at /blog/.
package main

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

//go:embed templates static docs blog changelog.md
var embedded embed.FS

// files is where the page is read from: the embedded copy, or the folder
// itself with -dev.
var files fs.FS = embedded

func main() {
	log.SetFlags(0)
	if len(os.Args) > 1 && os.Args[1] == "export" {
		fl := flag.NewFlagSet("export", flag.ExitOnError)
		out := fl.String("out", "dist", "folder to write the static site to")
		_ = fl.Parse(os.Args[2:])
		if err := export(*out); err != nil {
			log.Fatal(err)
		}
		log.Printf("wrote %s", *out)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "module-docs" {
		// The docs as Markdown files in the panel's module (moduledocs.go).
		files = os.DirFS(".")
		s, err := load()
		if err != nil {
			log.Fatal(err)
		}
		if err := writeModuleDocs(s.docs, moduleDocsDir); err != nil {
			log.Fatal(err)
		}
		log.Printf("wrote %s", moduleDocsDir)
		return
	}
	addr := flag.String("addr", "127.0.0.1:8090", "address to serve on")
	dev := flag.Bool("dev", false, "read templates and static files from disk on every request (run in site/)")
	flag.Parse()
	if *dev {
		files = os.DirFS(".")
	}
	h, err := handler(*dev)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("serving on http://%s", strings.Replace(*addr, "0.0.0.0", "127.0.0.1", 1))
	srv := &http.Server{Addr: *addr, Handler: h, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(srv.ListenAndServe())
}

// csp is sent as a header by the server and repeated in a meta tag for static
// hosts. No inline code: the page practises what the panel does. The docs'
// one inline block is speculation rules, JSON that has a browser prepare
// the page a reader points at, and 'inline-speculation-rules' allows only
// that. Cloudflare, which hosts the site, adds its cookieless visit counter
// to each page: its script and the address it reports to are the only others.
const csp = "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self' 'inline-speculation-rules' https://static.cloudflareinsights.com; connect-src 'self' https://cloudflareinsights.com; font-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'"

// site holds the parsed templates, the docs and the content hashes of
// static files.
type site struct {
	tmpl     *template.Template
	static   fs.FS
	version  map[string]string
	docs     *docSet
	releases []release
	posts    []*post
}

func load() (*site, error) {
	static, err := fs.Sub(files, "static")
	if err != nil {
		return nil, err
	}
	s := &site{static: static, version: map[string]string{}}
	err = fs.WalkDir(static, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(static, p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		s.version[p] = hex.EncodeToString(sum[:4])
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.tmpl, err = template.New("index.html").Funcs(template.FuncMap{
		"asset": func(p string) (string, error) {
			v, ok := s.version[p]
			if !ok {
				return "", fmt.Errorf("asset %q is not in static/", p)
			}
			return "static/" + p + "?v=" + v, nil
		},
		// Cloudflare hides text that looks like an email from crawlers:
		// "[email protected]" for admin@v0.1.0 in a command. Between these
		// comments, which html/template would drop, it leaves it alone.
		"emailOff": func() template.HTML { return "<!--email_off-->" },
		"emailOn":  func() template.HTML { return "<!--/email_off-->" },
		"hl":       highlight,
		"pct":      func(v, max float64) string { return fmt.Sprintf("%.1f", v/max*100) },
		"num":      func(v float64) string { return fmt.Sprintf("%g", v) },
		"ratio":    func(a, b float64) string { return fmt.Sprintf("%.1f", b/a) },
	}).ParseFS(files, "templates/index.html", "templates/docs.html", "templates/changelog.html", "templates/blog.html", "templates/footer.html")
	if err != nil {
		return nil, err
	}
	if s.releases, err = loadChangelog(files); err != nil {
		return nil, err
	}
	if s.posts, err = loadBlog(files, s.version); err != nil {
		return nil, err
	}
	s.docs, err = loadDocs(files, s.version)
	return s, err
}

// data is what the template reads.
type data struct {
	CSP         string
	Description string
	LD          ld // the page's JSON-LD
	Site        string
	Repo        string
	ParityRepo  string
	YouTube, X  string
	Root        string // from the page to the site's root: ""
	Module      string
	Year        int
	Bench       []BenchRow
	BenchMax    float64
	Threats     []Threat
	Tour        []Tour
	Plugins     []Tour
	HeroCode    string
	InstallCode string
	BootCode    string
	DemoCode    string
	NewAppCode  string
	// AgentPrompt is the text for an AI agent on the docs' Installation page.
	AgentPrompt   string
	CSPHeaders    string
	ParityRun     string
	ParityInstall string
	// Latest is the current release of the panel and LaravelGo the
	// Laravel for Go it runs on, from the docs' table of versions, so the
	// homepage never shows an old one.
	Latest    string
	LaravelGo string
	Posts     []*post // the newest ones
}

func pageData() data {
	max := 0.0
	for _, r := range bench {
		max = maxf(max, maxf(r.Ours, r.Theirs))
	}
	return data{
		CSP: csp, Description: homeDescription, Site: SiteURL, Repo: RepoURL, ParityRepo: ParityRepoURL, YouTube: YouTubeURL, X: XURL, Module: modulePath(), Year: time.Now().Year(),
		Bench: bench, BenchMax: max, Threats: threats, Tour: tour, Plugins: plugins,
		HeroCode: heroCode, InstallCode: installCode(), BootCode: bootCode, DemoCode: demoCode, NewAppCode: newAppCode, AgentPrompt: agentPrompt,
		CSPHeaders: cspHeaders, ParityRun: parityRun, ParityInstall: parityInstall(),
		Latest: latest.panel, LaravelGo: latest.laravelGo,
	}
}

// latest is the row of docs/versions.md marked Current, read at startup.
var latest = func() (v struct{ panel, laravelGo string }) {
	raw, err := fs.ReadFile(files, "docs/versions.md")
	if err != nil {
		return v
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		cells := strings.Split(line, "|")
		if len(cells) > 3 && strings.Contains(line, "| Current |") && strings.Contains(cells[1], "admin/") {
			v.panel = strings.TrimPrefix(strings.Trim(strings.TrimSpace(cells[1]), "`"), "admin/")
			v.laravelGo = strings.TrimSpace(cells[2])
			return v
		}
	}
	return v
}()

// agentPrompt is the one ```text block of docs/installation.md, so the two
// pages give an agent the same text.
var agentPrompt = func() string {
	raw, err := fs.ReadFile(files, "docs/installation.md")
	if err != nil {
		return ""
	}
	_, rest, _ := strings.Cut(string(raw), "```text\n")
	text, _, _ := strings.Cut(rest, "\n```")
	return fillPlaceholders(text)
}()

func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func (s *site) render() ([]byte, error) {
	var buf bytes.Buffer
	d := pageData()
	d.LD = s.homeLD()
	d.Posts = s.posts[:min(3, len(s.posts))]
	err := s.tmpl.Execute(&buf, d)
	return buf.Bytes(), err
}

func handler(dev bool) (http.Handler, error) {
	s, err := load()
	if err != nil {
		return nil, err
	}
	page, err := s.render()
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	assets := http.StripPrefix("/static/", http.FileServerFS(s.static))
	mux.Handle("GET /static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if dev {
			w.Header().Set("Cache-Control", "no-store")
			http.StripPrefix("/static/", http.FileServerFS(must(fs.Sub(files, "static")))).ServeHTTP(w, r)
			return
		}
		if r.URL.Query().Get("v") != "" {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		assets.ServeHTTP(w, r)
	}))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		page := page
		if dev {
			s2, err := load()
			if err == nil {
				page, err = s2.render()
			}
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(page)
	})
	// The docs: /docs/ is the first page, /docs/<page>/ a page.
	current := func() (*site, error) {
		if dev {
			return load()
		}
		return s, nil
	}
	mux.HandleFunc("GET /docs/{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/docs/"+s.docs.Pages[0].Slug+"/", http.StatusFound)
	})
	mux.HandleFunc("GET /docs/{page}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/docs/"+r.PathValue("page")+"/", http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /docs/{page}/{$}", func(w http.ResponseWriter, r *http.Request) {
		cur, err := current()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if cur.docs.bySlug[r.PathValue("page")] == nil {
			http.NotFound(w, r)
			return
		}
		page, err := cur.renderDoc(cur.docs, r.PathValue("page"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /changelog", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/changelog/", http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /changelog/{$}", func(w http.ResponseWriter, r *http.Request) {
		cur, err := current()
		var page []byte
		if err == nil {
			page, err = cur.renderChangelog()
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(page)
	})
	// The blog: /blog/ lists the posts, /blog/<post>/ is one.
	blog := func(contentType string, render func(s *site, r *http.Request) ([]byte, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			cur, err := current()
			var page []byte
			if err == nil {
				page, err = render(cur, r)
			}
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", contentType)
			w.Header().Set("Cache-Control", "no-cache")
			_, _ = w.Write(page)
		}
	}
	mux.HandleFunc("GET /blog", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/blog/", http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /blog/{$}", blog("text/html; charset=utf-8", func(s *site, _ *http.Request) ([]byte, error) { return s.renderBlog() }))
	mux.HandleFunc("GET /blog/feed.xml", blog("application/xml; charset=utf-8", func(s *site, _ *http.Request) ([]byte, error) { return s.blogFeed() }))
	mux.HandleFunc("GET /blog/{post}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/blog/"+r.PathValue("post")+"/", http.StatusMovedPermanently)
	})
	post := blog("text/html; charset=utf-8", func(s *site, r *http.Request) ([]byte, error) { return s.renderPost(r.PathValue("post")) })
	mux.HandleFunc("GET /blog/{post}/{$}", func(w http.ResponseWriter, r *http.Request) {
		if !slices.Contains(blogPosts, r.PathValue("post")) {
			http.NotFound(w, r)
			return
		}
		post(w, r)
	})
	mux.HandleFunc("GET /docs/search.json", func(w http.ResponseWriter, r *http.Request) {
		cur, err := current()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(cur.docs.searchIndex())
	})
	mux.HandleFunc("GET /llms-full.txt", func(w http.ResponseWriter, r *http.Request) {
		cur, err := current()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(cur.docs.llmsFull())
	})
	mux.HandleFunc("GET /llms.txt", func(w http.ResponseWriter, r *http.Request) {
		cur, err := current()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(cur.llmsIndex())
	})
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/static/brand/icon.svg", http.StatusMovedPermanently)
	})
	return headers(mux), nil
}

// headers adds the security headers to every answer.
func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp+"; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

// export writes index.html, the docs, the blog, llms.txt, llms-full.txt and the
// static files to out, for any static host.
func export(out string) error {
	s, err := load()
	if err != nil {
		return err
	}
	page, err := s.render()
	if err != nil {
		return err
	}
	if out == "" || out == "." || out == "/" {
		return errors.New("export: give a folder of its own with -out")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "index.html"), page, 0o644); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(out, "docs"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "docs", "index.html"), docsRedirect(s.docs.Pages[0].Slug), 0o644); err != nil {
		return err
	}
	// Cloudflare Pages answers these itself, as the dev server does, so /docs/
	// goes straight to the first page instead of showing the bare
	// docs/index.html (kept for hosts that read no _redirects) for a moment.
	first := "/docs/" + s.docs.Pages[0].Slug + "/"
	redirects := "/docs " + first + " 302\n/docs/ " + first + " 302\n"
	if err := os.WriteFile(filepath.Join(out, "_redirects"), []byte(redirects), 0o644); err != nil {
		return err
	}
	for _, p := range s.docs.Pages {
		html, err := s.renderDoc(s.docs, p.Slug)
		if err != nil {
			return err
		}
		dir := filepath.Join(out, "docs", p.Slug)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "index.html"), html, 0o644); err != nil {
			return err
		}
	}
	changes, err := s.renderChangelog()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(out, "changelog"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "changelog", "index.html"), changes, 0o644); err != nil {
		return err
	}
	if err := s.exportBlog(filepath.Join(out, "blog")); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "docs", "search.json"), s.docs.searchIndex(), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "llms-full.txt"), s.docs.llmsFull(), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "llms.txt"), s.llmsIndex(), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "robots.txt"), []byte("User-agent: *\nAllow: /\n\nSitemap: "+SiteURL+"/sitemap.xml\n"), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "sitemap.xml"), s.sitemap(), 0o644); err != nil {
		return err
	}
	// Cloudflare Pages and Netlify answer a missing page with 404.html.
	if err := os.WriteFile(filepath.Join(out, "404.html"), s.notFound(), 0o644); err != nil {
		return err
	}
	// Static hosts that read _headers (Cloudflare Pages, Netlify) send the
	// same security headers as this server; versioned assets are cached
	// for a year.
	hdrs := "/*\n" +
		"  Content-Security-Policy: " + csp + "; frame-ancestors 'none'\n" +
		"  X-Content-Type-Options: nosniff\n" +
		"  Referrer-Policy: strict-origin-when-cross-origin\n" +
		"  X-Frame-Options: DENY\n" +
		"/static/*\n" +
		"  Cache-Control: public, max-age=31536000, immutable\n"
	if err := os.WriteFile(filepath.Join(out, "_headers"), []byte(hdrs), 0o644); err != nil {
		return err
	}
	return fs.WalkDir(s.static, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dst := filepath.Join(out, "static", filepath.FromSlash(p))
		if d.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		b, err := fs.ReadFile(s.static, path.Clean(p))
		if err != nil {
			return err
		}
		return os.WriteFile(dst, b, 0o644)
	})
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// notFound is the page a static host shows for a missing path. Its links
// start at the site's root, since it is served at any depth.
func (s *site) notFound() []byte {
	css := "/static/css/site.css?v=" + s.version["css/site.css"]
	theme := "/static/js/theme.js?v=" + s.version["js/theme.js"]
	return []byte(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Page not found · Tungsten</title>
<meta name="robots" content="noindex">
<meta name="color-scheme" content="light dark">
<link rel="icon" href="/static/brand/icon.svg?v=` + s.version["brand/icon.svg"] + `" type="image/svg+xml">
<link rel="stylesheet" href="` + css + `">
<script src="` + theme + `"></script>
</head>
<body>
<main id="main" class="wrap not-found">
<h1>Page not found</h1>
<p>There is nothing at this address. The docs may have moved it.</p>
<p><a class="btn btn-primary" href="/">Home</a> <a class="btn btn-quiet" href="/docs/">Docs</a></p>
</main>
</body>
</html>
`)
}
