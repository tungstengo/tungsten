package admin

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// Op names what a user is doing to a resource, for its Can method.
type Op string

// Every operation has its own Op, so a Can that denies one (OpDelete) never
// silently allows a near one (OpForceDelete). Write Can as an allow list
// (switch op { case OpView, OpCreate: return nil }; return deny) and a
// new Op in a later version stays denied until you allow it.
const (
	OpView   Op = "view"
	OpCreate Op = "create"
	OpUpdate Op = "update"
	// OpDelete moves a record to the trash, or deletes it when the
	// resource has no SoftDeletes.
	OpDelete Op = "delete"
	// OpRestore takes a record out of the trash.
	OpRestore Op = "restore"
	// OpForceDelete deletes a trashed record for good.
	OpForceDelete Op = "force_delete"
	// OpExport downloads the list as CSV (on top of OpView).
	OpExport Op = "export"
	// OpImport creates records from a CSV file (on top of OpCreate for
	// each).
	OpImport Op = "import"
	// OpAction is running a custom action; ActionName(r) names it.
	OpAction Op = "action"
)

// ActionName is the custom action an OpAction asks about.
func ActionName(r *web.Request) string {
	if name, ok := r.Context().Value(actionNameKey{}).(string); ok {
		return name
	}
	return r.PathValue("action")
}

type actionNameKey struct{}

// asking is r for a question about an action that is not being run.
func asking(r *web.Request, name string) *web.Request {
	return r.WithContext(context.WithValue(r.Context(), actionNameKey{}, name))
}

// A resource may narrow and guard what its users reach with two optional
// methods, both typed on its model T:
//
//	// Query narrows every query the panel makes for the resource: lists,
//	// counts, pickers, and loading a record by id (so other rows 404).
//	func (Companies) Query(r *web.Request, q *model.Builder[models.Company]) *model.Builder[models.Company]
//
//	// Can allows or denies op on record. record is nil when the question is
//	// about the resource as a whole: may this user list it, create one, …
//	func (Companies) Can(r *web.Request, op admin.Op, record *models.Company) error
type (
	querier[T any] interface {
		Query(r *web.Request, q *model.Builder[T]) *model.Builder[T]
	}
	canner[T any] interface {
		Can(r *web.Request, op Op, record *T) error
	}
)

func (Base[T]) modelType() reflect.Type { return reflect.TypeFor[T]() }

// tableName is the model's table, or "" if it cannot be told.
func (Base[T]) tableName(ctx context.Context) string { return lg.Table[T](ctx) }

// typedMethods are the optional methods typed on the model, for the
// startup signature check (methods.go).
func (Base[T]) typedMethods() []optionalMethod {
	m := reflect.TypeFor[T]().String()
	return []optionalMethod{
		{"Query", func(r Resource) bool { _, ok := r.(querier[T]); return ok }, fmt.Sprintf("Query(r *web.Request, q *model.Builder[%s]) *model.Builder[%s]", m, m),
			queryLike[T]},
		{"Can", func(r Resource) bool { _, ok := r.(canner[T]); return ok }, fmt.Sprintf("Can(r *web.Request, op admin.Op, record *%s) error", m),
			canLike},
	}
}

// rowScoped reports whether the resource decides per record who sees what
// (a Query or a Can method): then a record that is gone can no longer be
// checked, and what the log says of it is shown to nobody but the readers
// of the whole log (ActivityAll).
func (Base[T]) rowScoped(self Resource) bool {
	_, queried := self.(querier[T])
	_, checked := self.(canner[T])
	return queried || checked
}

// readable is find for a record that may be in the trash: what the log asks
// before it shows an entry about it, and a Private file before it opens.
func (b Base[T]) readable(r *web.Request, self Resource, rawKey string, columns []string) (map[string]any, error) {
	m, err := b.one(r, rawKey, b.queried(r, self))
	if err != nil {
		return nil, err
	}
	if err := b.can(r, self, OpView, m); err != nil {
		return nil, err
	}
	return lg.Values(m, columns), nil
}

