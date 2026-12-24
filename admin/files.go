package admin

import (
	"context"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"

	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// A Private field's files lie on a disk no browser reaches. The panel shows
// them at an address of its own, {path}/api/files/{resource}/{field}, which
// asks at every request what the record's page asks: the address in someone
// else's hands, or after its reader's rights are gone, opens nothing.

// privateField is the resource's File or Media field of that name, if its
// files are Private. A column of the same name follows it.
func privateField(res Resource, name string) (def.Field, bool) {
	for _, f := range formOf(res) {
		if s := fieldDef(f); s.Name == name && s.Private {
			return s, true
		}
	}
	return def.Field{}, false
}

// fileAddress is where the panel shows a Private field's file. An upload no
// save has used yet has no record.
func (p *Panel) fileAddress(slug, name, record, file string) string {
	q := url.Values{"path": {file}}
	if record != "" {
		q.Set("record", record)
	}
	return p.prefix() + "/api/files/" + url.PathEscape(slug) + "/" + url.PathEscape(name) + "?" + q.Encode()
}

// privateFile answers GET {path}/api/files/{resource}/{field}?path=…: the
// file, when the user may see it on the record that holds it (?record=). With
// no record it is the preview of an upload, its uploader's until a save has
// put it in a record; from then on the record's rules decide for them too.
func (p *Panel) privateFile(r *web.Request) *web.Response {
	res, ok := p.bySlug[r.PathValue("resource")]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	spec, ok := privateField(res, r.PathValue("field"))
	file, record := r.URL.Query().Get("path"), r.URL.Query().Get("record")
	if !ok || !safePath(file) {
		return web.Abort(http.StatusNotFound)
	}
	if record == "" {
		if !uploadedHere(r, res.Meta().Slug, spec.Name, file) {
			return web.Abort(http.StatusNotFound)
		}
		if waits, err := uploadWaits(r, file); err != nil {
			return web.Fail(err)
		} else if !waits {
			return web.Abort(http.StatusNotFound)
		}
		return sendFile(lg.Disk(r, spec.Disk), file, "")
	}
	if err := p.showsFile(r, res, spec, record); err != nil {
		return failRecord(err)
	}
	if spec.Type == mediaType {
		rows, err := mediaRows(r, res.Meta().Slug, []string{record}, spec.Name)
		if err != nil {
			return web.Fail(err)
		}
		for _, row := range rows {
			if disk := lg.Disk(r, diskOf(row)); row.Path == file {
				return sendFile(disk, file, row.Name)
			} else if slices.Contains(valuesOf(conversionsOf(r, row)), file) {
				return sendFile(disk, file, "")
			}
		}
		return web.Abort(http.StatusNotFound)
	}
	values, err := res.readable(r, res, record, []string{spec.Name})
	if err != nil {
		return failRecord(err)
	}
	if !slices.Contains(storedFiles(values[spec.Name]), file) {
		return web.Abort(http.StatusNotFound)
	}
	return sendFile(lg.Disk(r, spec.Disk), file, "")
}

// showsFile checks that the panel shows the field's files of this record to
// the user somewhere: in a column of the list or the record's page, for who
// may view it, or in the form, for who may edit it.
func (p *Panel) showsFile(r *web.Request, res Resource, spec def.Field, record string) error {
	if _, err := res.readable(r, res, record, nil); err != nil {
		return err
	}
	named := func(c def.Column) bool { return c.Name == spec.Name }
	if slices.ContainsFunc(tableFor(r, res), named) || slices.ContainsFunc(detailFor(r, res), named) {
		return nil
	}
	for _, f := range formFor(r, res) {
		if fieldDef(f).Name == spec.Name {
			return res.authorize(r, res, OpUpdate, record)
		}
	}
	return errNotFound
}

// sendFile shows what a browser shows safely by itself, and offers anything
// else as a download. The framework adds a policy under which nothing in
// the file runs.
func sendFile(disk *storage.Disk, file, name string) *web.Response {
	kind, _, _ := strings.Cut(mime.TypeByExtension(path.Ext(file)), "/")
	if kind == "image" || kind == "audio" || kind == "video" {
		return web.DiskFile(disk, file)
	}
	return web.DiskDownload(disk, file, name)
}

func valuesOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

// checkPrivateFiles refuses, at startup, a Private that would promise more
// than it keeps.
func (p *Panel) checkPrivateFiles() error {
	for _, res := range p.cfg.Resources {
		for _, f := range formOf(res) {
			s := fieldDef(f)
			switch {
			case !s.Private:
			case s.Type != "file" && s.Type != mediaType:
				return fmt.Errorf("admin: field %q of %q is Private, which is for File and Media fields; use VisibleTo to hide a value", s.Name, res.Meta().Slug)
			case s.Disk == "public":
				return fmt.Errorf("admin: field %q of %q is Private on the disk public, whose files anyone may open; leave Disk out for the local disk, or name another private one", s.Name, res.Meta().Slug)
			}
		}
	}
	return nil
}

// openDisk reports whether a local disk gives its files addresses anyone may
// open. An S3 disk names an address whether its bucket is open or not, so
// nothing is said of one.
func openDisk(ctx context.Context, name string) bool {
	disk := lg.Disk(ctx, name)
	if _, err := disk.Path(ctx, "file"); err != nil {
		return false
	}
	_, err := disk.URL(ctx, "file")
	return err == nil
}
