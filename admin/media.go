package admin

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gabriel-vasile/mimetype"
	"go.laravel.com/auth"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// The media library: files attached to any record in named collections,
// kept in the panel's own table instead of the model's columns.

// MediaMigration names the media table's migration; it is added when a
// form has a Media field.
const MediaMigration = "2026_12_06_000007_create_admin_media_table"

const (
	mediaTable = "admin_media"
	mediaType  = "media"
	// maxImageBytes is the largest picture read for thumbnails; a larger
	// one is kept without them.
	maxImageBytes = 40 << 20
)

func createMediaTable(ctx context.Context) error {
	return schema.Create(ctx, mediaTable, func(table *schema.Blueprint) {
		table.ID()
		table.String("resource")
		table.String("record_id")
		table.String("collection")
		table.String("disk").Nullable()
		table.String("path")
		table.String("name")
		table.String("mime")
		table.BigInteger("size")
		table.Integer("width").Nullable()
		table.Integer("height").Nullable()
		table.String("alt").Nullable()
		table.Integer("position")
		table.Text("conversions").Nullable()
		table.Timestamps()
		table.Index("resource", "record_id", "collection", "position")
	})
}

// mediaRow is one file as the table keeps it.
type mediaRow struct {
	ID          int64   `db:"id"`
	Resource    string  `db:"resource"`
	RecordID    string  `db:"record_id"`
	Collection  string  `db:"collection"`
	Disk        *string `db:"disk"`
	Path        string  `db:"path"`
	Name        string  `db:"name"`
	Mime        string  `db:"mime"`
	Size        int64   `db:"size"`
	Width       *int64  `db:"width"`
	Height      *int64  `db:"height"`
	Alt         *string `db:"alt"`
	Position    int64   `db:"position"`
	Conversions *string `db:"conversions"`
}

// MediaItem is one file of a record's collection, as the panel's pages and
// the app's own code (MediaOf) read it.
type MediaItem struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Mime   string `json:"mime"`
	Size   int64  `json:"size"`
	Width  int64  `json:"width,omitempty"`
	Height int64  `json:"height,omitempty"`
	Alt    string `json:"alt,omitempty"`
	// Disk and Path are where the file lies, for the app to send a Private
	// field's file itself, once it knows the reader may have it.
	Disk string `json:"-"`
	Path string `json:"-"`
	// URL is the original; Thumb (up to 320 px) and Preview (up to
	// 1280 px) are set for pictures: a smaller copy or, for a picture that
	// has none because it is small already, the original. A file on a
	// private disk has none.
	URL     string `json:"url"`
	Thumb   string `json:"thumb,omitempty"`
	Preview string `json:"preview,omitempty"`
}

// MediaOf returns a record's files in a collection, in their order, for
// the app's own pages: a shop's product photos, say.
//
//	photos, err := admin.MediaOf(ctx, "products", product.ID, "photos")
func MediaOf(ctx context.Context, resource string, recordID any, collection string) ([]MediaItem, error) {
	key := fmt.Sprint(recordID)
	all, err := mediaFor(ctx, resource, []string{key}, collection)
	return all[key], err
}

// MediaOfMany returns the files in a collection of each of several
// records, in one query, keyed by the record's id as text: the cover
// photos of a page of products, say. A record without files has no key.
//
//	photos, err := admin.MediaOfMany(ctx, "products", ids, "photos")
//	cover := photos[strconv.FormatInt(p.ID, 10)]
func MediaOfMany[ID any](ctx context.Context, resource string, recordIDs []ID, collection string) (map[string][]MediaItem, error) {
	keys := make([]string, len(recordIDs))
	for i, id := range recordIDs {
		keys[i] = fmt.Sprint(id)
	}
	return mediaFor(ctx, resource, keys, collection)
}

// mediaFor reads the collection of each record, keyed by record id.
func mediaFor(ctx context.Context, resource string, keys []string, collection string) (map[string][]MediaItem, error) {
	rows, err := mediaRows(ctx, resource, keys, collection)
	if err != nil {
		return nil, err
	}
	out := map[string][]MediaItem{}
	for _, row := range rows {
		out[row.RecordID] = append(out[row.RecordID], itemOf(ctx, row))
	}
	return out, nil
}

