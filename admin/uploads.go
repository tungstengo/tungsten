package admin

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"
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

// A run takes unclaimed uploads pruneBatch at a time until none is left, or
// until pruneTime has passed: the next run goes on where it stopped. One
// batch an hour would be fewer than a single user may upload in it.
const (
	pruneBatch = 500
	pruneTime  = 10 * time.Minute
)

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
		t := fieldDef(f).Type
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

// takeQuota notes the upload of a file about to be stored at path, unless
// it takes the user past their quota. Looking and noting are one step, or
// files sent at the same moment would all find the same room.
func (p *Panel) takeQuota(r *web.Request, disk, path string, size int64) (over bool, quota int, err error) {
	lock := cache.Lock("admin-upload-quota:"+uploader(r), 10*time.Second)
	if err := lock.Block(r, 15*time.Second); err != nil {
		return false, 0, err
	}
	defer func() {
		if _, err := lock.Release(r); err != nil {
			slog.WarnContext(r, "admin: the upload lock frees itself in a few seconds", "error", err)
		}
	}()
	if over, quota, err = p.overQuota(r, size); err != nil || over {
		return over, quota, err
	}
	return false, quota, noteUpload(r, disk, path, size)
}

// dropUpload forgets the note of a file that was not stored after all. One
// that stays behind counts for a day and is then pruned.
func dropUpload(r *web.Request, path string) {
	if _, err := db.Table(uploadsTable).WhereEq("path", path).Delete(r); err != nil {
		slog.ErrorContext(r, "admin: an upload that failed is still noted", "path", path, "error", err)
	}
}

// noteUpload records a file of the upload endpoint.
func noteUpload(r *web.Request, disk, path string, size int64) error {
	var d any
	if disk != "" {
		d = disk
	}
	return db.Table(uploadsTable).Insert(r, db.Values{
		"disk": d, "path": path, "user_id": uploader(r), "size": size, "created_at": date.Now(r).UTC(),
	})
}

// uploadWaits reports whether no save has put the upload in a record yet.
func uploadWaits(ctx context.Context, path string) (bool, error) {
	return db.Table(uploadsTable).WhereEq("path", path).WhereNull("claimed_at").Exists(ctx)
}

// uploadClaimed reports whether a save has put the upload in a record. One
// sent before the panel kept its note is not known to be.
func uploadClaimed(ctx context.Context, path string) (bool, error) {
	return db.Table(uploadsTable).WhereEq("path", path).WhereNotNull("claimed_at").Exists(ctx)
}

// uploader is who an upload counts against: the user, or the address of a
// guest (the endpoint is behind the panel's guard, so rarely one).
func uploader(r *web.Request) string {
	if id := auth.ID(r); id != "" {
		return id
	}
	return r.IPNetwork()
}

// fileTaken refuses a save whose file another save has put in a record since
// the form was checked.
type fileTaken struct{ field string }

func (e *fileTaken) Error() string {
	return fmt.Sprintf("admin: a file sent for %s is in another record already", e.field)
}

// claimOnce claims the files that go in one record alone: a Private field's
// and a Media field's new ones. The form's check has looked whether they are
// free, but two saves at once both pass it. Here, in the save's transaction,
// the note's row is locked by whoever claims it first; the other save waits
// for that one, finds it claimed and is refused. key is the record an update
// writes, "" for a create.
func claimOnce(r *web.Request, res Resource, fields []field.Field, key string, values map[string]any, media map[string]mediaList) error {
	for _, f := range fields {
		s := fieldDef(f)
		var paths []string
		switch {
		case s.Type == "file" && s.Private:
			paths = sentFiles(values[s.Name])
			if len(paths) == 0 || key == "" {
				break
			}
			// What the record holds already is its own. It is read with the
			// row locked: another save of this record may just have put the
			// file there.
			if _, err := res.lockedVersion(r, res, key); err != nil {
				return err
			}
			current, err := res.find(r, res, key, []string{s.Name})
			if err != nil {
				return err
			}
			kept := storedFiles(current[s.Name])
			paths = slices.DeleteFunc(paths, func(path string) bool { return slices.Contains(kept, path) })
		case s.Type == mediaType:
			for _, m := range media[s.Name] {
				if m.ID == 0 {
					paths = append(paths, m.Path)
				}
			}
		}
		if len(paths) == 0 {
			continue
		}
		// Sorted, two saves of the same files wait for each other in turn.
		slices.Sort(paths)
		paths = slices.Compact(paths)
		claimed, err := db.Table(uploadsTable).WhereIn("path", paths).WhereNull("claimed_at").
			Update(r, db.Values{"claimed_at": date.Now(r).UTC()})
		if err != nil {
			return err
		}
		if claimed == int64(len(paths)) {
			continue
		}
		// An upload sent before the panel kept its note has none to claim.
		noted, err := db.Table(uploadsTable).WhereIn("path", paths).Count(r)
		if err != nil {
			return err
		}
		if int64(noted) > claimed {
			return &fileTaken{field: s.Name}
		}
	}
	return nil
}