// stored reports whether a record is there at all, for whomever. A key the
// model cannot have counts as there: nothing is known of it.
func (b Base[T]) stored(r *web.Request, rawKey string) (bool, error) {
	key, err := lg.ParseKey(b.modelType(), rawKey)
	if err != nil {
		return true, nil
	}
	n, err := model.Query[T]().WhereEq("id", key).Count(r)
	return n > 0, err
}

// trashedUser reports whether the signed-in user is a record of the
// resource that is in its trash. Laravel for Go signs in whoever has a row,
// and knows nothing of a trash.
func (Base[T]) trashedUser(r *web.Request, self Resource) bool {
	if !self.Meta().SoftDeletes {
		return false
	}
	if _, account := lg.Account(new(T)); !account {
		return false
	}
	u := lg.SignedInAs[T](r)
	return u != nil && deref(lg.Values(u, []string{deletedAt})[deletedAt]) != nil
}

// scoped starts a query through the resource's Query method, if it has one,
// leaving out a SoftDeletes resource's trashed records.
func (b Base[T]) scoped(r *web.Request, self Resource) *model.Builder[T] {
	q := b.queried(r, self)
	if self.Meta().SoftDeletes {
		q = q.WhereNull(deletedAt)
	}
	return q
}

// trashed is scoped's opposite for a SoftDeletes resource: only its trash.
func (b Base[T]) trashed(r *web.Request, self Resource) *model.Builder[T] {
	return b.queried(r, self).WhereNotNull(deletedAt)
}

func (b Base[T]) queried(r *web.Request, self Resource) *model.Builder[T] {
	q := model.Query[T]()
	// A model split by tenant shows only the current tenant's rows, before
	// the resource's own Query narrows further. The panel's own forms are not
	// split: a user of several tenants has one row, in one of them, and their
	// profile is that row in each.
	_, own := self.(panelForm)
	if s := tenantOf(r); s != nil && !own && lg.HasColumn(b.modelType(), s.column) {
		q = q.WhereEq(s.column, s.current.ID)
	}
	// Scope puts what Query adds in parentheses and keeps what stood before
	// it. Without it an OR in Query reaches past the tenant and past the
	// "and id = ?" that finds one record: opening, saving or deleting one
	// would take another. A Query that builds on a query of its own instead
	// of q keeps to the tenant too.
	if s, ok := self.(querier[T]); ok {
		q = q.Scope(func(q *model.Builder[T]) *model.Builder[T] { return s.Query(r, q) })
	}
	return q
}

const deletedAt = "deleted_at"

// can asks the resource's Can method, if it has one; without one, everything
// the panel's CanAccess let in is allowed.
func (Base[T]) can(r *web.Request, self Resource, op Op, record *T) error {
	// The role matrix first, when the panel has one: both must allow. The
	// panel's own forms (profile, settings, roles, a page's form) are not
	// in the matrix; each has its own check.
	if _, own := self.(panelForm); !own {
		if err := matrixAllows(r, self.Meta().Slug, op); err != nil {
			return err
		}
	}
	if record != nil && (op == OpUpdate || op == OpDelete || op == OpRestore || op == OpForceDelete) {
		if err := keepsDemoAccount(r, record); err != nil {
			return err
		}
	}
	if c, ok := self.(canner[T]); ok {
		return c.Can(r, op, record)
	}
	return nil
}

// permits answers Can for the resource as a whole (a nil record).
func (b Base[T]) permits(r *web.Request, self Resource, op Op) error {
	return b.can(r, self, op, nil)
}

// load finds one record inside the resource's scope; a key outside it is
// errNotFound, as if the row did not exist.
func (b Base[T]) load(r *web.Request, self Resource, rawKey string) (*T, error) {
	return b.one(r, rawKey, b.reachable(r, self))
}

// reachable are the records r may ask for by their key: the list's, or for
// an action InTrash the trashed ones.
func (b Base[T]) reachable(r *web.Request, self Resource) *model.Builder[T] {
	if lookingInTrash(r, self) {
		return b.trashed(r, self)
	}
	return b.scoped(r, self)
}

type trashKey struct{}

