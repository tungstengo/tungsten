package mcp

import (
	"log/slog"
	"reflect"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/lang"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

const accessSlug = "ai-access"

// access is the page of keys. A user sees their own; the super role sees
// everyone's in the tenant it works in, to revoke them, and makes only its
// own.
type access[U auth.Authenticatable] struct {
	admin.Base[storedKey]
	plugin *Plugin[U]
}

func (access[U]) Meta() admin.Meta {
	return admin.Meta{Slug: accessSlug, Label: "AI access", Singular: "key", Group: "System", Icon: "key", DefaultSort: "-created_at"}
}

func (access[U]) Table() []column.Column {
	return []column.Column{
		column.Text("name").Label("Name").Searchable(),
		column.Text("owner").Label("User").Searchable().VisibleTo(admin.IsSuper),
		column.Text("ending").Label("Ends in"),
		column.Date("last_used_at").Label("Last used").Since(),
		column.Date("expires_at").Label("Expires").Since(),
		column.Date("created_at").Label("Made").HiddenByDefault(),
	}
}

// Form names a key in the activity log. Can keeps it from being used: a key
// is made with New key and never edited.
func (access[U]) Form() []field.Field { return []field.Field{field.Text("name")} }

// Query leaves out the user's keys that ended with an old password: they
// look alive by their date.
func (access[U]) Query(r *web.Request, q *model.Builder[storedKey]) *model.Builder[storedKey] {
	id, now := auth.ID(r), ""
	if u := auth.User[U](r); u != nil {
		now = proof(u)
	}
	q = q.WhereEq("made_in", tenantOf(r))
	if admin.IsSuper(r) {
		return q.WhereGroup(func(q *model.Builder[storedKey]) *model.Builder[storedKey] {
			return q.Where("user_id", "!=", id).OrWhereEq("proof", now)
		})
	}
	return q.WhereEq("user_id", id).WhereEq("proof", now)
}

func (a access[U]) Can(r *web.Request, op admin.Op, _ *storedKey) error {
	switch op {
	case admin.OpView, admin.OpAction:
		if a.plugin.can != nil {
			return a.plugin.can(r)
		}
		return nil
	}
	return auth.Deny(lang.Get(r, "A key is made with New key, and revoked."))
}

// lifetimes are how long a key may work, in days. None is without an end.
var lifetimes = []field.Option{
	{Value: "1", Label: "1 day"},
	{Value: "7", Label: "7 days"},
	{Value: "30", Label: "30 days"},
	{Value: "90", Label: "90 days"},
	{Value: "365", Label: "1 year"},
}

func (a access[U]) Actions() []action.Action {
	return []action.Action{
		action.Header("new_key", "New key").Form(
			field.Text("name").Label("Name").Help("What will use it, such as Claude on my laptop.").Required().Max(60),
			field.Select("days").Label("Works for").Options(lifetimes).Default("90").Required(),
			field.CurrentPassword("password").Label("Your password").VisibleTo(hasPassword[U]),
		).Handle(a.plugin.newKey),
		action.Bulk("revoke", "Revoke").AlsoRow().Destructive().Confirm("Revoke? An assistant that uses it is out at once.").Handle(a.plugin.revoke),
	}
}

// hasPassword is false for a user who signs in through another service.
func hasPassword[U auth.Authenticatable](r *web.Request) bool {
	u := auth.User[U](r)
	return u != nil && (*u).AuthPassword() != ""
}

func (p *Plugin[U]) newKey(r *web.Request, in action.Input) (action.Result, error) {
	// A key would outlast the impersonation, and a demo account's password
	// is on the sign-in page.
	if admin.Behind(r) != "" {
		return action.Result{}, auth.Deny(lang.Get(r, "You are signed in as someone else: only they may make a key for their account."))
	}
	if admin.IsDemoAccount(r) {
		return action.Result{}, auth.Deny(lang.Get(r, "The demo account is shared, so it cannot make keys."))
	}
	days, err := strconv.Atoi(in.Values.String("days"))
	if err != nil {
		return action.Result{}, err
	}
	name := in.Values.String("name")
	key, err := p.make(r, name, time.Duration(days)*24*time.Hour)
	if err != nil {
		return action.Result{}, err
	}
	slog.InfoContext(r, "mcp: key made", "user", auth.ID(r), "ending", key[len(key)-4:], "days", days)
	return action.Result{
		Message: lang.Get(r, "Key for :name", "name", name),
		Reveal:  key,
		Note:    lang.Get(r, "Give it to the assistant with this address: :address", "address", r.Root()+p.address),
	}, nil
}

func (p *Plugin[U]) revoke(r *web.Request, in action.Input) (action.Result, error) {
	n, err := model.Query[storedKey]().WhereIn("id", in.IDs).Delete(r)
	if err != nil {
		return action.Result{}, err
	}
	slog.InfoContext(r, "mcp: keys revoked", "by", auth.ID(r), "keys", n)
	return action.Result{Message: lang.Get(r, "Revoked. An assistant that used it is out.")}, nil
}

// nameOf names a user by a Name or Email field, else by their ID.
func nameOf[U auth.Authenticatable](u *U) string {
	if v := reflect.ValueOf(u).Elem(); v.Kind() == reflect.Struct {
		for _, f := range []string{"Name", "Email"} {
			if fv := v.FieldByName(f); fv.IsValid() && fv.Kind() == reflect.String && fv.String() != "" {
				return fv.String()
			}
		}
	}
	return "#" + (*u).AuthIdentifier()
}
