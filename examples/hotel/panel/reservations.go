package panel

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"

	"hotel/booking"
	"hotel/desk"
	"hotel/models"
)

var (
	statuses = []field.Option{
		{Value: models.Confirmed, Label: "Confirmed"},
		{Value: models.InHouse, Label: "In house"},
		{Value: models.Departed, Label: "Departed"},
		{Value: models.Cancelled, Label: "Cancelled"},
		{Value: models.NoShow, Label: "No show"},
	}
	sources = []field.Option{
		{Value: models.FromPhone, Label: "Phone"},
		{Value: models.FromDesk, Label: "At the desk"},
		{Value: models.FromSite, Label: "The site"},
	}
)

func labels(opts []field.Option) map[any]string {
	m := make(map[any]string, len(opts))
	for _, o := range opts {
		m[o.Value] = o.Label
	}
	return m
}

// Reservations are the stays. A new one is made with "New booking", which
// sells the room through the booking package as the site does: a form that
// wrote the row alone would leave its nights on sale.
type Reservations struct {
	admin.Base[models.Reservation]
}

func (Reservations) Meta() admin.Meta {
	return admin.Meta{Slug: "reservations", Label: "Reservations", Singular: "reservation", Icon: "calendar-days", Group: "Front desk",
		DefaultSort: "-arrival", Search: []string{"reference"}}
}

func (Reservations) Table() []column.Column {
	return []column.Column{
		column.Text("reference").Label("Reference").Searchable(),
		column.BelongsTo("guest_id", "guests").Label("Guest").Display("name").Searchable(),
		column.BelongsTo("room_id", "rooms").Label("Room").Display("number"),
		column.BelongsTo("room_type_id", "room-types").Label("Type").Display("name"),
		column.Date("arrival").Label("Arrival").Sortable(),
		column.Date("departure").Label("Departure").Sortable(),
		column.Number("nights").Label("Nights").Sortable().Sum(),
		column.Badge("status").Label("Status").Map(labels(statuses)).Tones(map[any]string{
			models.Confirmed: "accent", models.InHouse: "positive", models.Departed: "neutral", models.Cancelled: "danger", models.NoShow: "warning",
		}),
		column.Money("total").Label("Total").Currency(currency).Sortable().Sum(),
		column.Money("paid").Label("Paid").Currency(currency).Sortable().Sum(),
		column.Badge("source").Label("Booked by").Map(labels(sources)).HiddenByDefault(),
		column.Date("created_at").Label("Booked").Since().Sortable().HiddenByDefault(),
	}
}

// Form changes the note only: dates and rooms are nights sold.
func (Reservations) Form() []field.Field {
	return []field.Field{
		field.Section("The stay").Columns(3),
		field.Text("reference").Label("Reference").ReadOnly(),
		field.BelongsTo("guest_id", "guests").Label("Guest").Display("name").ReadOnly(),
		field.BelongsTo("room_id", "rooms").Label("Room").Display("number").ReadOnly(),
		field.Date("arrival").Label("Arrival").ReadOnly(),
		field.Date("departure").Label("Departure").ReadOnly(),
		field.BelongsTo("rate_plan_id", "rate-plans").Label("Rate").Display("name").ReadOnly(),
		field.Section("What it costs").Columns(4),
		field.Money("room_total").Label("Room").Currency(currency).ReadOnly(),
		field.Money("discount").Label("Offer, taken off").Currency(currency).ReadOnly(),
		field.Money("extras_total").Label("Extras").Currency(currency).ReadOnly(),
		field.Money("total").Label("Total").Currency(currency).ReadOnly(),
		field.Money("paid").Label("Paid so far").Currency(currency).ReadOnly(),
		field.Section("For the desk"),
		field.Textarea("note").Label("Note").Max(1000).Help("Late arrival, an allergy, a birthday."),
	}
}

// Relations show what was ordered for the stay.
func (Reservations) Relations() []admin.Relation {
	return []admin.Relation{
		admin.HasMany("ordered", "reservation_id").Label("Extras"),
		admin.HasMany("payments", "reservation_id").Label("Payments"),
		admin.HasMany("invoices", "reservation_id").Label("Invoice"),
	}
}