// sentFiles are the paths a save gives a File field: one, or a gallery's
// list, as a list or as the JSON the column will hold.
func sentFiles(value any) []string {
	paths := storedFiles(value)
	if list, ok := value.(fileList); ok {
		paths = slices.Clone(list)
	}
	return slices.DeleteFunc(paths, func(path string) bool { return path == "" })
}

// claimUploads marks the files a save has put in a record as claimed, so
// the prune leaves them be. It runs in the save's transaction: a save that
// rolls back claims nothing.
func claimUploads(r *web.Request, fields []field.Field, values map[string]any, media map[string]mediaList) error {
	var paths []string
	for _, f := range fields {
		s := fieldDef(f)
		switch s.Type {
		case "file":
			paths = append(paths, sentFiles(values[s.Name])...)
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
// have missed its claim, the file is kept and claimed instead. A file its
// disk does not delete keeps its note for the next run and holds up no
// other. It returns how many files it deleted.
func (p *Panel) pruneUploads(ctx context.Context) (int, error) {
	run := pruneRun{}
	for start := time.Now(); time.Since(start) < pruneTime; {
		looked, err := p.pruneSome(ctx, &run)
		if err != nil {
			return run.deleted, err
		}
		if looked < pruneBatch {
			break
		}
	}
	if run.failed > 0 {
		return run.deleted, fmt.Errorf("admin: %d unused uploads could not be deleted, the first: %w", run.failed, run.first)
	}
	return run.deleted, nil
}

// pruneRun is how far one run of pruneUploads has come.
type pruneRun struct {
	last            int64 // the id of the last upload it looked at
	deleted, failed int
	first           error // why the first that failed did
}

// pruneSome is one batch of pruneUploads: the uploads after the last one
// that run looked at.
func (p *Panel) pruneSome(ctx context.Context, run *pruneRun) (looked int, err error) {
	rows, err := db.Table(uploadsTable).WhereNull("claimed_at").
		WhereLt("created_at", date.Now(ctx).UTC().Add(-unclaimedFor)).
		WhereGt("id", run.last).OrderBy("id").Limit(pruneBatch).Get[uploadRow](ctx)
	if err != nil {
		return 0, err
	}
	for _, row := range rows {
		run.last = row.ID
		used, err := p.fileInUse(ctx, row.Path)
		if err != nil {
			return len(rows), err
		}
		if used {
			if _, err := db.Table(uploadsTable).WhereEq("id", row.ID).Update(ctx, db.Values{"claimed_at": date.Now(ctx).UTC()}); err != nil {
				return len(rows), err
			}
			continue
		}
		disk := ""
		if row.Disk != nil {
			disk = *row.Disk
		}
		// A file already gone is no error: Delete succeeds without one.
		if err := lg.DeleteFile(ctx, disk, row.Path); err != nil {
			run.failed++
			run.first = cmp.Or(run.first, err)
			continue
		}
		if _, err := db.Table(uploadsTable).WhereEq("id", row.ID).Delete(ctx); err != nil {
			return len(rows), err
		}
		run.deleted++
	}
	return len(rows), nil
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
			if fieldDef(f).Type != "file" {
				continue
			}
			sql, args := lg.Contains(ctx, fieldDef(f).Name, path)
			n, err := db.Table(table).WhereRaw(sql, args...).Count(ctx)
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
	con.Successf("Deleted %d unused uploads.", n)
	return err
}