func mediaRows(ctx context.Context, resource string, keys []string, collection string) ([]mediaRow, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	return db.Table(mediaTable).WhereEq("resource", resource).WhereEq("collection", collection).
		WhereIn("record_id", keys).OrderBy("record_id").OrderBy("position").OrderBy("id").Get[mediaRow](ctx)
}

// mediaShown is mediaFor for the panel's own pages, where a Private field's
// files have the panel's addresses.
func (p *Panel) mediaShown(ctx context.Context, res Resource, keys []string, name string) (map[string][]MediaItem, error) {
	rows, err := mediaRows(ctx, res.Meta().Slug, keys, name)
	if err != nil {
		return nil, err
	}
	out := map[string][]MediaItem{}
	for _, row := range rows {
		out[row.RecordID] = append(out[row.RecordID], itemAt(ctx, row, func(file string) string {
			u, err := p.fileURL(ctx, res, row.RecordID, name, diskOf(row), file)
			if err != nil {
				return ""
			}
			return u
		}))
	}
	return out, nil
}

func diskOf(row mediaRow) string {
	if row.Disk == nil {
		return ""
	}
	return *row.Disk
}

// itemOf is a file with its disk's public addresses, which one on a private
// disk has not.
func itemOf(ctx context.Context, row mediaRow) MediaItem {
	disk := lg.Disk(ctx, diskOf(row))
	return itemAt(ctx, row, func(file string) string {
		u, err := disk.URL(ctx, file)
		if err != nil {
			return ""
		}
		return u
	})
}

func itemAt(ctx context.Context, row mediaRow, url func(file string) string) MediaItem {
	item := MediaItem{ID: row.ID, Disk: diskOf(row), Path: row.Path, Name: row.Name, Mime: row.Mime, Size: row.Size, URL: url(row.Path)}
	if row.Width != nil && row.Height != nil {
		item.Width, item.Height = *row.Width, *row.Height
	}
	if row.Alt != nil {
		item.Alt = *row.Alt
	}
	for name, p := range conversionsOf(ctx, row) {
		switch name {
		case "thumb":
			item.Thumb = url(p)
		case "preview":
			item.Preview = url(p)
		}
	}
	if drawnImage(item.Mime) {
		item.Preview = cmp.Or(item.Preview, item.URL)
		item.Thumb = cmp.Or(item.Thumb, item.Preview)
	}
	return item
}

func conversionsOf(ctx context.Context, row mediaRow) map[string]string {
	if row.Conversions == nil {
		return nil
	}
	return readStored[map[string]string](ctx, *row.Conversions, "copies of media", row.ID)
}

// hasMedia reports whether a resource's form has a Media field.
func hasMedia(res Resource) bool {
	return slices.ContainsFunc(formOf(res), func(f field.Field) bool { return fieldDef(f).Type == mediaType })
}

func (p *Panel) usesMedia() bool {
	return slices.ContainsFunc(p.cfg.Resources, hasMedia)
}

// A new file of a Media field is accepted by a save only if this user
// uploaded it for this resource and field. The upload's file name proves
// it: a random part and a MAC of it, keyed with the app key, over the
// user, resource and field. Nothing is kept in the session, so uploads
// running side by side cannot overwrite each other's notes, and the proof
// holds across servers.

// signedUploadName is a new upload's file name, without its extension.
func signedUploadName(r *web.Request, resource, field string) (string, error) {
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	part := hex.EncodeToString(random)
	keys, err := appKeys(r)
	if err != nil {
		return "", err
	}
	return part + "-" + uploadMAC(keys[0], auth.ID(r), resource, field, part), nil
}

