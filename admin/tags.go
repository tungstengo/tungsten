package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// Shared tags: a Tags field kept in the panel's tag tables instead of a
// model column, with suggestions as the user types.

// TagsMigration names the tag tables' migration; it is added when a form
// has a Shared Tags field.
const TagsMigration = "2026_12_06_000008_create_admin_tags_tables"

const (
	tagsTable     = "admin_tags"
	taggingsTable = "admin_taggables"
	taggedOp      = "tagged"
)

func createTagTables(ctx context.Context) error {
	if err := schema.Create(ctx, tagsTable, func(table *schema.Blueprint) {
		table.ID()
		table.String("type")
		table.String("name")
		table.String("slug")
		table.Timestamps()
		table.Unique("type", "slug")
	}); err != nil {
		return err
	}
	return schema.Create(ctx, taggingsTable, func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("tag_id").References(tagsTable).CascadeOnDelete()
		table.String("resource")
		table.String("record_id")
		table.Integer("position")
		table.Index("resource", "record_id")
		table.Index("tag_id", "resource")
	})
}

type tagRow struct {
	ID   int64  `db:"id"`
	Name string `db:"name"`
	Slug string `db:"slug"`
}

type taggingRow struct {
	RecordID string `db:"record_id"`
	Name     string `db:"name"`
	Pool     string `db:"pool"`
}

// tagKey is how tags are told apart: "Vegan", " vegan" and "VEGAN" are one
// tag, "C", "C++" and "C#" are three.
func tagKey(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

// tagSlugs are the slugs a tag may be stored under, the first of them that
// was free: the plain one, which "C", "C++" and "C#" share, or one of its
// own. A slug is only where a tag is looked for; its name says which it is.
func tagSlugs(name string) []string {
	sum := sha256.Sum256([]byte(tagKey(name)))
	own := hex.EncodeToString(sum[:8])
	slug := tagSlug(name)
	if slug == "" {
		return []string{own}
	}
	return []string{slug, slug + "-" + own}
}

// findTag is the tag of a pool that name names, read through q, a query of
// the tag table.
func findTag(ctx context.Context, q *db.Query, typ, name string) (tagRow, bool, error) {
	rows, err := q.WhereEq("type", typ).WhereIn("slug", tagSlugs(name)).OrderBy("id").Get[tagRow](ctx)
	if err != nil {
		return tagRow{}, false, err
	}
	i := slices.IndexFunc(rows, func(t tagRow) bool { return tagKey(t.Name) == tagKey(name) })
	if i < 0 {
		return tagRow{}, false, nil
	}
	return rows[i], true, nil
}

// makeTag is the tag of a pool that name names, created if the pool does not
// have it yet.
func makeTag(ctx context.Context, typ, name string) (tagRow, error) {
	tag, ok, err := findTag(ctx, db.Table(tagsTable), typ, name)
	now := time.Now()
	for _, slug := range tagSlugs(name) {
		if ok || err != nil {
			return tag, err
		}
		// The unique (type, slug) index keeps one row where another tag has
		// this slug, or another save creates the same tag at this moment. The
		// lock is for the latter: MySQL shows a transaction what others have
		// committed since it began only when it reads with one.
		if _, err = db.Table(tagsTable).InsertOrIgnore(ctx, db.Values{"type": typ, "name": name, "slug": slug, "created_at": now, "updated_at": now}); err != nil {
			return tagRow{}, err
		}
		tag, ok, err = findTag(ctx, db.Table(tagsTable).SharedLock(), typ, name)
	}
	if err == nil && !ok {
		err = fmt.Errorf("admin: tag %q was not saved", name)
	}
	return tag, err
}

// tagSlug is a tag's plain slug. Letters keep their accents (ş, ü), runs of
// anything else become one dash.
func tagSlug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			dash = false
		case !dash && b.Len() > 0:
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

// tagType is the pool a Shared field's tags live in: its type, and under
// tenancy the current tenant, so one tenant's tag names never show as
// another's suggestions.
func tagType(ctx context.Context, shared string) string {
	if t, ok := CurrentTenant(ctx); ok {
		return shared + "@" + fmt.Sprint(t.ID)
	}
	return shared
}

// maxTagLength is the most characters one tag may have.
const maxTagLength = 100

func isSharedTags(s def.Field) bool { return s.Type == "tags" && s.Shared != "" }

func hasSharedTags(res Resource) bool {
	return slices.ContainsFunc(formOf(res), func(f field.Field) bool { return isSharedTags(fieldDef(f)) })
}

// hasPool tells whether a field or column of res shows the pool's tags.
func hasPool(res Resource, pool string) bool {
	return slices.ContainsFunc(formOf(res), func(f field.Field) bool { s := fieldDef(f); return isSharedTags(s) && s.Shared == pool }) ||
		slices.ContainsFunc(append(specs(res.Table()), detailOf(res)...), func(c def.Column) bool { return c.Type == "tags" && c.Shared == pool })
}

func (p *Panel) usesTags() bool {
	return slices.ContainsFunc(p.cfg.Resources, hasSharedTags)
}

// TagsOf returns a record's tags in a Shared Tags field, in order. pool is
// the field's name, or the name its Shared gives: "product" for
// field.Tags("topics").Shared("product").
//
//	topics, err := admin.TagsOf(ctx, "products", product.ID, "topics")
//
// With Config.Tenancy it reads the current tenant's tags in a panel request
// and, on the app's own pages and in jobs, the tags of the record's tenant.
func TagsOf(ctx context.Context, resource string, recordID any, pool string) ([]string, error) {
	key := fmt.Sprint(recordID)
	all, err := tagsFor(ctx, resource, []string{key}, pool)
	return all[key], err
}

// inPool reports whether a tag's type is this pool, whose ever: outside a
// panel request there is no current tenant, and a record is one tenant's.
func inPool(tagType, shared string) bool {
	return tagType == shared || strings.HasPrefix(tagType, shared+"@")
}

// tagsFor reads each record's tags for one field, by record id. A field's
// tags are told from another's on the same record by their type.
func tagsFor(ctx context.Context, resource string, keys []string, shared string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(keys) == 0 {
		return out, nil
	}
	q := db.Table(taggingsTable).Join(tagsTable, tagsTable+".id", "=", taggingsTable+".tag_id").
		Select(taggingsTable+".record_id as record_id", tagsTable+".name as name", tagsTable+".type as pool").
		WhereEq(taggingsTable+".resource", resource).
		WhereIn(taggingsTable+".record_id", keys)
	_, inRequest := ctx.Value(panelKey{}).(*Panel)
	if inRequest {
		q = q.WhereEq(tagsTable+".type", tagType(ctx, shared))
	}
	rows, err := q.OrderBy(taggingsTable + ".record_id").OrderBy(taggingsTable + ".position").Get[taggingRow](ctx)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if inRequest || inPool(r.Pool, shared) {
			out[r.RecordID] = append(out[r.RecordID], r.Name)
		}
	}
	return out, nil
}

