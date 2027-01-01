package panel

import (
	"context"
	"fmt"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"

	"hotel/booking"
	"hotel/models"
)

// Seasons move the price of a night. What is already booked keeps its price.
type Seasons struct{ admin.Base[models.Season] }

func (Seasons) Meta() admin.Meta {
	return admin.Meta{Slug: "seasons", Label: "Seasons", Singular: "season", Icon: "calendar", Group: "Prices", DefaultSort: "first_night"}
}

func (Seasons) Table() []column.Column {
	return []column.Column{
		column.Text("name").Label("Name").Sortable().Searchable(),
		column.Date("first_night").Label("First night").Sortable(),
		column.Date("last_night").Label("Last night").Sortable(),
		column.Number("percent").Label("Price, %").Sortable(),
		column.Number("min_nights").Label("Nights at least"),
	}
}

func (Seasons) Form() []field.Field {
	return []field.Field{
		field.Section("The season").Columns(2),
		field.Text("name").Label("Name").Required().Max(60).Help("Guests see it: “Christmas: stays of 3 nights or more.”"),
		field.Date("first_night").Label("First night").Required(),
		field.Date("last_night").Label("Last night").Required().Help("Counts as well."),
		field.Number("percent").Label("Price, %").Required().Min(-80).Max(300).Help("30 makes a night 30% dearer, -15 makes it 15% cheaper."),
		field.Number("min_nights").Label("Nights at least").Default(1).Required().Min(1).Max(14).Help("For stays that begin in this season. Where two seasons overlap, the shorter one counts."),
	}
}

// RatePlans are the ways to buy a room.
type RatePlans struct{ admin.Base[models.RatePlan] }

func (RatePlans) Meta() admin.Meta {
	return admin.Meta{Slug: "rate-plans", Label: "Rates", Singular: "rate", Icon: "banknote", Group: "Prices", DefaultSort: "position"}
}

func (RatePlans) Table() []column.Column {
	return []column.Column{
		column.Text("name").Label("Name").Sortable(),
		column.Text("summary").Label("What the guest reads"),
		column.Number("percent").Label("Price, %"),
		column.Boolean("refundable").Label("Can be cancelled"),
		column.Toggle("published").Label("On sale"),
	}
}

func (RatePlans) Form() []field.Field {
	return []field.Field{
		field.Section("The rate").Columns(2),
		field.Text("name").Label("Name").Required().Max(60),
		field.Text("summary").Label("What the guest reads").Required().Max(160),
		field.Number("percent").Label("Price, %").Default(0).Required().Min(-80).Max(100),
		field.Number("position").Label("Order").Default(0).Required().Help("The first is what the site suggests."),
		field.Toggle("refundable").Label("The guest can cancel").Default(true),
		field.Toggle("published").Label("On sale").Default(true),
	}
}

// Offers are codes. The count of uses is the booking package's to keep.
type Offers struct{ admin.Base[models.Offer] }

func (Offers) Meta() admin.Meta {
	return admin.Meta{Slug: "offers", Label: "Offers", Singular: "offer", Icon: "ticket", Group: "Prices", DefaultSort: "-last_day"}
}

func (Offers) Table() []column.Column {
	return []column.Column{
		column.Text("code").Label("Code").Searchable(),
		column.Text("name").Label("For").Searchable(),
		column.Number("percent").Label("Off the room, %"),
		column.Date("first_day").Label("From").Sortable(),
		column.Date("last_day").Label("Until").Sortable(),
		column.Number("uses").Label("Used").Sortable(),
		column.Number("max_uses").Label("At most"),
		column.Toggle("active").Label("Active"),
	}
}