// inTrash is r for an action InTrash: res's records are looked up among the
// trashed ones, under the same Query, tenant and Can, and one that is in
// the list is not found.
func inTrash(r *web.Request, res Resource) *web.Request {
	return r.WithContext(context.WithValue(r.Context(), trashKey{}, res.Meta().Slug))
}

func lookingInTrash(r *web.Request, self Resource) bool {
	slug, ok := r.Context().Value(trashKey{}).(string)
	return ok && slug == self.Meta().Slug && self.Meta().SoftDeletes
}

// one is the record of q with the key.
func (b Base[T]) one(r *web.Request, rawKey string, q *model.Builder[T]) (*T, error) {
	key, err := lg.ParseKey(b.modelType(), rawKey)
	if err != nil {
		return nil, errNotFound
	}
	rows, err := q.WhereEq("id", key).Limit(1).Get(r)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errNotFound
	}
	return &rows[0], nil
}

// authorize loads a record in scope and checks op on it.
func (b Base[T]) authorize(r *web.Request, self Resource, op Op, rawKey string) error {
	_, err := b.authorized(r, self, op, rawKey)
	return err
}

// authorized is authorize, and returns the record's id as the database has
// it: MySQL finds the text id "A1" under "a1" too.
func (b Base[T]) authorized(r *web.Request, self Resource, op Op, rawKey string) (any, error) {
	m, err := b.load(r, self, rawKey)
	if err != nil {
		return nil, err
	}
	return lg.Values(m, []string{"id"})["id"], b.can(r, self, op, m)
}

func (b Base[T]) find(r *web.Request, self Resource, rawKey string, columns []string) (map[string]any, error) {
	m, err := b.load(r, self, rawKey)
	if err != nil {
		return nil, err
	}
	if err := b.can(r, self, OpView, m); err != nil {
		return nil, err
	}
	return lg.Values(m, append([]string{"id"}, columns...)), nil
}

// lockedVersion reads the record's updated_at with its row locked until the
// transaction r runs in ends, so an edit checked against it cannot cross
// another one (SQLite, which locks the whole database on write, ignores the
// row lock).
func (b Base[T]) lockedVersion(r *web.Request, self Resource, rawKey string) (string, error) {
	key, err := lg.ParseKey(b.modelType(), rawKey)
	if err != nil || !lg.HasColumn(b.modelType(), "updated_at") {
		return "", nil
	}
	rows, err := b.scoped(r, self).WhereEq("id", key).LockForUpdate().Limit(1).Get(r)
	if err != nil || len(rows) == 0 {
		return "", err
	}
	return versionOf(lg.Values(&rows[0], []string{"updated_at"})), nil
}

func (b Base[T]) create(r *web.Request, self Resource, values map[string]any) (any, error) {
	var m T
	for col, v := range values {
		if err := lg.Set(&m, col, v); err != nil {
			return nil, fmt.Errorf("setting %s: %w", col, err)
		}
	}
	// A new record belongs to the tenant it was made in.
	if s := tenantOf(r); s != nil && lg.HasColumn(b.modelType(), s.column) {
		if err := lg.Set(&m, s.column, s.current.ID); err != nil {
			return nil, fmt.Errorf("setting the tenant %s: %w", s.column, err)
		}
	}
	if err := b.can(r, self, OpCreate, &m); err != nil {
		return nil, err
	}
	if err := model.Create(r, &m); err != nil {
		return nil, err
	}
	noteDemoAccount(r, &m)
	return lg.Values(&m, []string{"id"})["id"], nil
}

