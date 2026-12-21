package panel

import (
	"context"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"

	"hotel/models"
)

// Tenancy splits the panel by house: one works in one at a time, and sees
// nothing of the others.
func Tenancy() *admin.Tenancy {
	return &admin.Tenancy{Column: "hotel_id", Of: housesOf, Label: "House"}
}

// housesOf are the houses the signed-in user works in: all of them for the
// director, otherwise those they are put in.
func housesOf(r *web.Request) []admin.Tenant {
	u := models.CurrentUser(r)
	if u == nil {
		return nil
	}
	q := db.Table("hotels").OrderBy("position").Select("hotels.id", "hotels.name")
	if u.Role != models.Director {
		q = q.Join("hotel_user", "hotel_user.hotel_id", "=", "hotels.id").WhereEq("hotel_user.user_id", u.ID)
	}
	type row struct {
		ID   int64  `db:"id"`
		Name string `db:"name"`
	}
	rows, err := q.Get[row](r)
	if err != nil {
		return nil // no house, no way in
	}
	out := make([]admin.Tenant, len(rows))
	for i, h := range rows {
		out[i] = admin.Tenant{ID: h.ID, Name: h.Name}
	}
	return out
}

// house is the id of the house the request works in, 0 outside one.
func house(ctx context.Context) int64 {
	t, _ := admin.CurrentTenant(ctx)
	id, _ := t.ID.(int64)
	return id
}

var roles = []field.Option{
	{Value: models.Director, Label: "Director"},
	{Value: models.Manager, Label: "House manager"},
	{Value: models.Desk, Label: "Front desk"},
	{Value: models.Housekeeping, Label: "Housekeeping"},
}

// Roles say who may do what. The director changes them on the Roles page.
func Roles() *admin.Roles {
	all := func(resources ...string) []string {
		var out []string
		for _, r := range resources {
			for _, op := range []string{"view", "create", "update", "delete", "export", "action"} {
				out = append(out, r+":"+op)
			}
		}
		return out
	}
	return &admin.Roles{
		Of: func(r *web.Request) []string {
			if u := models.CurrentUser(r); u != nil {
				return []string{u.Role}
			}
			return nil
		},
		Super: models.Director, SuperLabel: "Director",
		List: []admin.Role{
			{Name: models.Manager, Label: "House manager", Grant: append(
				all("reservations", "guests", "ordered", "payments", "invoices", "cleanings", "faults", "seasons", "rate-plans", "offers", "extras", "room-types", "rooms", "dishes", "ways", "reviews", "inquiries"),
				"hotels:view", "hotels:update", "amenities:view")},
			{Name: models.Desk, Label: "Front desk", Grant: []string{
				"reservations:view", "reservations:update", "reservations:action", "guests:view", "guests:create", "guests:update", "ordered:view",
				"payments:view", "invoices:view", "cleanings:view", "faults:view", "faults:action", "rooms:action",
				"room-types:view", "rooms:view", "rate-plans:view", "extras:view", "dishes:view",
				"reviews:view", "inquiries:view", "inquiries:action"}},
			{Name: models.Housekeeping, Label: "Housekeeping", Grant: []string{
				"cleanings:view", "cleanings:action", "faults:view", "faults:action", "rooms:view", "rooms:action", "room-types:view"}},
		},
	}
}

// Staff are the people who work here, the director's to keep.
type Staff struct{ admin.Base[models.User] }

func (Staff) Meta() admin.Meta {
	return admin.Meta{Slug: "staff", Label: "Staff", Singular: "member of staff", Icon: "users", Group: "The group", DefaultSort: "name", Search: []string{"email"}}
}

// Can keeps the staff to the director, whatever the Roles page says: who
// may set roles may take them all.
func (Staff) Can(r *web.Request, op admin.Op, u *models.User) error {
	me := models.CurrentUser(r)
	if me == nil || me.Role != models.Director {
		return auth.Deny("The director keeps the staff.")
	}
	if op == admin.OpDelete && u != nil && u.ID == me.ID {
		return auth.Deny("You cannot delete yourself.")
	}
	return nil
}

func (Staff) Table() []column.Column {
	return []column.Column{
		column.Text("name").Label("Name").Sortable().Searchable(),
		column.Text("email").Label("Email"),
		column.Badge("role").Label("Role").Map(labels(roles)).Tones(map[any]string{models.Director: "accent", models.Manager: "positive"}),
		column.BelongsToMany("houses", "houses").Label("Houses").Display("name").Through("hotel_user", "user_id", "hotel_id"),
	}
}

func (Staff) Form() []field.Field {
	return []field.Field{
		field.Section("Who").Columns(2),
		field.Text("name").Label("Name").Required().Max(80),
		field.Email("email").Label("Email").Required().Unique("users", "email"),
		field.Password("password").Label("Password").Min(8).Help("Leave empty to keep the one they have."),
		field.Select("role").Label("Role").Options(roles).Required(),
		field.BelongsToMany("houses", "houses").Label("Houses").Display("name").Through("hotel_user", "user_id", "hotel_id").
			Help("The director works in all of them without this."),
	}
}

func (Staff) Filters() []filter.Filter {
	return []filter.Filter{filter.Select("role").Label("Role").Options(roles)}
}

// Houses is every house, for the director to put staff in.
type Houses struct{ admin.Base[models.Hotel] }

func (Houses) Meta() admin.Meta {
	return admin.Meta{Slug: "houses", Label: "Houses", Singular: "house", Icon: "building", Group: "The group", DefaultSort: "position"}
}

func (Houses) Can(r *web.Request, op admin.Op, _ *models.Hotel) error {
	if op != admin.OpView {
		return auth.Deny("A house is changed from inside it: pick it in the menu.")
	}
	me := models.CurrentUser(r)
	return auth.Allow(me != nil && me.Role == models.Director)
}

func (Houses) Table() []column.Column {
	return []column.Column{
		column.Text("name").Label("Name").Sortable(),
		column.Text("place").Label("Place"),
		column.Text("phone").Label("Phone"),
	}
}
