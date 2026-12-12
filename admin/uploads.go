package admin

import (
	"context"
	"slices"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/storage"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// UploadsMigration creates admin_uploads, the panel's note of each file
// uploaded through it: who sent it, how big it was and whether a save has
// put it in a record yet.
const UploadsMigration = "2026_12_12_000000_create_admin_uploads_table"

const uploadsTable = "admin_uploads"

// An upload is written to disk before the form that sent it is saved, and
// a form may never be saved. Uploads no save claimed after unclaimedFor
// are deleted by the hourly admin-prune-uploads task; files uploaded before
// the panel kept this note are never touched.
const unclaimedFor = 24 * time.Hour

// pruneBatch is how many unclaimed uploads one run looks at, so a run stays
// short however many piled up.
const pruneBatch = 500

func createUploadsTable(ctx context.Context) error {
	return schema.Create(ctx, uploadsTable, func(table *schema.Blueprint) {
		table.ID()
		table.String("disk").Nullable()
		table.String("path").Unique()
		table.String("user_id")
		table.BigInteger("size")
		table.Timestamp("created_at")
		table.Timestamp("claimed_at").Nullable()
		table.Index("user_id", "created_at")
		table.Index("claimed_at", "created_at")
	})
}

// hasUploads reports whether a resource's form takes files.
func hasUploads(res Resource) bool {
	return slices.ContainsFunc(formOf(res), func(f field.Field) bool {
		t := f.Spec().Type
		return t == "file" || t == mediaType
	})
}

func (p *Panel) usesUploads() bool {
	return slices.ContainsFunc(p.cfg.Resources, hasUploads)
}

type uploadRow struct {
	ID   int64   `db:"id"`
	Disk *string `db:"disk"`
	Path string  `db:"path"`
}

// defaultUploadQuotaMB is Config.UploadQuotaMB when it is 0.
const defaultUploadQuotaMB = 500

// overQuota reports whether size more bytes would take this user past
// their uploads of the last 24 hours, and the quota in MB.
func (p *Panel) overQuota(r *web.Request, size int64) (bool, int, error) {
	quota := p.cfg.UploadQuotaMB
	if quota <= 0 {
		quota = defaultUploadQuotaMB
	}
	used, err := db.Table(uploadsTable).WhereEq("user_id", uploader(r)).
		WhereGe("created_at", date.Now(r).UTC().Add(-24*time.Hour)).Sum[int64](r, "size")
	if err != nil {
		return false, quota, err
	}
	return used+size > int64(quota)<<20, quota, nil
}

// noteUpload records a file the upload endpoint has just stored.
func noteUpload(r *web.Request, disk, path string, size int64) error {
	var d any
	if disk != "" {
		d = disk
	}
	return db.Table(uploadsTable).Insert(r, db.Values{
		"disk": d, "path": path, "user_id": uploader(r), "size": size, "created_at": date.Now(r).UTC(),
	})
}

// uploader is who an upload counts against: the user, or the address of a
// guest (the endpoint is behind the panel's guard, so rarely one).
func uploader(r *web.Request) string {
	if id := auth.ID(r); id != "" {
		return id
	}
	return r.IP()
}

// claimUploads marks the files a save has put in a record as claimed, so
// the prune leaves them be. It runs in the save's transaction: a save that
// rolls back claims nothing.
func claimUploads(r *web.Request, fields []field.Field, values map[string]any, media map[string]mediaList) error {
	var paths []string
	for _, f := range fields {
		s := f.Spec()
		switch s.Type {
		case "file":
			// One path, or a gallery's list, as a list or as the JSON the
			// column will hold.
			if list, ok := values[s.Name].(fileList); ok {
				paths = append(paths, list...)
			} else {
				paths = append(paths, storedFiles(values[s.Name])...)
			}
		case mediaType:
			for _, m := range media[s.Name] {
				paths = append(paths, m.Path)
			}
		}
	}
	paths = slices.DeleteFunc(paths, func(p string) bool { return p == "" })
	if len(paths) == 0 {
		return nil
	}
	_, err := db.Table(uploadsTable).WhereIn("path", paths).WhereNull("claimed_at").
		Update(r, db.Values{"claimed_at": date.Now(r).UTC()})
	return err
}

// pruneUploads deletes the files of uploads no save claimed within
// unclaimedFor, and their notes. Before deleting one it looks for the path
// in every File field's column and in the media table: should a save ever
// have missed its claim, the file is kept and claimed instead. It returns
// how many files it deleted.
func (p *Panel) pruneUploads(ctx context.Context) (int, error) {
	rows, err := db.Table(uploadsTable).WhereNull("claimed_at").
		WhereLt("created_at", date.Now(ctx).UTC().Add(-unclaimedFor)).
		OrderBy("id").Limit(pruneBatch).Get[uploadRow](ctx)
	if err != nil {
		return 0, err
	}
	deleted := 0
	for _, row := range rows {
		used, err := p.fileInUse(ctx, row.Path)
		if err != nil {
			return deleted, err
		}
		if used {
			if _, err := db.Table(uploadsTable).WhereEq("id", row.ID).Update(ctx, db.Values{"claimed_at": date.Now(ctx).UTC()}); err != nil {
				return deleted, err
			}
			continue
		}
		disk := ""
		if row.Disk != nil {
			disk = *row.Disk
		}
		// A file already gone is no error: Delete succeeds without one.
		if err := storage.Use(disk).Delete(ctx, row.Path); err != nil {
			return deleted, err
		}
		if _, err := db.Table(uploadsTable).WhereEq("id", row.ID).Delete(ctx); err != nil {
			return deleted, err
		}
		deleted++
	}
	return deleted, nil
}

// fileInUse reports whether any record holds path: a File field's column
// of any resource (a single path or a gallery's JSON list, trashed records
// and every tenant included) or a row of the media table.
func (p *Panel) fileInUse(ctx context.Context, path string) (bool, error) {
	if p.usesMedia() {
		n, err := db.Table(mediaTable).WhereEq("path", path).Count(ctx)
		if err != nil || n > 0 {
			return n > 0, err
		}
	}
	for _, res := range p.cfg.Resources {
		table := res.tableName(ctx)
		if table == "" {
			// The table cannot be told: keep the file rather than guess.
			return true, nil
		}
		for _, f := range formOf(res) {
			if f.Spec().Type != "file" {
				continue
			}
			n, err := db.Table(table).WhereRaw(lg.Contains(ctx, f.Spec().Name, path)).Count(ctx)
			if err != nil || n > 0 {
				return n > 0, err
			}
		}
	}
	return false, nil
}

// pruneCommand is admin:prune-uploads: the hourly prune, run by hand.
type pruneCommand struct{ p *Panel }

func (*pruneCommand) Name() string { return "admin:prune-uploads" }

func (*pruneCommand) Description() string {
	return "Delete uploads no save has used for 24 hours (the scheduler runs this hourly)"
}

func (c *pruneCommand) Run(ctx context.Context, con *console.Console) error {
	n, err := c.p.pruneUploads(ctx)
	if err != nil {
		return err
	}
	con.Successf("Deleted %d unused uploads.", n)
	return nil
}