// appKeys are the app's encryption keys, the current one first and then
// any previous ones (APP_PREVIOUS_KEYS), for MACs the panel makes: upload
// names and recovery codes. Checking against every key keeps them valid
// through a key rotation.
func appKeys(ctx context.Context) ([][]byte, error) {
	e, err := crypt.From(ctx)
	if err != nil {
		return nil, err
	}
	keys := e.Keys()
	if len(keys) == 0 {
		return nil, fmt.Errorf("admin: the app has no key (APP_KEY) to sign with")
	}
	return keys, nil
}

func uploadMAC(key []byte, user, resource, field, part string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte("admin-media\x00" + user + "\x00" + resource + "\x00" + field + "\x00" + part))
	return hex.EncodeToString(m.Sum(nil))[:32]
}

// uploadedHere reports whether path is a file this user uploaded for the
// resource's field: in its folder, under a name signed for them.
func uploadedHere(r *web.Request, resource, field, path string) bool {
	dir, name, ok := strings.Cut(path, "admin/"+resource+"/")
	if !ok || dir != "" || strings.Contains(name, "/") {
		return false
	}
	if i := strings.IndexByte(name, '.'); i >= 0 {
		name = name[:i]
	}
	part, mac, ok := strings.Cut(name, "-")
	if !ok || len(part) != 32 || len(mac) != 32 {
		return false
	}
	keys, err := appKeys(r)
	if err != nil {
		return false
	}
	for _, key := range keys { // the previous keys too, during a key rotation
		if hmac.Equal([]byte(mac), []byte(uploadMAC(key, auth.ID(r), resource, field, part))) {
			return true
		}
	}
	return false
}

// mediaInput is one item of a Media field's value in a save: a file kept
// (ID) or a file just uploaded (Path), in the order given.
type mediaInput struct {
	ID   int64
	Path string
	Name string
	Alt  string
	// described is what prepareMedia read about a new file before the
	// transaction: its row's values, thumbnails made.
	described db.Values
}

type mediaList []mediaInput

// mediaInputOf reads a Media field's value: a list of {id, alt} for files
// kept and {path, name, alt} for new ones. A single file may come as one
// object. Nothing (null, [] or the empty text of an untouched form) empties
// the collection.
func mediaInputOf(raw any) (mediaList, bool) {
	var items []any
	switch v := raw.(type) {
	case nil:
		return mediaList{}, true
	case string:
		return mediaList{}, v == ""
	case []any:
		items = v
	case map[string]any:
		items = []any{v}
	default:
		return nil, false
	}
	out := mediaList{}
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			return nil, false
		}
		var in mediaInput
		switch id := m["id"].(type) {
		case float64:
			if id != math.Trunc(id) || id <= 0 {
				return nil, false
			}
			in.ID = int64(id)
		case string:
			n, err := strconv.ParseInt(id, 10, 64)
			if err != nil || n <= 0 {
				return nil, false
			}
			in.ID = n
		case nil:
		default:
			return nil, false
		}
		in.Path, _ = m["path"].(string)
		in.Name, _ = m["name"].(string)
		in.Alt, _ = m["alt"].(string)
		in.Alt = strings.TrimSpace(in.Alt)
		if (in.ID == 0) == (in.Path == "") || utf8Len(in.Alt) > 300 || utf8Len(in.Name) > 255 {
			return nil, false
		}
		out = append(out, in)
	}
	return out, true
}

func utf8Len(s string) int { return len([]rune(s)) }

