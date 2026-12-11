package admin

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"regexp"
	"strings"

	"go.laravel.com/web"
)

// The panel serves its own built files rather than through the app's
// vendor assets: each is sent pre-compressed (brotli, else gzip, made at
// build time by admin/ui/compress.mjs) and, at its versioned URL, cached by
// the browser for a year without asking again. A new build changes the
// version, so a deploy is seen at once.

var hashedName = regexp.MustCompile(`-[A-Za-z0-9_-]{8}\.[a-z0-9]+$`)

type asset struct {
	raw, br, gz []byte
	kind        string
	version     string
}

// loadAssets reads the embedded build once, at startup.
func loadAssets(files fs.FS) (map[string]*asset, error) {
	out := map[string]*asset{}
	err := fs.WalkDir(files, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(name, ".br") || strings.HasSuffix(name, ".gz") {
			return err
		}
		raw, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(raw)
		a := &asset{raw: raw, kind: mime.TypeByExtension(path.Ext(name)), version: hex.EncodeToString(sum[:6])}
		// Fixed here, not from the system's MIME table, which differs between
		// machines: a stylesheet sent as anything but text/css is refused
		// under nosniff.
		switch path.Ext(name) {
		case ".js":
			a.kind = "text/javascript; charset=utf-8"
		case ".css":
			a.kind = "text/css; charset=utf-8"
		case ".woff2":
			a.kind = "font/woff2"
		case ".svg":
			a.kind = "image/svg+xml"
		}
		if a.kind == "" {
			a.kind = "application/octet-stream"
		}
		a.br, _ = fs.ReadFile(files, name+".br")
		a.gz, _ = fs.ReadFile(files, name+".gz")
		out[name] = a
		return nil
	})
	return out, err
}

// assetURL is a built file's versioned address, for the shell page.
func (p *Panel) assetURL(name string) string {
	base := p.prefix()
	v := ""
	if a := p.assets[name]; a != nil {
		v = "?v=" + a.version
	}
	return base + "/_assets/" + name + v
}

// serveAsset answers GET {path}/_assets/{file...}. Fonts are already
// compressed and go as they are.
func (p *Panel) serveAsset(r *web.Request) *web.Response {
	a := p.assets[r.PathValue("file")]
	if a == nil {
		return web.Abort(http.StatusNotFound)
	}
	return a.respond(r, r.PathValue("file"))
}

// respond sends the file, compressed if the browser takes it, cached for
// good at its versioned or hashed address.
func (a *asset) respond(r *web.Request, file string) *web.Response {
	res := web.Text("")
	res.Header.Set("Content-Type", a.kind)
	res.Header.Set("Vary", "Accept-Encoding")
	res.Header.Set("X-Content-Type-Options", "nosniff")
	// A file whose name carries its hash (assets/font-3fa9c1.woff2) never
	// changes either.
	if r.URL.Query().Get("v") == a.version || hashedName.MatchString(file) {
		res.Header.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		res.Header.Set("Cache-Control", "no-cache")
	}
	etag := `"` + a.version + `"`
	res.Header.Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		res.Status = http.StatusNotModified
		return res
	}
	accepts := r.Header.Get("Accept-Encoding")
	switch {
	case a.br != nil && strings.Contains(accepts, "br"):
		res.Header.Set("Content-Encoding", "br")
		res.Body = a.br
	case a.gz != nil && strings.Contains(accepts, "gzip"):
		res.Header.Set("Content-Encoding", "gzip")
		res.Body = a.gz
	default:
		res.Body = a.raw
	}
	return res
}
