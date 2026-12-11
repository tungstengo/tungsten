package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/pagination"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
)

// The activity log keeps who changed which record, how and when. It is off
// unless Config.ActivityLog is set; then the panel adds the migration that
// creates its table, and every write through the panel adds a row.
const activityTable = "admin_activity"

// ActivityMigration names the activity table's migration, for apps that
// list their migrations.
const ActivityMigration = "2026_12_05_000000_create_admin_activity_table"

// ActivityTenantMigration adds the tenant to each entry, for Tenancy: an
// entry names a record and its changes, which another tenant must not see.
const ActivityTenantMigration = "2026_12_06_000006_add_tenant_to_admin_activity_table"

func addActivityTenant(ctx context.Context) error {
	return schema.Alter(ctx, activityTable, func(table *schema.Blueprint) {
		table.String("tenant").Nullable()
		table.Index("tenant")
	})
}

const (
	activityCreated  = "created"
	activityUpdated  = "updated"
	activityDeleted  = "deleted"
	activityRestore  = "restored"
	activityForce    = "force_deleted"
	activityImported = "imported"
)

func createActivityTable(ctx context.Context) error {
	return schema.Create(ctx, activityTable, func(table *schema.Blueprint) {
		table.ID()
		table.String("resource")
		table.String("record_id")
		table.String("title").Nullable()
		table.String("action")
		table.String("user_id").Nullable()
		table.String("user_name").Nullable()
		table.Text("changes").Nullable()
		table.Timestamp("created_at")
		table.Index("resource", "record_id")
	})
}

// change is one field's before and after in an update.
type change struct {
	From any `json:"from"`
	To   any `json:"to"`
}