// checkMediaInput checks a Media value against its field: how many files,
// and that each kept file belongs to this record and collection and each
// new one was uploaded in this session for this field.
func (p *Panel) checkMediaInput(r *web.Request, res Resource, spec def.Field, list mediaList, key string, errs fieldErrors) error {
	limit := 1
	if spec.Multiple {
		limit = spec.MaxFiles
	}
	if len(list) == 0 && spec.Rules.Required {
		errs.add(spec.Name, "required", nil)
		return nil
	}
	if limit > 0 && len(list) > limit {
		errs.add(spec.Name, "max_items", limit)
		return nil
	}
	var ids []int64
	var paths []string
	for _, in := range list {
		switch {
		case in.ID != 0:
			ids = append(ids, in.ID)
		case slices.Contains(paths, in.Path) || !safePath(in.Path) || !uploadedHere(r, res.Meta().Slug, spec.Name, in.Path):
			errs.add(spec.Name, "file_path", nil)
			return nil
		default:
			paths = append(paths, in.Path)
		}
	}
	// An upload is attached once: two rows would share one file.
	if len(paths) > 0 {
		n, err := db.Table(mediaTable).WhereIn("path", paths).Count(r)
		if err != nil {
			return err
		}
		if n > 0 {
			errs.add(spec.Name, "file_path", nil)
			return nil
		}
	}
	if len(ids) == 0 {
		return nil
	}
	if key == "" {
		errs.add(spec.Name, "file_path", nil) // a new record has no files yet
		return nil
	}
	n, err := db.Table(mediaTable).WhereEq("resource", res.Meta().Slug).WhereEq("record_id", key).
		WhereEq("collection", spec.Name).WhereIn("id", ids).Count(r)
	if err != nil {
		return err
	}
	if int(n) != len(ids) {
		errs.add(spec.Name, "file_path", nil)
	}
	return nil
}

// takeMedia moves the Media values out of a form's values (they are not
// model columns) into their own map, written by syncMedia.
func takeMedia(fields []field.Field, values map[string]any) map[string]mediaList {
	out := map[string]mediaList{}
	for _, f := range fields {
		s := fieldDef(f)
		if s.Type != mediaType {
			continue
		}
		if list, ok := values[s.Name].(mediaList); ok {
			out[s.Name] = list
		}
		delete(values, s.Name)
	}
	return out
}

// syncMedia makes each collection of the record what the save sent: kept
// files take their new order and alt text, new ones are added (pictures
// with their thumbnails), and files left out are removed: their rows in
// the transaction, their files once it commits.
func (p *Panel) syncMedia(r *web.Request, res Resource, fields []field.Field, key string, taken map[string]mediaList) error {
	for _, f := range fields {
		spec := fieldDef(f)
		list, ok := taken[spec.Name]
		if spec.Type != mediaType || !ok {
			continue
		}
		where := func() *db.Query {
			return db.Table(mediaTable).WhereEq("resource", res.Meta().Slug).WhereEq("record_id", key).WhereEq("collection", spec.Name)
		}
		current, err := where().Get[mediaRow](r)
		if err != nil {
			return err
		}
		kept := map[int64]bool{}
		for _, in := range list {
			kept[in.ID] = in.ID != 0
		}
		var gone []mediaRow
		for _, row := range current {
			if !kept[row.ID] {
				gone = append(gone, row)
			}
		}
		if len(gone) > 0 {
			ids := make([]int64, len(gone))
			for i, g := range gone {
				ids[i] = g.ID
			}
			if _, err := where().WhereIn("id", ids).Delete(r); err != nil {
				return err
			}
			if err := db.AfterCommit(r, func(ctx context.Context) error { removeMediaFiles(ctx, gone); return nil }); err != nil {
				return err
			}
		}
		now := time.Now()
		for pos, in := range list {
			alt := any(nil)
			if in.Alt != "" {
				alt = in.Alt
			}
			if in.ID != 0 {
				if _, err := where().WhereEq("id", in.ID).Update(r, db.Values{"position": pos, "alt": alt, "updated_at": now}); err != nil {
					return err
				}
				continue
			}
			values := in.described
			if values == nil {
				var err error
				if values, err = describeFile(r, spec.Disk, in); err != nil {
					return err
				}
			}
			values["resource"], values["record_id"], values["collection"] = res.Meta().Slug, key, spec.Name
			values["position"], values["alt"], values["created_at"], values["updated_at"] = pos, alt, now, now
			if err := db.Table(mediaTable).Insert(r, values); err != nil {
				return err
			}
		}
	}
	return nil
}

// NewMedia is a file to attach with AddMedia: one already on a storage
// disk.
type NewMedia struct {
	Resource   string // the resource's slug, "products"
	RecordID   any
	Collection string // the Media field's name, "photos"
	Disk       string // the disk the file is on; empty for the default
	Path       string
	Name       string // the name shown; the path's last part when empty
	Alt        string
}