// sharedTagList splits a Tags value ("a, b", as normalize leaves it) into
// names, each tag once.
func sharedTagList(v any) []string {
	s, _ := v.(string)
	var out, seen []string
	for _, part := range strings.Split(s, ",") {
		name := strings.Join(strings.Fields(part), " ")
		key := tagKey(name)
		if key == "" || slices.Contains(seen, key) {
			continue
		}
		seen = append(seen, key)
		out = append(out, name)
	}
	return out
}

// takeTags moves the Shared Tags values out of a form's values (they are
// not model columns), written by syncTags.
func takeTags(fields []field.Field, values map[string]any) map[string][]string {
	out := map[string][]string{}
	for _, f := range fields {
		s := fieldDef(f)
		if !isSharedTags(s) {
			continue
		}
		if v, ok := values[s.Name]; ok {
			out[s.Name] = sharedTagList(v)
		}
		delete(values, s.Name)
	}
	return out
}

// syncTags makes each Shared field's tags on the record what the save
// sent, in order, creating tags the pool does not have yet.
func (p *Panel) syncTags(r *web.Request, res Resource, fields []field.Field, key string, taken map[string][]string) error {
	for _, f := range fields {
		s := fieldDef(f)
		names, ok := taken[s.Name]
		if !isSharedTags(s) || !ok {
			continue
		}
		typ := tagType(r, s.Shared)
		// This field's links go; the same record's other fields keep theirs.
		pool := db.Table(tagsTable).Select("id").WhereEq("type", typ)
		if _, err := db.Table(taggingsTable).WhereEq("resource", res.Meta().Slug).WhereEq("record_id", key).
			WhereIn("tag_id", pool).Delete(r); err != nil {
			return err
		}
		for pos, name := range names {
			tag, err := makeTag(r, typ, name)
			if err != nil {
				return err
			}
			if err := db.Table(taggingsTable).Insert(r, db.Values{"tag_id": tag.ID, "resource": res.Meta().Slug, "record_id": key, "position": pos}); err != nil {
				return err
			}
		}
	}
	return nil
}

// detachTags removes a record's tag links when it is deleted for good.
func detachTags(r *web.Request, res Resource, key string) error {
	_, err := db.Table(taggingsTable).WhereEq("resource", res.Meta().Slug).WhereEq("record_id", key).Delete(r)
	return err
}

// sharedTagsColumn fills a Shared Tags column's value on each row as
// "a, b", the shape a Tags column shows.
func (p *Panel) sharedTagsColumn(r *web.Request, res Resource, c def.Column, rows []map[string]any) error {
	keys := make([]string, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, fmt.Sprint(deref(row["id"])))
	}
	all, err := tagsFor(r, res.Meta().Slug, keys, c.Shared)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if names := all[fmt.Sprint(deref(row["id"]))]; len(names) > 0 {
			row[c.Name] = strings.Join(names, ", ")
		} else {
			row[c.Name] = nil
		}
	}
	return nil
}