// logActivity records one write. A failure to log is reported but never
// fails the write the user asked for.
func (p *Panel) logActivity(r *web.Request, res Resource, recordID any, title, action string, changes any) {
	// Listeners (the app's, a plugin's) hear of every write, log or not.
	if err := dispatchChange(r, RecordChanged{Resource: res.Meta().Slug, RecordID: fmt.Sprint(recordID), Action: action, UserID: auth.ID(r)}); err != nil {
		slog.ErrorContext(r, "admin: a RecordChanged listener failed", "resource", res.Meta().Slug, "action", action, "error", err)
	}
	if !p.cfg.ActivityLog {
		return
	}
	values := db.Values{
		"resource":   res.Meta().Slug,
		"record_id":  fmt.Sprint(recordID),
		"title":      nilIfEmpty(title),
		"action":     action,
		"user_id":    nilIfEmpty(auth.ID(r)),
		"user_name":  nil,
		"changes":    nil,
		"created_at": date.Now(r),
	}
	if p.cfg.User != nil {
		values["user_name"] = nilIfEmpty(p.cfg.User(r).Name)
	}
	if s := tenantOf(r); s != nil {
		values["tenant"] = fmt.Sprint(s.current.ID)
	}
	if changes != nil {
		if b, err := json.Marshal(changes); err == nil && string(b) != "{}" && string(b) != "null" {
			values["changes"] = string(b)
		}
	}
	if err := db.Table(activityTable).Insert(r, values); err != nil {
		slog.ErrorContext(r, "admin: could not log activity", "resource", res.Meta().Slug, "action", action, "error", err)
	}
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// loggedValues is what a create records: the written values, with secrets
// masked.
func loggedValues(fields []field.Field, values map[string]any) map[string]any {
	out := map[string]any{}
	for _, f := range fields {
		s := f.Spec()
		v, ok := values[s.Name]
		if !ok || !f.IsInput() {
			continue
		}
		if s.Type == "password" {
			v = "••••••"
		}
		out[s.Name] = loggable(v)
	}
	return out
}

// diff lists the fields an update changed, old against new; a password
// shows only that it changed.
func diff(fields []field.Field, before, after map[string]any) map[string]change {
	out := map[string]change{}
	for _, f := range fields {
		s := f.Spec()
		next, ok := after[s.Name]
		if !ok || !f.IsInput() {
			continue
		}
		if s.Type == "password" {
			out[s.Name] = change{From: "••••••", To: "••••••"}
			continue
		}
		prev := before[s.Name]
		if sameValue(prev, next) {
			continue
		}
		out[s.Name] = change{From: loggable(prev), To: loggable(next)}
	}
	return out
}

func sameValue(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	ta, okA := asTime(a)
	tb, okB := asTime(b)
	if okA && okB {
		return ta.Equal(tb)
	}
	sa, sb := fmt.Sprint(deref(a)), fmt.Sprint(deref(b))
	if sa == sb {
		return true
	}
	// JSON text (a Repeater, KeyValue or CheckboxList) written by someone
	// else, a seeder say, may order its keys or space itself differently
	// from the panel: the same content is no change.
	return sameJSON(sa, sb)
}

func sameJSON(a, b string) bool {
	if !looksJSON(a) || !looksJSON(b) {
		return false
	}
	var va, vb any
	if json.Unmarshal([]byte(a), &va) != nil || json.Unmarshal([]byte(b), &vb) != nil {
		return false
	}
	return reflect.DeepEqual(va, vb)
}

func looksJSON(s string) bool {
	s = strings.TrimSpace(s)
	return strings.HasPrefix(s, "[") || strings.HasPrefix(s, "{")
}

func asTime(v any) (time.Time, bool) {
	switch t := deref(v).(type) {
	case time.Time:
		return t, true
	}
	return time.Time{}, false
}

// deref reads through the pointers nullable model fields use.
func deref(v any) any {
	switch p := v.(type) {
	case *string:
		if p != nil {
			return *p
		}
	case *int64:
		if p != nil {
			return *p
		}
	case *time.Time:
		if p != nil {
			return *p
		}
	case *bool:
		if p != nil {
			return *p
		}
	case *float64:
		if p != nil {
			return *p
		}
	default:
		return v
	}
	return nil
}

func loggable(v any) any {
	v = deref(v)
	if t, ok := v.(time.Time); ok {
		return t.Format(time.RFC3339)
	}
	return v
}

type activityRow struct {
	ID        int64     `json:"id"`
	Resource  string    `json:"resource"`
	RecordID  string    `json:"record_id" db:"record_id"`
	Title     *string   `json:"title"`
	Action    string    `json:"action"`
	UserName  *string   `json:"user_name" db:"user_name"`
	Changes   *string   `json:"-"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

type activityItem struct {
	activityRow
	Changes json.RawMessage `json:"changes,omitempty"`
}

// activity answers GET {path}/api/activity: the latest entries of the
// resources the user may view, 25 a page; ?resource= and &record= narrow
// it to one resource or one record (which the user must be able to see).
func (p *Panel) activity(r *web.Request) *web.Response {
	if !p.cfg.ActivityLog {
		return web.Abort(http.StatusNotFound)
	}
	var slugs []string
	for _, res := range p.visible(r) {
		slugs = append(slugs, res.Meta().Slug)
	}
	// Changes to the role matrix are for the role that makes them.
	if p.cfg.Roles != nil && superOnly(r) == nil {
		slugs = append(slugs, "roles")
	}
	q := db.Table(activityTable).WhereIn("resource", slugs)
	// Under Tenancy, only the current tenant's entries; one logged before
	// Tenancy was turned on has no tenant and shows in none.
	if s := tenantOf(r); s != nil {
		q = q.WhereEq("tenant", fmt.Sprint(s.current.ID))
	}

	if slug := r.URL.Query().Get("resource"); slug != "" {
		if !slices.Contains(slugs, slug) {
			return web.Abort(http.StatusNotFound)
		}
		q = q.WhereEq("resource", slug)
		if record := r.URL.Query().Get("record"); record != "" {
			res := p.bySlug[slug]
			if err := res.authorize(r, res, OpView, record); err != nil {
				return failRecord(err)
			}
			q = q.WhereEq("record_id", record)
		}
	}

	page, err := q.OrderByDesc("id").Paginate[activityRow](r, pagination.Page{Number: atoi(r.URL.Query().Get("page"), 1), Size: 25})
	if err != nil {
		return web.Fail(err)
	}
	items := make([]activityItem, 0, len(page.Items()))
	for _, row := range page.Items() {
		if !p.entryVisible(r, row) {
			continue
		}
		item := activityItem{activityRow: row}
		if res, ok := p.bySlug[row.Resource]; ok && titleHidden(r, res) {
			item.Title = nil
		}
		if row.Changes != nil {
			if res, ok := p.bySlug[row.Resource]; ok {
				item.Changes = visibleChanges(r, res, *row.Changes)
			}
		}
		items = append(items, item)
	}
	return web.JSON(map[string]any{
		"data":         items,
		"current_page": page.CurrentPage(),
		"last_page":    page.LastPage(),
		"total":        page.Total(),
	})
}

// entryVisible decides, entry by entry, what the resource's own rules let
// this user see: an entry about a record only if they may view that record
// (its Query scope and Can), one about a record that is gone only when the
// resource has no per-record rules. A page may so hold fewer than 25.
func (p *Panel) entryVisible(r *web.Request, row activityRow) bool {
	res, ok := p.bySlug[row.Resource]
	if !ok {
		return row.Resource == "roles" // checked by the query: only the super role gets it
	}
	if row.RecordID == "" {
		return res.permits(r, res, OpView) == nil
	}
	err := res.authorize(r, res, OpView, row.RecordID)
	if errors.Is(err, errNotFound) {
		return !res.rowScoped(res) && res.permits(r, res, OpView) == nil
	}
	return err == nil
}

// titleHidden reports whether the field the log names records by is one
// this user may not see.
func titleHidden(r *web.Request, res Resource) bool {
	for _, f := range formOf(res) {
		if f.Spec().Type == "text" {
			return !fieldVisible(r, f)
		}
	}
	return false
}

// titleFor names a record for the log by its first text field, read
// before a delete or after a write. It is a snapshot: the log keeps the
// name the record had then.
func (p *Panel) titleFor(r *web.Request, res Resource, key string) string {
	if !p.cfg.ActivityLog {
		return ""
	}
	for _, f := range formFor(r, res) {
		if s := f.Spec(); s.Type == "text" {
			values, err := res.find(r, res, key, []string{s.Name})
			if err != nil || values[s.Name] == nil {
				return ""
			}
			return displayText(r, values[s.Name])
		}
	}
	return ""
}