// AddMedia attaches a file to a record's collection, after its other
// files, as the panel would: with its size, kind and, for a picture, its
// thumbnails. Seeders and imports use it; the panel's own form does the
// same on save.
func AddMedia(ctx context.Context, m NewMedia) (MediaItem, error) {
	key := fmt.Sprint(m.RecordID)
	values, err := describeFile(ctx, m.Disk, mediaInput{Path: m.Path, Name: m.Name})
	if err != nil {
		return MediaItem{}, err
	}
	last, err := db.Table(mediaTable).WhereEq("resource", m.Resource).WhereEq("record_id", key).WhereEq("collection", m.Collection).Max[*int64](ctx, "position")
	if err != nil {
		return MediaItem{}, err
	}
	pos := int64(0)
	if last != nil {
		pos = *last + 1
	}
	now := time.Now()
	values["resource"], values["record_id"], values["collection"] = m.Resource, key, m.Collection
	values["position"], values["alt"], values["created_at"], values["updated_at"] = pos, nilIfEmpty(m.Alt), now, now
	id, err := db.Table(mediaTable).InsertGetID(ctx, values)
	if err != nil {
		return MediaItem{}, err
	}
	rows, err := db.Table(mediaTable).WhereEq("id", id).Get[mediaRow](ctx)
	if err != nil || len(rows) == 0 {
		return MediaItem{}, err
	}
	return itemOf(ctx, rows[0]), nil
}

// prepareMedia reads each new file of a save and makes its thumbnails
// before the save's transaction, so slow file work never holds the
// database's write lock. If the save then fails, discardPrepared removes
// the thumbnails again.
func prepareMedia(ctx context.Context, fields []field.Field, taken map[string]mediaList) error {
	for _, f := range fields {
		spec := fieldDef(f)
		if spec.Type != mediaType {
			continue
		}
		for i, in := range taken[spec.Name] {
			if in.ID != 0 {
				continue
			}
			values, err := describeFile(ctx, spec.Disk, in)
			if err != nil {
				discardPrepared(ctx, fields, taken)
				return err
			}
			taken[spec.Name][i].described = values
		}
	}
	return nil
}

// discardPrepared deletes the thumbnails prepareMedia made for a save that
// did not happen; the uploads stay, for the user to save again. Those of a
// file that another save has put in a record meanwhile are that record's:
// the thumbnails are named after the file.
func discardPrepared(ctx context.Context, fields []field.Field, taken map[string]mediaList) {
	for _, f := range fields {
		spec := fieldDef(f)
		for _, in := range taken[spec.Name] {
			text, _ := in.described["conversions"].(string)
			if text == "" {
				continue
			}
			if claimed, err := uploadClaimed(ctx, in.Path); err != nil || claimed {
				continue
			}
			for _, path := range conversionsOf(ctx, mediaRow{Conversions: &text}) {
				deleteFile(ctx, spec.Disk, lg.Disk(ctx, spec.Disk), path)
			}
		}
	}
}

// describeFile reads what the table keeps about a new file: its size and
// kind and, for a picture, its size in pixels and its thumbnails. Only a
// picture is read whole, and only up to maxImageBytes.
func describeFile(ctx context.Context, diskName string, in mediaInput) (db.Values, error) {
	disk := lg.Disk(ctx, diskName)
	size, err := disk.Size(ctx, in.Path)
	if err != nil {
		return nil, fmt.Errorf("admin: media %s: %w", in.Path, err)
	}
	head, err := sniff(ctx, disk, in.Path)
	if err != nil {
		return nil, fmt.Errorf("admin: media %s: %w", in.Path, err)
	}
	name := in.Name
	if name == "" {
		name = in.Path[strings.LastIndex(in.Path, "/")+1:]
	}
	// The detector an upload is checked with, so both call a file the same:
	// http.DetectContentType knows no AVIF.
	mime := mimetype.Detect(head).String()
	values := db.Values{
		"disk": nilIfEmpty(diskName), "path": in.Path, "name": name,
		"mime": mime, "size": size,
		"width": nil, "height": nil, "conversions": nil,
	}
	if !rasterImage(mime) || size > maxImageBytes {
		return values, nil
	}
	raw, err := disk.Get(ctx, in.Path)
	if err != nil {
		return nil, fmt.Errorf("admin: media %s: %w", in.Path, err)
	}
	if conv, w, h, ok := makeConversions(ctx, disk, in.Path, raw); ok {
		values["width"], values["height"] = w, h
		if text, err := json.Marshal(conv); err == nil && len(conv) > 0 {
			values["conversions"] = string(text)
		}
	}
	return values, nil
}