func (Offers) Form() []field.Field {
	return []field.Field{
		field.Section("The offer").Columns(2),
		field.Text("name").Label("For").Required().Max(80).Help("Seen by staff: “Friends of the ferry line”."),
		// One offer's within its house, which the table's index sees to: a
		// Unique rule looks across all the houses.
		field.Text("code").Label("Code").Required().Max(20).Regex(`^[A-Z0-9]+$`).Help("Capitals and digits. Guests may type it in small letters."),
		field.Number("percent").Label("Off the room, %").Required().Min(1).Max(90),
		field.Date("first_day").Label("From").Required().Help("The days on which it can be used to book, whenever the stay is."),
		field.Date("last_day").Label("Until").Required(),
		field.Number("min_nights").Label("Nights at least").Default(1).Required().Min(1).Max(30),
		field.Number("max_uses").Label("Bookings at most").Min(1).Help("Leave empty for as many as come."),
		field.Toggle("active").Label("Active").Default(true),
	}
}

func (Offers) Relations() []admin.Relation {
	return []admin.Relation{admin.HasMany("reservations", "offer_id").Label("Booked with it")}
}

var per = []field.Option{
	{Value: models.PerStay, Label: "Once a stay"},
	{Value: models.PerNight, Label: "A night"},
	{Value: models.PerGuest, Label: "A guest"},
	{Value: models.PerGuestNight, Label: "A guest, a night"},
}

// Extras are what a guest may add.
type Extras struct{ admin.Base[models.Extra] }

func (Extras) Meta() admin.Meta {
	return admin.Meta{Slug: "extras", Label: "Extras", Singular: "extra", Icon: "coffee", Group: "Prices", DefaultSort: "position"}
}

func (Extras) Table() []column.Column {
	return []column.Column{
		column.Text("name").Label("Name").Sortable().Searchable(),
		column.Money("price").Label("Price").Currency(currency).Editable(),
		column.Badge("per").Label("For").Map(labels(per)),
		column.Toggle("published").Label("On sale"),
	}
}

func (Extras) Form() []field.Field {
	return []field.Field{
		field.Section("The extra").Columns(2),
		field.Text("name").Label("Name").Required().Max(60),
		field.Text("summary").Label("One line").Required().Max(160),
		field.Money("price").Label("Price").Currency(currency).Required().Min(0).Max(10_000),
		field.Select("per").Label("For").Options(per).Default(models.PerStay).Required(),
		field.Number("position").Label("Order").Default(0).Required(),
		field.Toggle("published").Label("On sale").Default(true),
	}
}

// Ordered are the extras on stays, for the kitchen and the boathouse. They
// are put on a stay with “Add an extra”, which keeps its total right.
type Ordered struct {
	admin.Base[models.ReservationExtra]
}

func (Ordered) Meta() admin.Meta {
	return admin.Meta{Slug: "ordered", Label: "Extras ordered", Singular: "extra ordered", Icon: "utensils", Group: "Front desk", DefaultSort: "-id"}
}

func (Ordered) Table() []column.Column {
	return []column.Column{
		column.Text("name").Label("Extra").Searchable(),
		column.BelongsTo("reservation_id", "reservations").Label("Stay").Display("reference"),
		column.Number("quantity").Label("How many").Sum(),
		column.Money("price").Label("Each").Currency(currency),
		column.Money("total").Label("Total").Currency(currency).Sortable().Sum(),
	}
}

func (Ordered) Can(_ *web.Request, op admin.Op, _ *models.ReservationExtra) error {
	if op == admin.OpView {
		return nil
	}
	return auth.Deny("Use “Add an extra” on the stay: it keeps the total right.")
}

// addExtra puts an extra on one stay.
func addExtra(r *web.Request, in action.Input) (action.Result, error) {
	extra, err := found[models.Extra](r, in, "extra_id")
	if err != nil {
		return action.Result{}, err
	}
	for _, id := range in.IDs {
		n, err := strconv.ParseInt(fmt.Sprint(id), 10, 64)
		if err != nil {
			return action.Result{}, err
		}
		if err := booking.AddExtra(r, n, extra); err != nil {
			return action.Result{}, shown(err)
		}
	}
	return action.Message("%s added.", extra.Name), nil
}

// found is the record a BelongsTo field of an action's form picked.
func found[T any](ctx context.Context, in action.Input, name string) (T, error) {
	id, err := strconv.ParseInt(in.Values.String(name), 10, 64)
	if err != nil {
		var none T
		return none, err
	}
	return model.Find[T](ctx, id)
}