// update writes the columns of values that change, and no other: a right or
// a password set by another request since the record was read stays as that
// request left it. The row is locked from the reading to the write, so what
// Can was asked about is what is changed.
func (b Base[T]) update(r *web.Request, self Resource, rawKey string, values map[string]any) error {
	return db.Transaction(r, func(ctx context.Context) error {
		r := r.WithContext(ctx)
		m, err := b.one(r, rawKey, b.scoped(r, self).LockForUpdate())
		if err != nil {
			return err
		}
		if err := b.can(r, self, OpUpdate, m); err != nil {
			return err
		}
		next, changed := *m, make([]string, 0, len(values))
		for col, v := range values {
			if s := tenantOf(r); col == "id" || (s != nil && col == s.column) {
				continue // a record keeps its id and stays in its tenant
			}
			if err := lg.Set(&next, col, v); err != nil {
				return fmt.Errorf("setting %s: %w", col, err)
			}
			changed = append(changed, col)
		}
		// Can is asked again about the record as it would be saved: a rule
		// such as "editors change drafts only" holds for the change itself.
		if err := b.can(r, self, OpUpdate, &next); err != nil {
			return err
		}
		noteDemoAccount(r, m)
		return model.Update(r, m, lg.Stored(&next, changed))
	})
}

// remove deletes a record, or moves it to the trash. As in update, the row is
// locked from the reading on: a record that another request publishes while
// Can is asked about the draft is not deleted as one.
func (b Base[T]) remove(r *web.Request, self Resource, rawKey string) error {
	return db.Transaction(r, func(ctx context.Context) error {
		r := r.WithContext(ctx)
		m, err := b.one(r, rawKey, b.reachable(r, self).LockForUpdate())
		if err != nil {
			return err
		}
		if err := b.can(r, self, OpDelete, m); err != nil {
			return err
		}
		if self.Meta().SoftDeletes {
			if err := mayTrash(r, m); err != nil {
				return err
			}
			return model.Update(r, m, db.Values{deletedAt: date.Now(r)})
		}
		return model.Delete(r, m)
	})
}

// restore takes a record out of the trash. It needs the delete permission:
// whoever may throw a record away may take it back.
func (b Base[T]) restore(r *web.Request, self Resource, rawKey string) error {
	return db.Transaction(r, func(ctx context.Context) error {
		r := r.WithContext(ctx)
		m, err := b.lockTrashed(r, self, rawKey, OpRestore)
		if err != nil {
			return err
		}
		return model.Update(r, m, db.Values{deletedAt: nil})
	})
}

// forceRemove deletes a trashed record for good.
func (b Base[T]) forceRemove(r *web.Request, self Resource, rawKey string) error {
	return db.Transaction(r, func(ctx context.Context) error {
		r := r.WithContext(ctx)
		m, err := b.lockTrashed(r, self, rawKey, OpForceDelete)
		if err != nil {
			return err
		}
		return model.Delete(r, m)
	})
}

// lockTrashed finds a record in the trash, checks the delete permission and
// keeps the row locked until r's transaction ends.
func (b Base[T]) lockTrashed(r *web.Request, self Resource, rawKey string, op Op) (*T, error) {
	if !self.Meta().SoftDeletes {
		return nil, errNotFound
	}
	key, err := lg.ParseKey(b.modelType(), rawKey)
	if err != nil {
		return nil, errNotFound
	}
	rows, err := b.trashed(r, self).WhereEq("id", key).LockForUpdate().Limit(1).Get(r)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errNotFound
	}
	return &rows[0], b.can(r, self, op, &rows[0])
}

