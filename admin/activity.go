package admin

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/numeric"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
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

// Change is one field's value before and after an update.
type Change struct {
	From any `json:"from"`
	To   any `json:"to"`
}

// logActivity records one write. A failure to log is reported but never
// fails the write the user asked for.
func (p *Panel) logActivity(r *web.Request, res Resource, recordID any, title, action string, changes any) {
	p.insertActivity(r, res, action, p.tellListeners(r, res, recordID, title, action, changes)...)
}

// insertActivity writes entries that tellListeners made, if any.
func (p *Panel) insertActivity(r *web.Request, res Resource, action string, rows ...db.Values) {
	if slices.Contains([]string{activityCreated, activityUpdated, activityImported}, action) {
		p.nameLogged(r, res, rows)
	}
	for _, row := range rows {
		b, err := json.Marshal(row["changes"])
		if s := string(b); err != nil || s == "{}" || s == "null" {
			row["changes"] = nil
		} else {
			row["changes"] = s
		}
	}
	if err := db.Table(activityTable).Insert(r, rows...); err != nil {
		slog.ErrorContext(r, "admin: could not log activity", "resource", res.Meta().Slug, "action", action, "entries", len(rows), "error", err)
	}
}

// tellListeners dispatches one write, and returns its entry for the activity
// log, none where the panel keeps no log.
func (p *Panel) tellListeners(r *web.Request, res Resource, recordID any, title, action string, changes any) []db.Values {
	// Listeners (the app's, a plugin's) hear of every write, log or not.
	e := RecordChanged{Resource: res.Meta().Slug, RecordID: fmt.Sprint(recordID), Title: title, Action: action, UserID: auth.ID(r)}
	switch c := changes.(type) {
	case map[string]Change:
		e.Changes = namedChanges(c)
	case map[string]any:
		e.Values = namedValues(c)
	}
	dispatchChange(r, e)
	if !p.cfg.ActivityLog {
		return nil
	}
	values := db.Values{
		"resource":   res.Meta().Slug,
		"record_id":  fmt.Sprint(recordID),
		"title":      nilIfEmpty(title),
		"action":     action,
		"user_id":    nilIfEmpty(auth.ID(r)),
		"user_name":  nil,
		"changes":    changes, // as JSON once insertActivity has named its relations
		"created_at": date.Now(r),
	}
	if p.cfg.User != nil {
		values["user_name"] = nilIfEmpty(plainName(p.cfg.User(r).Name))
	}
	// Someone signed in as another user is named first: the change is theirs.
	if by := p.behind(r); by != "" {
		name, _ := values["user_name"].(string)
		values["user_name"] = plainName(by) + " → " + cmp.Or(name, "#"+auth.ID(r))
	}
	if s := tenantOf(r); s != nil {
		values["tenant"] = fmt.Sprint(s.current.ID)
	}
	return []db.Values{values}
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// loggedValues is what a create records: the written values, with secrets
// masked. Each is as the model holds it; a form that writes no model's row,
// an action's say, has none.
func loggedValues(model reflect.Type, fields []field.Field, values map[string]any) map[string]any {
	out := map[string]any{}
	for _, f := range fields {
		s := fieldDef(f)
		v, ok := values[s.Name]
		if !ok || !fieldDef(f).IsInput() {
			continue
		}
		if s.Type == "password" {
			v = "••••••"
		} else if model != nil {
			v = lg.Held(model, s.Name, v)
		}
		out[s.Name] = loggable(v)
	}
	return out
}

// diff lists the fields an update changed, old against new; a password
// shows only that it changed. Both sides are as the model holds them.
func diff(model reflect.Type, fields []field.Field, before, after map[string]any) map[string]Change {
	out := map[string]Change{}
	for _, f := range fields {
		s := fieldDef(f)
		next, ok := after[s.Name]
		if !ok || !fieldDef(f).IsInput() {
			continue
		}
		if s.Type == "password" {
			out[s.Name] = Change{From: "••••••", To: "••••••"}
			continue
		}
		prev := before[s.Name]
		if sameValue(prev, next) {
			continue
		}
		out[s.Name] = Change{From: loggable(prev), To: loggable(lg.Held(model, s.Name, next))}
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
	na, okA := a.(numeric.Decimal)
	nb, okB := b.(numeric.Decimal)
	if okA && okB { // 12.5 typed over 12.50 is no change
		return na.Equal(nb)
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
	case date.Date:
		return t.In(time.UTC), true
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
	case *date.Date:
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
	if t, ok := asTime(v); ok {
		return t.Format(time.RFC3339)
	}
	return deref(v)
}

type activityRow struct {
	ID        int64     `json:"id"`
	Resource  string    `json:"resource"`
	RecordID  string    `json:"record_id" db:"record_id"`
	Title     *string   `json:"title"`
	Action    string    `json:"action"`
	UserID    *string   `json:"-" db:"user_id"`
	UserName  *string   `json:"user_name" db:"user_name"`
	Changes   *string   `json:"-"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

type activityItem struct {
	activityRow
	Changes json.RawMessage `json:"changes,omitempty"`
	// Yours marks what the signed-in user did, so the feed can say so. An
	// entry written while someone was signed in as them is not theirs, and
	// neither is anything while the reader is someone else signed in as them.
	Yours bool `json:"yours"`
}

// The log's entries about the panel itself, next to "roles". No resource's
// slug can be one of these.
const (
	settingsEntries = ResourceSettings
	accountEntries  = ResourceAccount
	rolesEntries    = ResourceRoles
	// legacyRoles is how changes to the matrix were written before
	// alpha.36, when an app's own resource could share the name.
	legacyRoles = "roles"
)

// logPanel records a change to the panel's own pages, by the names of what
// changed.
func (p *Panel) logPanel(r *web.Request, entries, title, action string, names ...string) {
	var changes any
	if len(names) > 0 {
		changes = map[string]any{"fields": names}
	}
	p.logActivity(r, formOnly[settingsModel]{slug: entries}, "", title, action, changes)
}

// logAccount records a change the signed-in user made to their own account.
func (p *Panel) logAccount(r *web.Request, action string, names ...string) {
	p.logPanel(r, accountEntries, "", action, names...)
}

// Standin is a Plugin under which a user works signed in as another, as the
// impersonation plugin. The activity log names the one behind the change.
type Standin interface {
	// Behind names who is really at the keyboard, or is empty when the
	// signed-in user is.
	Behind(r *web.Request) string
}

// Behind names who is really at the keyboard when the request's user is
// signed in as another through a Standin, such as an admin the
// impersonation plugin has let in as a customer. It is empty when the user
// is there themselves, and outside a panel request. A plugin refuses what
// only the user themselves should do, such as making a key that would
// outlive the impersonation.
func Behind(r *web.Request) string {
	p, ok := r.Context().Value(panelKey{}).(*Panel)
	if !ok {
		return ""
	}
	return p.behind(r)
}

func (p *Panel) behind(r *web.Request) string {
	for _, plugin := range p.cfg.Plugins {
		if s, ok := plugin.(Standin); ok {
			if name := s.Behind(r); name != "" {
				return name
			}
		}
	}
	return ""
}

// ActivityAccess is how much of the activity log a user reads; see
// Config.ActivityAccess. Its zero value is the least.
type ActivityAccess int

const (
	// ActivityNone keeps the log from the user: they have no activity page
	// and see no history on a record's page.
	ActivityNone ActivityAccess = iota
	// ActivitySeen shows the entries about records the user may see, in the
	// trash too. Once a record is gone for good, nobody can tell whose it
	// was: where a resource's Query or Can decide who sees what, its
	// entries are then left out.
	ActivitySeen
	// ActivityAll adds the entries about records that are gone, of every
	// resource the user may view. It is for who answers for the whole
	// panel: such an entry may be about a record their Query would hide.
	ActivityAll
)

// activityAccess is how much of the log the request's user reads.
func (p *Panel) activityAccess(r *web.Request) ActivityAccess {
	switch {
	case !p.cfg.ActivityLog:
		return ActivityNone
	case p.cfg.ActivityAccess != nil:
		return p.cfg.ActivityAccess(r)
	case IsSuper(r):
		return ActivityAll
	}
	return ActivitySeen
}

const (
	activityPage = 25
	// activityScan is how many entries one answer looks through for those
	// the user may read: each may cost a query.
	activityScan = 200
)

// activity answers GET {path}/api/activity: the latest entries of the
// resources the user may view, 25 at a time; ?resource= and &record= narrow
// it to one resource or one record (which the user must be able to see).
// "next" is the ?before= of the entries after these, or null. It says
// nothing of how many there are: the entries about records this user may
// not open can only be told apart one by one, and a total would count them.
func (p *Panel) activity(r *web.Request) *web.Response {
	if !p.cfg.ActivityLog {
		return web.Abort(http.StatusNotFound)
	}
	access := p.activityAccess(r)
	if access <= ActivityNone {
		return web.Fail(auth.Deny(tell(r, "You may not open this.")))
	}
	var slugs []string
	for _, res := range p.visible(r) {
		slugs = append(slugs, res.Meta().Slug)
	}
	// Changes to the role matrix are for the role that makes them.
	if p.cfg.Roles != nil && superOnly(r) == nil {
		slugs = append(slugs, rolesEntries)
		if _, taken := p.bySlug[legacyRoles]; !taken {
			slugs = append(slugs, legacyRoles)
		}
	}
	if p.settingsAllowed(r) == nil {
		slugs = append(slugs, settingsEntries)
	}
	if Super(r) == nil {
		slugs = append(slugs, accountEntries)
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
			if res, ok := p.bySlug[slug]; ok {
				if visible, err := p.recordRead(r, res, record, access); err != nil {
					return failRecord(err)
				} else if !visible {
					return web.Abort(http.StatusNotFound)
				}
			}
			q = q.WhereEq("record_id", record)
		}
	}

	if before, err := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64); err == nil {
		q = q.WhereLt("id", before)
	}

	me, behind := auth.ID(r), p.behind(r) != ""
	rows, err := q.OrderByDesc("id").Limit(activityScan + 1).Get[activityRow](r)
	if err != nil {
		return web.Fail(err)
	}
	if len(rows) == 0 {
		// A record that is not there and never was: nothing is known of it.
		if res, ok := p.bySlug[r.URL.Query().Get("resource")]; ok {
			if key := r.URL.Query().Get("record"); key != "" {
				if _, err := res.readable(r, res, key, nil); errors.Is(err, errNotFound) {
					return web.Abort(http.StatusNotFound)
				}
			}
		}
	}
	items := make([]activityItem, 0, activityPage)
	// A record's entries are often next to each other: whether it may be
	// seen is asked once.
	seen := map[[2]string]bool{}
	updatable := map[[2]string]bool{}
	hidden, formOnly := map[string][]string{}, map[string][]string{}
	var next any
	for i, row := range rows {
		if len(items) == activityPage || i == activityScan {
			next = rows[i-1].ID
			break
		}
		record := [2]string{row.Resource, row.RecordID}
		visible, asked := seen[record]
		if !asked {
			visible = p.entryVisible(r, row, access)
			seen[record] = visible
		}
		if !visible {
			continue
		}
		item := activityItem{activityRow: row, Yours: yours(row, me, behind)}
		if res, ok := p.bySlug[row.Resource]; ok {
			names, asked := hidden[row.Resource]
			if !asked {
				names = hiddenValues(r, res)
				hidden[row.Resource], formOnly[row.Resource] = names, onlyInForm(res)
			}
			if own := formOnly[row.Resource]; !item.Yours && tellsOf(res, row, own) {
				may, asked := updatable[record]
				if !asked {
					may = mayUpdate(r, res, row.RecordID)
					updatable[record] = may
				}
				if !may {
					names = append(slices.Clip(names), own...)
				}
			}
			if f, ok := nameField(res); ok && slices.Contains(names, f.Name) {
				item.Title = nil
			}
			if row.Changes != nil && valuesOpen(res, row, item.Yours, access) {
				item.Changes = visibleChanges(append(slices.Clip(names), hiddenInputs(r, res, row.Action)...), *row.Changes)
			}
		}
		items = append(items, item)
	}
	if err := p.nameRelated(r, items); err != nil {
		return web.Fail(err)
	}
	return lg.JSON(map[string]any{"data": items, "next": next})
}

// tellsOf reports whether an entry gives a value of one of the fields: in
// what was written to the record, or as its name. What an action was given
// is its own form's.
func tellsOf(res Resource, row activityRow, fields []string) bool {
	written := row.Changes != nil && slices.Contains([]string{activityCreated, activityUpdated, activityImported}, row.Action)
	name, named := nameField(res)
	return slices.ContainsFunc(fields, func(field string) bool {
		return written && strings.Contains(*row.Changes, strconv.Quote(field)) || named && row.Title != nil && name.Name == field
	})
}

// plainName is a user's name without the arrow, which in the log says that
// someone was signed in as another user: users may choose their own name.
func plainName(name string) string { return strings.ReplaceAll(name, "→", "-") }

// yours tells whether the signed-in user made the entry themselves.
func yours(row activityRow, me string, behind bool) bool {
	if behind || me == "" || row.UserID == nil || *row.UserID != me {
		return false
	}
	// "admin → Ayşe": done by someone signed in as this user.
	return row.UserName == nil || !strings.Contains(*row.UserName, " → ")
}

// entryVisible decides, entry by entry, what the resource's own rules let
// this user see: an entry about a record only if they may view that record
// (its Query scope and Can), one about a record that is gone only when the
// resource has no per-record rules or the user reads the whole log.
func (p *Panel) entryVisible(r *web.Request, row activityRow, access ActivityAccess) bool {
	res, ok := p.bySlug[row.Resource]
	if !ok {
		// The panel's own entries: the query left out those not for this user.
		return slices.Contains([]string{rolesEntries, legacyRoles, settingsEntries, accountEntries}, row.Resource)
	}
	if row.RecordID == "" {
		return res.permits(r, res, OpView) == nil
	}
	visible, err := p.recordRead(r, res, row.RecordID, access)
	return err == nil && visible
}

// recordRead tells whether the user may read what the log says of a record.
// The error is why not, for a record that is there.
func (p *Panel) recordRead(r *web.Request, res Resource, key string, access ActivityAccess) (bool, error) {
	_, err := res.readable(r, res, key, nil)
	if !errors.Is(err, errNotFound) {
		return err == nil, err
	}
	if res.permits(r, res, OpView) != nil {
		return false, nil
	}
	if !res.rowScoped(res) {
		return true, nil
	}
	if access < ActivityAll {
		return false, nil
	}
	// Not found for this user is either gone or kept from them.
	there, err := res.stored(r, key)
	return !there, err
}

// valuesOpen reports whether the user may read what an entry's action was
// given. A header action's entry names no record, so nothing else can tell
// whose data it is about: where each user sees records of their own, what
// was typed is for who typed it and for who reads the whole log.
func valuesOpen(res Resource, row activityRow, yours bool, access ActivityAccess) bool {
	return row.RecordID != "" || !res.rowScoped(res) || yours || access >= ActivityAll
}

// nameField is the field the log and a refused action name a record by:
// the form's first text field.
func nameField(res Resource) (def.Field, bool) {
	for _, f := range formOf(res) {
		if s := fieldDef(f); s.Type == "text" {
			return s, true
		}
	}
	return def.Field{}, false
}

// titleFor names a record for the log by its first text field, read
// before a delete or after a write. It is a snapshot: the log keeps the
// name the record had then. A user who may not see that field, or the
// column of its name, logs no name: the next text field would be shown to
// readers it is hidden from, who are asked about the first one only
// (nameField).
func (p *Panel) titleFor(r *web.Request, res Resource, key string) string {
	// The name costs a query: only the log or a listener needs it.
	if !p.cfg.ActivityLog && !changeHeard(r) {
		return ""
	}
	return recordName(r, res, key)
}

// recordName is the record's first text field as the user sees it, or ""
// when there is none or it is hidden from them.
func recordName(r *web.Request, res Resource, key string) string {
	f, ok := nameField(res)
	if !ok || slices.Contains(hiddenValues(r, res), f.Name) {
		return ""
	}
	values, err := res.find(r, res, key, []string{f.Name})
	if err != nil || values[f.Name] == nil {
		return ""
	}
	return displayText(r, values[f.Name])
}
