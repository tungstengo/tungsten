package admin

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"
	"time"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// upload answers POST {path}/api/upload?resource=…&field=… with a multipart
// "file". It stores the file on the field's disk under admin/{resource}/
// with a random name and returns its path (what the form saves) and URL.
func (p *Panel) upload(r *web.Request) *web.Response {
	res, ok := p.bySlug[r.URL.Query().Get("resource")]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	var spec *def.Field
	for _, f := range formFor(r, res) {
		if s := fieldDef(f); s.Name == r.URL.Query().Get("field") && (s.Type == "file" || s.Type == mediaType) {
			spec = &s
		}
	}
	if spec == nil {
		return web.Abort(http.StatusNotFound)
	}
	if res.permits(r, res, OpCreate) != nil && res.permits(r, res, OpUpdate) != nil {
		return web.Fail(res.permits(r, res, OpUpdate))
	}
	// Each upload is written to disk before a save uses it: one user may
	// not fill the disk by sending files in a loop.
	if err := lg.Throttle(r, "admin-upload:"+uploader(r), uploadLimit); err != nil {
		return web.Fail(err)
	}

	// The body is capped before it is read: a 2 GB request is refused at
	// once, not received, written to disk, then refused.
	maxKB := spec.MaxKB
	if maxKB <= 0 {
		maxKB = maxUploadKB
	}
	errs := fieldErrors{}
	var form struct {
		File *web.Upload `json:"file"`
	}
	if tooBig, err := bindCapped(r, int64(maxKB)<<10, &form); tooBig {
		errs.add("file", "max_size", maxKB)
		return invalid(errs)
	} else if err != nil {
		return web.Fail(err)
	}

	switch {
	case form.File == nil:
		errs.add("file", "required", nil)
	case form.File.Size > int64(maxKB)*1024:
		errs.add("file", "max_size", maxKB)
	case !safeFileType(form.File.ContentType()):
		errs.add("file", "file_type", nil)
	case spec.Image && !rasterImage(form.File.ContentType()):
		errs.add("file", "image", nil)
	}
	if len(errs) > 0 {
		return invalid(errs)
	}
	// Only a file this user uploaded for this field may be put in a record
	// by a save, File and Media alike: its name says so (uploadedHere).
	disk := lg.Disk(r, spec.Disk)
	name, err := signedUploadName(r, res.Meta().Slug, spec.Name)
	if err != nil {
		return web.Fail(err)
	}
	if ext := form.File.Extension(); ext != "" {
		name += "." + ext
	}
	// The rate above slows a loop down; the quota caps what a day of one
	// adds to the disk. The note is made before the file is written, so that
	// files sent together each count the others.
	folder := "admin/" + res.Meta().Slug
	expected := folder + "/" + name
	if over, quota, err := p.takeQuota(r, spec.Disk, expected, form.File.Size); err != nil {
		return web.Fail(err)
	} else if over {
		errs.add("file", "upload_quota", quota)
		return invalid(errs)
	}
	stored, err := form.File.StoreAs(r, disk, folder, name)
	if err != nil {
		dropUpload(r, expected)
		return web.Fail(err)
	}
	if stored != expected {
		deleteFile(r, spec.Disk, disk, stored)
		dropUpload(r, expected)
		return web.Fail(fmt.Errorf("admin: an upload was stored as %q, not as %q", stored, expected))
	}
	url := p.fileAddress(res.Meta().Slug, spec.Name, "", stored)
	if !spec.Private {
		if url, err = disk.URL(r, stored); err != nil {
			return web.Fail(err)
		}
	}
	return lg.JSON(map[string]string{"path": stored, "url": url}).WithStatus(http.StatusCreated)
}

// filesAllowed reports whether every path a save gives a File field is the
// record's already, or one this user uploaded for this field. Without it, a
// user who may edit could point a record at any file on the disk, another
// record's or the app's own, and open it from the panel. A Private file goes
// in one record alone: who may see that record decides who opens it.
func (p *Panel) filesAllowed(r *web.Request, res Resource, spec def.Field, value any, currentKey string) (bool, error) {
	var paths []string
	switch v := value.(type) {
	case fileList:
		paths = v
	case string:
		paths = []string{v}
	}
	kept := map[string]bool{}
	if currentKey != "" && len(paths) > 0 {
		current, err := res.find(r, res, currentKey, []string{spec.Name})
		if err != nil {
			return false, err
		}
		for _, f := range storedFiles(current[spec.Name]) {
			kept[f] = true
		}
	}
	for _, path := range paths {
		if kept[path] {
			continue
		}
		if !uploadedHere(r, res.Meta().Slug, spec.Name, path) {
			return false, nil
		}
		if spec.Private {
			if used, err := uploadClaimed(r, path); err != nil || used {
				return false, err
			}
		}
	}
	return true, nil
}

// uploadLimit is how many files one user may upload a minute: plenty for a
// gallery dropped at once, slow for someone filling the disk.
var uploadLimit = lg.PerMinute(60)

// safePath reports whether a stored file path sent by a form is a plain
// relative path, so a request cannot point a record at ../.env or /etc.
func safePath(p string) bool {
	if p == "" || strings.ContainsAny(p, "\\\x00") || strings.HasPrefix(p, "/") {
		return false
	}
	clean := path.Clean(p)
	return clean == p && clean != ".." && !strings.HasPrefix(clean, "../")
}

// fileURL is where the browser finds a file of a record: at its disk's
// public address, or a Private field's at the panel's own.
func (p *Panel) fileURL(ctx context.Context, res Resource, record any, name, disk, file string) (string, error) {
	if _, private := privateField(res, name); private {
		return p.fileAddress(res.Meta().Slug, name, fmt.Sprint(deref(record)), file), nil
	}
	return lg.Disk(ctx, disk).URL(ctx, file)
}