func (Reservations) Tabs() []admin.Tab {
	return []admin.Tab{
		admin.NewTab("confirmed", "To come").Where("status", models.Confirmed),
		admin.NewTab("in_house", "In house").Where("status", models.InHouse),
		admin.NewTab("departed", "Departed").Where("status", models.Departed),
		admin.NewTab("cancelled", "Cancelled").Where("status", models.Cancelled),
		admin.NewTab("give_back", "To give back").Where("status", models.Cancelled).WhereGe("paid", 1),
	}
}

func (Reservations) Filters() []filter.Filter {
	return []filter.Filter{
		filter.DateRange("arrival").Label("Arrival"),
		filter.DateRange("departure").Label("Departure"),
		filter.BelongsTo("room_type_id", "room-types").Label("Type"),
		filter.Select("source").Label("Booked by").Options(sources),
	}
}

func (Reservations) Actions() []action.Action {
	return []action.Action{
		action.Header("book", "New booking").Form(
			field.BelongsTo("room_type_id", "room-types").Label("Room").Display("name").Required(),
			field.Number("guests").Label("Guests").Default(2).Required().Min(1).Max(8),
			field.Date("arrival").Label("Arrival").Required(),
			field.Date("departure").Label("Departure").Required(),
			field.BelongsTo("rate_plan_id", "rate-plans").Label("Rate").Display("name").Required(),
			field.Text("code").Label("Offer code").Max(20),
			field.Text("name").Label("Guest's name").Required().Max(80),
			field.Email("email").Label("Guest's email").Required(),
			field.Text("phone").Label("Guest's phone").Max(40),
			field.Select("source").Label("Booked by").Options(sources[:2]).Default(models.FromPhone).Required(),
			field.Textarea("note").Label("Note").Max(1000),
		).Handle(book),
		action.Row("check_in", "Check in").Icon("door-open").When("status", models.Confirmed).Handle(button("Checked in.", func(r *web.Request, id int64) error { return desk.CheckIn(r, id) })),
		action.Row("pay", "Take a payment").Icon("credit-card").When("status", models.Confirmed, models.InHouse, models.Departed).Form(
			field.Money("amount").Label("Amount").Currency(currency).Min(0).Help("Leave empty for all that is left to pay."),
			field.Select("method").Label("How").Options(methods).Default(models.ByCard).Required(),
			field.Text("reference").Label("Reference").Max(60).Help("The number on the terminal's slip."),
		).Handle(pay),
		action.Row("check_out", "Check out").Icon("door").When("status", models.InHouse).Handle(checkOut),
		action.Row("add_extra", "Add an extra").Icon("gift").When("status", models.Confirmed, models.InHouse).Form(
			field.BelongsTo("extra_id", "extras").Label("Extra").Display("name").Required(),
		).Handle(addExtra),
		action.Row("move", "Move to another room").Icon("bed").When("status", models.Confirmed, models.InHouse).Form(
			field.BelongsTo("room_id", "rooms").Label("Room").Display("number").Required().Help("For the nights that are left. The price stays."),
		).Handle(moveRoom),
		action.Row("refund", "Give money back").Icon("wallet").Form(
			field.Money("amount").Label("Amount").Currency(currency).Required().Min(0),
			field.Select("method").Label("How").Options(methods).Default(models.ByCard).Required(),
			field.Text("why").Label("Why").Required().Max(120),
		).Handle(refund),
		action.Row("cancel", "Cancel the stay").When("status", models.Confirmed).Destructive().Confirm("Cancel this stay? Its nights go back on sale at once.").Handle(cancel),
	}
}

// Can: stays are booked and cancelled, never created or deleted by hand.
func (Reservations) Can(r *web.Request, op admin.Op, _ *models.Reservation) error {
	switch op {
	case admin.OpAction:
		if admin.ActionName(r) == "refund" && !runsHouse(r) {
			return auth.Deny("The house's manager gives money back.")
		}
	case admin.OpCreate, admin.OpImport:
		return auth.Deny("Use “New booking”: it finds a free room and sells its nights.")
	case admin.OpDelete:
		return auth.Deny("Cancel the stay instead: the record is kept and its nights go back on sale.")
	}
	return nil
}