// options lists rows for a BelongsTo picker, inside this resource's scope:
// those matching search on the display column, or the rows with the given
// ids (to label current values).
func (b Base[T]) options(r *web.Request, self Resource, display, search string, ids []string, limit int) ([]field.Option, error) {
	display = displayColumn(b.modelType(), display)
	if !lg.HasColumn(b.modelType(), display) {
		return nil, fmt.Errorf("display column %q is not a column of %s", display, b.modelType().Name())
	}
	// A resource the user may not view lends no rows to pickers or labels;
	// tables then show its ids as "#3".
	if b.permits(r, self, OpView) != nil {
		return []field.Option{}, nil
	}

	query := b.scoped(r, self)
	// A column hidden from this user is hidden as a label too: the rows can
	// still be picked, by their number, and searched for by it.
	hidden := slices.Contains(hiddenValues(r, self), display)
	if hidden {
		display = "id"
	}
	switch {
	case len(ids) > 0:
		keys := make([]any, 0, len(ids))
		for _, raw := range ids {
			if key, err := lg.ParseKey(b.modelType(), raw); err == nil {
				keys = append(keys, key)
			}
		}
		if len(keys) == 0 {
			return []field.Option{}, nil
		}
		query = query.WhereIn("id", keys)
	case strings.TrimSpace(search) != "":
		term := strings.TrimSpace(search)
		if hidden {
			key, err := lg.ParseKey(b.modelType(), strings.TrimPrefix(term, "#"))
			if err != nil {
				return []field.Option{}, nil
			}
			query = query.WhereEq("id", key)
		} else if slices.Contains(translatableNames(formOf(self)), display) {
			sql, args := lg.ContainsTranslated(r, display, term, contentLocalesOf(r))
			query = query.WhereRaw(sql, args...)
		} else {
			sql, args := lg.Contains(r, display, term)
			query = query.WhereRaw(sql, args...)
		}
	}

	rows, err := query.OrderBy(display).OrderBy("id").Limit(limit).Get(r)
	if err != nil {
		return nil, err
	}

	var days map[string]bool // read once a label is a time
	out := make([]field.Option, 0, len(rows))
	for _, row := range rows {
		v := lg.Values(&row, []string{"id", display})
		if _, ok := deref(v[display]).(time.Time); ok {
			if days == nil {
				if days, err = lg.DateColumns(r, self.tableName(r)); err != nil {
					return nil, err
				}
			}
			v[display] = localTime(v[display], viewerZone(r), days[display])
		}
		label := displayText(r, v[display])
		if hidden {
			label = fmt.Sprintf("#%v", v["id"])
		}
		out = append(out, field.Option{Value: v["id"], Label: label})
	}
	return out, nil
}

// exists reports whether a row with the key is inside this resource's scope,
// so a BelongsTo field cannot point at a row its user may not see.
func (b Base[T]) exists(r *web.Request, self Resource, rawKey string) (bool, error) {
	key, err := lg.ParseKey(b.modelType(), rawKey)
	if err != nil || b.permits(r, self, OpView) != nil {
		return false, nil
	}
	n, err := b.scoped(r, self).WhereEq("id", key).Count(r)
	return n > 0, err
}

// byLabel finds the rows whose display column equals label, in any case
// (LIKE without wildcards), for imports that name a related row by its
// label; a translated one by its name in any language, each an option of its
// own. Like options, it offers nothing from a resource the user may not view.
func (b Base[T]) byLabel(r *web.Request, self Resource, display, label string) ([]field.Option, error) {
	display = displayColumn(b.modelType(), display)
	if !lg.HasColumn(b.modelType(), display) || b.permits(r, self, OpView) != nil || slices.Contains(hiddenValues(r, self), display) {
		return []field.Option{}, nil
	}
	var locales []string
	if slices.Contains(translatableNames(formOf(self)), display) {
		locales = contentLocalesOf(r)
	}
	sql, args := lg.EqualsTranslated(r, display, label, locales)
	rows, err := b.scoped(r, self).WhereRaw(sql, args...).OrderBy("id").Limit(50).Get(r)
	if err != nil {
		return nil, err
	}
	out := make([]field.Option, 0, len(rows))
	for _, row := range rows {
		v := lg.Values(&row, []string{"id", display})
		if locales == nil {
			out = append(out, field.Option{Value: v["id"], Label: def.Text(deref(v[display]))})
			continue
		}
		said := translationsOf(deref(v[display]), "")
		for _, l := range append([]string{""}, locales...) {
			if said[l] != "" {
				out = append(out, field.Option{Value: v["id"], Label: said[l]})
			}
		}
	}
	return out, nil
}

// displayGuesses are the columns that name a row, tried in order when a
// BelongsTo leaves Display out: an order has a number, a coupon a code.
var displayGuesses = []string{"name", "title", "label", "number", "code", "email"}

// displayColumn is display, or when it is empty the first of
// displayGuesses the model has, else its id.
func displayColumn(t reflect.Type, display string) string {
	if display != "" {
		return display
	}
	for _, c := range displayGuesses {
		if lg.HasColumn(t, c) {
			return c
		}
	}
	return "id"
}