// fileURLs returns the URL of each file field's current value, keyed by
// field name; a Multiple field's files are keyed "name|path".
func (p *Panel) fileURLs(ctx context.Context, res Resource, record string, fields []field.Field, values map[string]any) map[string]string {
	out := map[string]string{}
	for _, f := range fields {
		s := fieldDef(f)
		if s.Type != "file" {
			continue
		}
		for _, file := range storedFiles(values[s.Name]) {
			url, err := p.fileURL(ctx, res, record, s.Name, s.Disk, file)
			if err != nil {
				continue
			}
			if s.Multiple {
				out[s.Name+"|"+file] = url
			} else {
				out[s.Name] = url
			}
		}
	}
	return out
}

// imageURLs maps each Image column's paths on a page to their URLs, in the
// same column → value → label shape as relation labels.
func (p *Panel) imageURLs(ctx context.Context, res Resource, table []def.Column, rows []map[string]any, into map[string]map[string]string) map[string]map[string]string {
	for _, c := range table {
		if c.Type != "image" {
			continue
		}
		for _, row := range rows {
			for _, file := range storedFiles(row[c.Name]) {
				url, err := p.fileURL(ctx, res, row["id"], c.Name, c.Disk, file)
				if err != nil {
					continue
				}
				if into == nil {
					into = map[string]map[string]string{}
				}
				if into[c.Name] == nil {
					into[c.Name] = map[string]string{}
				}
				into[c.Name][file] = url
			}
		}
	}
	return into
}

// safeFileType is the list of kinds of file a File field takes: pictures,
// PDFs, plain text and CSV, office documents, audio, video and zip
// archives. The kind is detected from the file's bytes, not its name, so
// page.html renamed to page.png does not get through; anything the list
// does not name (HTML, SVG, XML feeds, scripts, unknown binaries) is
// refused, as one more type a browser runs script in may always appear.
func safeFileType(contentType string) bool {
	t, _, _ := strings.Cut(strings.ToLower(contentType), ";")
	t = strings.TrimSpace(t)
	if rasterImage(t) {
		return true
	}
	switch t {
	case "application/pdf", "text/plain", "text/csv", "text/tab-separated-values", "application/json",
		"application/zip", "application/x-7z-compressed", "application/gzip",
		"application/msword", "application/vnd.ms-excel", "application/vnd.ms-powerpoint", "application/x-ole-storage",
		"application/rtf", "text/rtf",
		"audio/mpeg", "audio/ogg", "audio/wav", "audio/x-wav", "audio/flac", "audio/mp4", "audio/aac", "audio/webm",
		"video/mp4", "video/webm", "video/quicktime", "video/ogg", "video/mpeg",
		"image/tiff", "image/heic", "image/heif", "image/x-icon", "image/vnd.microsoft.icon":
		return true
	}
	return strings.HasPrefix(t, "application/vnd.openxmlformats-officedocument.") ||
		strings.HasPrefix(t, "application/vnd.oasis.opendocument.")
}

// rasterImage is what an Image field takes: pictures that cannot carry
// script, so not SVG.
func rasterImage(contentType string) bool {
	t, _, _ := strings.Cut(strings.ToLower(contentType), ";")
	switch strings.TrimSpace(t) {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "image/avif", "image/bmp":
		return true
	}
	return false
}

// drawnImage reports whether browsers draw a picture of this type, so that
// its own file can stand where it has no smaller copy. A HEIC or a TIFF would
// show as a broken picture: it is listed as a file is.
func drawnImage(contentType string) bool {
	if rasterImage(contentType) {
		return true
	}
	switch contentType {
	case "image/svg+xml", "image/x-icon", "image/vnd.microsoft.icon", "image/vnd.mozilla.apng":
		return true
	}
	return false
}

// maxUploadKB caps an upload whose field sets no MaxKB of its own (or
// MaxKB(0)): 64 MB. File fields default to 5 MB and Media to 10 MB.
const maxUploadKB = 64 << 10

// uploadTimeout is how long a file may take to arrive. Laravel for Go gives
// a route 30 seconds, which 10 MB from a phone can pass.
const uploadTimeout = 10 * time.Minute

// uploadRoom is the largest body the upload route has to take, or 0 for the
// 16 MB Laravel for Go lets in anyway. It goes by the fields the panel has:
// a request may be read up to it before anyone is known to be signed in.
func (p *Panel) uploadRoom() int64 {
	const usual = 16 << 20
	var most int64
	for _, res := range p.cfg.Resources {
		for _, f := range formOf(res) {
			if s := fieldDef(f); s.Type == "file" || s.Type == mediaType {
				most = max(most, uploadCap(s))
			}
		}
	}
	if most += multipartSlack; most <= usual {
		return 0
	}
	return most
}

// uploadCap is the largest file a field takes, in bytes.
func uploadCap(s def.Field) int64 {
	if s.MaxKB <= 0 {
		return maxUploadKB << 10
	}
	return int64(s.MaxKB) << 10
}

// multipartSlack is room for a multipart body's boundaries and headers
// around the file itself.
const multipartSlack = 64 << 10

// bindCapped binds a multipart request with its body capped at limit bytes
// (plus room for the multipart framing). tooBig reports a body over it: one
// whose Content-Length says so is refused before a byte is read.
func bindCapped(r *web.Request, limit int64, into any) (tooBig bool, err error) {
	limit += multipartSlack
	if r.ContentLength > limit {
		return true, nil
	}
	r.Body = http.MaxBytesReader(nil, r.Body, limit)
	if err := r.BindInto(into); err != nil {
		if _, over := errors.AsType[*http.MaxBytesError](err); over {
			return true, nil
		}
		return false, err
	}
	return false, nil
}