func book(r *web.Request, in action.Input) (action.Result, error) {
	kind, err := found[models.RoomType](r, in, "room_type_id")
	if err != nil {
		return action.Result{}, err
	}
	plan, err := found[models.RatePlan](r, in, "rate_plan_id")
	if err != nil {
		return action.Result{}, err
	}
	guests, _ := in.Values.Float("guests")
	res, err := booking.Book(r, booking.Request{
		RoomType: kind, Arrival: day(in, "arrival"), Departure: day(in, "departure"), Guests: int64(guests), Source: in.Values.String("source"),
		PlanID: plan.ID, Code: in.Values.String("code"),
		Name: in.Values.String("name"), Email: in.Values.String("email"), Phone: text(in, "phone"), Note: text(in, "note"),
	})
	if err != nil {
		return action.Result{}, under(err)
	}
	return action.Redirect(fmt.Sprintf("/admin/r/reservations/%d", res.ID)), nil
}

// under puts a refusal below the field it is about, in the open form.
func under(err error) error {
	var refusal booking.Refusal
	switch {
	case !errors.As(err, &refusal):
		return err
	case refusal == booking.ErrTooMany:
		return action.Invalid("guests", refusal.Error())
	case refusal == booking.ErrOffer, refusal == booking.ErrOfferSpent, strings.HasPrefix(refusal.Error(), "The code "):
		return action.Invalid("code", refusal.Error())
	case refusal == booking.ErrDates:
		return action.Invalid("departure", refusal.Error())
	case refusal == booking.ErrPlan:
		return action.Invalid("rate_plan_id", refusal.Error())
	}
	return action.Invalid("arrival", refusal.Error())
}

// refusedUnder puts any refusal under the one field it can be about.
func refusedUnder(name string, err error) error {
	var refusal booking.Refusal
	if errors.As(err, &refusal) {
		return action.Invalid(name, refusal.Error())
	}
	return err
}

// shown turns a refusal into one the panel shows in its own words.
func shown(err error) error {
	var refusal booking.Refusal
	if errors.As(err, &refusal) {
		return auth.Deny(refusal.Error())
	}
	return err
}

// day is a Date field's value. The form has checked it, so it is there.
func day(in action.Input, name string) date.Date {
	t, _ := in.Values.Time(name)
	return date.Of(t)
}

func text(in action.Input, name string) *string {
	if s := in.Values.String(name); s != "" {
		return &s
	}
	return nil
}

func cancel(r *web.Request, in action.Input) (action.Result, error) {
	for _, id := range in.IDs {
		n, err := strconv.ParseInt(fmt.Sprint(id), 10, 64)
		if err != nil {
			return action.Result{}, err
		}
		if err := booking.Cancel(r, n); err != nil {
			return action.Result{}, shown(err)
		}
	}
	return action.Message("Cancelled. The nights are back on sale."), nil
}

// Guests are the people who have booked.
type Guests struct{ admin.Base[models.Guest] }

func (Guests) Meta() admin.Meta {
	return admin.Meta{Slug: "guests", Label: "Guests", Singular: "guest", Icon: "users", Group: "Front desk",
		DefaultSort: "name", Search: []string{"email", "phone"}}
}

func (Guests) Table() []column.Column {
	return []column.Column{
		column.Text("name").Label("Name").Sortable().Searchable(),
		column.Text("email").Label("Email"),
		column.Text("phone").Label("Phone"),
		column.Text("country").Label("Country").Sortable(),
		column.Date("created_at").Label("First booked").Since().Sortable(),
	}
}

func (Guests) Form() []field.Field {
	return []field.Field{
		field.Text("name").Label("Name").Required().Max(80),
		field.Email("email").Label("Email").Required(),
		field.Text("phone").Label("Phone").Max(40),
		field.Text("country").Label("Country").Max(60),
		field.Textarea("note").Label("What to know").Max(2000).Help("Seen by staff only."),
	}
}

func (Guests) Relations() []admin.Relation {
	return []admin.Relation{admin.HasMany("reservations", "guest_id").Label("Stays")}
}
