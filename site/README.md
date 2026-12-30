# site

The landing page and docs for Tungsten (the admin panel in `admin/`) and its sibling parity (github.com/tungstengo/parity). It is a small Go program with only the standard library: `html/template` renders the page, and the template, CSS, script, font and screenshots are embedded with `go:embed`, so the whole site is one binary.

`site/` is its own module (`module site`) and is **not** in the repository's `go.work`. A `go.work` inside this folder points only at this module, so `go` commands run here never touch the workspace of `admin/`, `plugins/` and `demo-app/`.

## Run

```sh
cd site
go run .                     # http://127.0.0.1:8090
go run . -addr :8080         # another address
go run . -dev                # read templates and static/ from disk on each request, for editing
```

## Docs

The docs are Markdown files in `docs/`, in the order and sections `docs.go` lists (`docsNav`); a page's title is its first `# ` heading. They are served at `/docs/<page>/`, and `/llms-full.txt` gives every page in one text file for AI agents. Write `{{module}}` and `{{repo}}` for the Go module path and the repository's address: both come from `RepoURL` in `content.go`.

`markdown.go` converts them with the standard library alone: headings, paragraphs, lists (one level of nesting), fenced code, tables, `> ` notes, inline code, bold, italics and links. The tests render every page and fail on Markdown left unconverted or a link to a page or heading that does not exist, so a new page needs no manual check of its links.

## Changelog

`changelog.md` is the page at `/changelog/`: a part for each release, newest first, its heading the release's tag and the line under it the date, with `security` and `action` (read before upgrading) as marks. Add one when a release goes out: a test fails while the release `docs/versions.md` calls current is missing from it.

## Blog

A post is a Markdown file in `blog/`, served at `/blog/<file>/`, and `blogPosts` in `blog.go` lists them, newest first. It starts with its details between two `---` lines (date, topics, the title and description a search result shows, its picture and the sentence under the title; `blog.go` explains each), then the headline as `# `. Its picture is two files in `static/img/blog/`: `<image>.webp` for the page and `<image>-og.jpg`, 1200 by 630, for link previews. Link to the site's own pages from where the post is, two folders deep: `../../docs/tables/`, `../another-post/`. The home page shows the three newest, and `/blog/feed.xml` has every post whole.

The tests render each post and fail on a missing detail, a description that is too long for a search result, Markdown left unconverted or a link to a page of the site that does not exist.

## Export a static site

```sh
go run . export              # writes dist/index.html, dist/docs/, dist/llms-full.txt and dist/static/
go run . export -out public  # or another folder
```

Asset paths are relative, so `dist/` works at a domain root or in a subfolder (GitHub Pages, Netlify, Cloudflare Pages, any web server). The server sends a strict Content-Security-Policy header; the exported page carries the same policy in a meta tag.

## Check

```sh
go vet ./... && go test ./...
```

## Change things

| What | Where |
| --- | --- |
| Repository address (account and module path) | `RepoURL` in `content.go`: links, install lines and import paths follow it |
| Benchmark numbers, security rows, feature tour, code snippets | `content.go`, each with the repository file it comes from |
| Page | `templates/index.html` |
| Styles and colours | `static/css/site.css`: every colour and face is a token at the top, light and dark |
| Theme toggle, tabs, copy buttons | `static/js/theme.js`, `static/js/site.js` (the page works without them) |
| Logos | `static/brand/` (Tungsten) and `static/brand/parity/`, copies of `brand/`; the Parity section sits on a dark band in both themes, so it uses `logo-dark.svg` |

## Screenshots

`static/img/` holds real screenshots of `demo-app`, in light and dark. To take them again, start the demo (`scripts/admin-demo.ps1`, http://127.0.0.1:8000/admin) and run:

```sh
node site/tools/capture.mjs
```

It drives a headless Edge or Chrome over the DevTools protocol, signs in with the demo seeder's local account, writes PNGs to `site/tools/out/` (ignored) and WebP copies to `static/img/` with ffmpeg.

## Font

IBM Plex Sans (variable, latin subset), the same file the panel ships in `admin/ui/src/fonts/`, under the SIL Open Font License 1.1 (see `static/fonts/README.md`). Code uses the system's monospace face.