// sniffBytes is what mimetype looks at of a file it opens itself.
const sniffBytes = 4096

// sniff reads the first bytes of a file, enough to tell its kind.
func sniff(ctx context.Context, disk *storage.Disk, path string) ([]byte, error) {
	f, err := disk.ReadStream(ctx, path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, sniffBytes)
	n, err := io.ReadFull(f, head)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return nil, err
	}
	return head[:n], nil
}

// removeMediaFiles deletes files whose rows are gone, with their
// conversions. A file another row still names (AddMedia may attach one
// file twice) is kept. A file that cannot be deleted is left, and logged; the
// row is what the panel shows.
func removeMediaFiles(ctx context.Context, rows []mediaRow) {
	for _, row := range rows {
		name := ""
		if row.Disk != nil {
			name = *row.Disk
		}
		disk := lg.Disk(ctx, name)
		if n, err := db.Table(mediaTable).WhereEq("path", row.Path).Count(ctx); err != nil {
			slog.WarnContext(ctx, "admin: a deleted record's file stays on the disk: whether another uses it could not be read", "disk", name, "path", row.Path, "error", err)
			continue
		} else if n > 0 {
			continue
		}
		deleteFile(ctx, name, disk, row.Path)
		for _, p := range conversionsOf(ctx, row) {
			deleteFile(ctx, name, disk, p)
		}
	}
}

// deleteFile deletes a file nothing names any more. A failure changes
// nothing for the user, so it goes to the log, with where the file is.
func deleteFile(ctx context.Context, name string, disk *storage.Disk, path string) {
	if err := disk.Delete(ctx, path); err != nil {
		slog.WarnContext(ctx, "admin: an unused file could not be deleted", "disk", name, "path", path, "error", err)
	}
}

// detachMedia removes a record's files when the record is deleted for
// good (not when it goes to the trash).
func detachMedia(r *web.Request, res Resource, key string) error {
	rows, err := db.Table(mediaTable).WhereEq("resource", res.Meta().Slug).WhereEq("record_id", key).Get[mediaRow](r)
	if err != nil || len(rows) == 0 {
		return err
	}
	if _, err := db.Table(mediaTable).WhereEq("resource", res.Meta().Slug).WhereEq("record_id", key).Delete(r); err != nil {
		return err
	}
	return db.AfterCommit(r, func(ctx context.Context) error { removeMediaFiles(ctx, rows); return nil })
}

// mediaColumn fills a Media column's value on each row: its files, for the
// list's first thumbnail, the detail page's grid and the export's names.
func (p *Panel) mediaColumn(r *web.Request, res Resource, c def.Column, rows []map[string]any) error {
	keys := make([]string, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, fmt.Sprint(deref(row["id"])))
	}
	all, err := p.mediaShown(r, res, keys, c.Name)
	if err != nil {
		return err
	}
	for _, row := range rows {
		items := all[fmt.Sprint(deref(row["id"]))]
		if items == nil {
			items = []MediaItem{}
		}
		row[c.Name] = items
	}
	return nil
}

// mediaNames is a Media column in the export: its files' names.
func mediaNames(v any) string {
	items, _ := v.([]MediaItem)
	names := make([]string, len(items))
	for i, it := range items {
		names[i] = it.Name
	}
	return strings.Join(names, ", ")
}