// tagSuggestions answers GET {path}/api/tags/{resource}/{field}?q=: the
// pool's tags in use, most used first, those starting with q before those
// containing it.
func (p *Panel) tagSuggestions(r *web.Request) *web.Response {
	res, ok := p.bySlug[r.PathValue("resource")]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	if err := res.permits(r, res, OpView); err != nil {
		return web.Fail(err)
	}
	var spec *def.Field
	for _, f := range formFor(r, res) {
		if s := fieldDef(f); s.Name == r.PathValue("field") && isSharedTags(s) {
			spec = &s
		}
	}
	if spec == nil {
		for _, f := range filtersFor(r, res) {
			if f.Name == r.PathValue("field") && f.Type == "tags" && f.Shared != "" {
				spec = &def.Field{Type: "tags", Name: f.Name, Shared: f.Shared}
			}
		}
	}
	if spec == nil {
		return web.Abort(http.StatusNotFound)
	}
	type suggestion struct {
		Name string `db:"name" json:"name"`
		Uses int64  `db:"uses" json:"uses"`
	}
	q := db.Table(tagsTable).Join(taggingsTable, taggingsTable+".tag_id", "=", tagsTable+".id").
		Select(tagsTable+".name as name").SelectRaw("count(*) as uses").
		WhereEq(tagsTable+".type", tagType(r, spec.Shared)).GroupBy(tagsTable + ".name")
	// Only tags this user may see are suggested: of each resource sharing
	// the pool that they may open and that shows them its tags, those on the
	// rows its scope shows.
	type source struct {
		slug string
		ids  *db.Query
	}
	var sources []source
	for _, other := range p.cfg.Resources {
		if !tellsPool(r, other, spec.Shared) {
			continue
		}
		ids, err := other.scopedIDs(r, other, listQuery{})
		if err != nil {
			continue // not theirs to see
		}
		sources = append(sources, source{other.Meta().Slug, ids})
	}
	if len(sources) == 0 {
		return lg.JSON(map[string]any{"data": []suggestion{}})
	}
	q = q.WhereGroup(func(g *db.Query) *db.Query {
		for _, src := range sources {
			g = g.OrWhereGroup(func(one *db.Query) *db.Query {
				return one.WhereEq(taggingsTable+".resource", src.slug).
					WhereIn(taggingsTable+".record_id", db.TableSub(src.ids, "s").SelectRaw(lg.TextID(r, "s.id")))
			})
		}
		return g
	})
	if term := tagKey(r.URL.Query().Get("q")); term != "" {
		sql, args := lg.Contains(r, tagsTable+".name", term)
		q = q.WhereRaw(sql, args...)
		// The tag that was typed is offered however little it is used.
		typed, ok, err := findTag(r, db.Table(tagsTable), tagType(r, spec.Shared), term)
		if err != nil {
			return web.Fail(err)
		}
		if ok {
			q = q.OrderByRaw("min(case when "+lg.Quote(r, tagsTable+".id")+" = ? then 0 else 1 end)", typed.ID)
		}
		if slug := tagSlug(term); slug != "" {
			sql, args = lg.MatchOrder(r, tagsTable+".slug", slug)
			q = q.OrderByRaw(sql, args...)
		}
	}
	rows, err := q.OrderByRaw("count(*) desc").OrderBy(tagsTable + ".name").Limit(20).Get[suggestion](r)
	if err != nil {
		return web.Fail(err)
	}
	if rows == nil {
		rows = []suggestion{}
	}
	return lg.JSON(map[string]any{"data": rows})
}

// tellsPool reports whether the resource shows this user the pool's tags on
// its records: in a column or a filter, or in its form alone, which is for
// those who may use it. A column may show the pool under another name than
// the field's.
func tellsPool(r *web.Request, res Resource, pool string) bool {
	hidden, formOnly := hiddenValues(r, res), onlyInForm(res)
	inColumn := slices.ContainsFunc(slices.Concat(tableFor(r, res), detailFor(r, res)), func(c def.Column) bool { return c.Type == "tags" && c.Shared == pool })
	for _, f := range formOf(res) {
		s := fieldDef(f)
		if !isSharedTags(s) || s.Shared != pool || slices.Contains(hidden, s.Name) {
			continue
		}
		if inColumn || !slices.Contains(formOnly, s.Name) || res.permits(r, res, OpUpdate) == nil || res.permits(r, res, OpCreate) == nil {
			return true
		}
	}
	return slices.ContainsFunc(filtersFor(r, res), func(f def.Filter) bool { return f.Type == "tags" && f.Shared == pool })
}

// tagFilterValue is what a Tags filter's condition carries: the pool and
// the tag's name, as tagKey writes it.
type tagFilterValue struct {
	Shared, Name string
}

func (v tagFilterValue) String() string { return v.Shared + ":" + v.Name }
