package panel

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"

	"hotel/desk"
	"hotel/models"
)

// This file is the working day: cleaning, faults and money. What the
// buttons do is in the desk package.

// one is the record a row action runs on.
func one(in action.Input) (int64, error) {
	if len(in.IDs) != 1 {
		return 0, fmt.Errorf("panel: the action runs on one record, not %d", len(in.IDs))
	}
	return strconv.ParseInt(fmt.Sprint(in.IDs[0]), 10, 64)
}

// button is a row action's handler around a function of the desk.
func button(done string, fn func(r *web.Request, id int64) error) action.Handler {
	return func(r *web.Request, in action.Input) (action.Result, error) {
		id, err := one(in)
		if err != nil {
			return action.Result{}, err
		}
		return action.Message("%s", done), shown(fn(r, id))
	}
}

func me(ctx context.Context) int64 { return models.CurrentUser(ctx).ID }

// runsHouse tells whether the user may decide about money and repairs.
func runsHouse(r *web.Request) bool {
	u := models.CurrentUser(r)
	return u != nil && (u.Role == models.Director || u.Role == models.Manager)
}

func readOnly(op admin.Op, why string) error {
	if op == admin.OpView || op == admin.OpExport {
		return nil
	}
	return auth.Deny(why)
}

// Cleanings are housekeeping's list: today's rooms, and any left from
// before. The rooms somebody waits for come first.
type Cleanings struct{ admin.Base[models.Cleaning] }

func (Cleanings) Meta() admin.Meta {
	return admin.Meta{Slug: "cleanings", Label: "Rooms to do", Singular: "room to do", Icon: "bed", Group: "Housekeeping", DefaultSort: "-urgent"}
}

func (Cleanings) Query(r *web.Request, q *model.Builder[models.Cleaning]) *model.Builder[models.Cleaning] {
	return q.WhereEq("day", date.Today(r)).OrWhereNe("state", models.CleaningDone)
}

var (
	cleaningStates = []field.Option{
		{Value: models.CleaningToDo, Label: "To do"}, {Value: models.CleaningUnderWay, Label: "Under way"}, {Value: models.CleaningDone, Label: "Done"},
	}
	cleaningKinds = []field.Option{{Value: models.AfterGuest, Label: "All of it"}, {Value: models.DuringStay, Label: "Tidy"}}
)

func (Cleanings) Table() []column.Column {
	return []column.Column{
		column.BelongsTo("room_id", "rooms").Label("Room").Display("number"),
		column.Badge("state").Label("State").Map(labels(cleaningStates)).Tones(map[any]string{
			models.CleaningToDo: "warning", models.CleaningUnderWay: "accent", models.CleaningDone: "positive",
		}),
		column.Badge("kind").Label("What").Map(labels(cleaningKinds)),
		column.Boolean("urgent").Label("Guest today").Sortable(),
		column.Date("started_at").Label("Started").Since().HiddenByDefault(),
		column.Date("finished_at").Label("Finished").Since().HiddenByDefault(),
	}
}

func (Cleanings) Tabs() []admin.Tab {
	return []admin.Tab{
		admin.NewTab("to_do", "To do").Where("state", models.CleaningToDo),
		admin.NewTab("under_way", "Under way").Where("state", models.CleaningUnderWay),
		admin.NewTab("done", "Done today").Where("state", models.CleaningDone),
	}
}

func (Cleanings) Actions() []action.Action {
	return []action.Action{
		action.Row("start", "Start").Icon("sparkles").When("state", models.CleaningToDo).Handle(button("It is yours.", func(r *web.Request, id int64) error { return desk.StartCleaning(r, id, me(r)) })),
		action.Row("finish", "Done").Icon("list-checks").When("state", models.CleaningToDo, models.CleaningUnderWay).Handle(button("Done. The desk sees it.", func(r *web.Request, id int64) error { return desk.FinishCleaning(r, id, me(r)) })),
	}
}

// Faults are what is broken. Anyone may report one; the house's manager
// closes it.
type Faults struct{ admin.Base[models.Fault] }

func (Faults) Meta() admin.Meta {
	return admin.Meta{Slug: "faults", Label: "Repairs", Singular: "fault", Icon: "wrench", Group: "Housekeeping", DefaultSort: "-created_at"}
}

func (Faults) Table() []column.Column {
	return []column.Column{
		column.Text("title").Label("What").Searchable(),
		column.BelongsTo("room_id", "rooms").Label("Room").Display("number"),
		column.Badge("state").Label("State").Map(map[any]string{models.FaultOpen: "Open", models.FaultFixed: "Repaired"}).
			Tones(map[any]string{models.FaultOpen: "warning", models.FaultFixed: "positive"}),
		column.Boolean("blocks").Label("Room closed"),
		column.Text("detail").Label("More").HiddenByDefault(),
		column.Date("created_at").Label("Seen").Since().Sortable(),
		column.Date("fixed_at").Label("Repaired").Since(),
	}
}

func (Faults) Tabs() []admin.Tab {
	return []admin.Tab{
		admin.NewTab("open", "Open").Where("state", models.FaultOpen),
		admin.NewTab("fixed", "Repaired").Where("state", models.FaultFixed),
	}
}

func (Faults) Can(r *web.Request, op admin.Op, _ *models.Fault) error {
	if op == admin.OpAction {
		if admin.ActionName(r) == "repaired" && !runsHouse(r) {
			return auth.Deny("The house's manager closes a repair.")
		}
		return nil
	}
	return readOnly(op, "Use “Report a fault”.")
}

// faultForm asks about a fault. The room is known when it is reported from
// the room's own menu.
func faultForm(room bool) []field.Field {
	fields := []field.Field{
		field.Text("title").Label("What is wrong").Required().Max(120),
		field.Textarea("detail").Label("More").Max(1000),
	}
	if room {
		fields = append(fields, field.BelongsTo("room_id", "rooms").Label("Room").Display("number").Help("Leave empty for the hall, the kitchen, the garden."))
	}
	return append(fields, field.Toggle("blocks").Label("Nobody can sleep there").Help("Takes the room off sale until it is repaired."))
}

func (Faults) Actions() []action.Action {
	return []action.Action{
		action.Header("report", "Report a fault").Form(faultForm(true)...).Handle(func(r *web.Request, in action.Input) (action.Result, error) {
			var room *int64
			if in.Values.String("room_id") != "" {
				picked, err := found[models.Room](r, in, "room_id")
				if err != nil {
					return action.Result{}, err
				}
				room = &picked.ID
			}
			return report(r, in, room)
		}),
		action.Row("repaired", "It is repaired").Icon("wrench").When("state", models.FaultOpen).Confirm("Is it repaired? A closed room goes to housekeeping first.").
			Handle(button("Repaired.", func(r *web.Request, id int64) error { return desk.Repair(r, id) })),
	}
}

// report writes a fault down and tells the house's managers.
func report(r *web.Request, in action.Input, room *int64) (action.Result, error) {
	f := models.Fault{HotelID: house(r), RoomID: room, UserID: me(r), Title: in.Values.String("title"), Detail: text(in, "detail"), Blocks: in.Values.Bool("blocks")}
	if err := desk.Report(r, &f); err != nil {
		return action.Result{}, shown(err)
	}
	where := ""
	if room != nil {
		number, err := model.Query[models.Room]().WhereEq("id", *room).Value[string](r, "number")
		if err != nil {
			return action.Result{}, err
		}
		where = "Room " + number + ": "
	}
	managers, err := db.Table("users").Join("hotel_user", "hotel_user.user_id", "=", "users.id").
		WhereEq("hotel_user.hotel_id", f.HotelID).WhereEq("users.role", models.Manager).Pluck[int64](r, "users.id")
	if err != nil {
		return action.Result{}, err
	}
	n := admin.Notification{Title: where + f.Title, URL: "/admin/r/faults?tab=open", Level: "warning"}
	if f.Blocks {
		n.Body = "The room is off sale until it is repaired."
	}
	for _, id := range managers {
		if err := admin.Notify(r, id, n); err != nil { // the fault itself is safe
			slog.WarnContext(r, "hotel: a manager was not told of a fault", "fault", f.ID, "error", err)
		}
	}
	return action.Message("Thank you. The manager is told."), nil
}

var methods = []field.Option{{Value: models.ByCard, Label: "Card"}, {Value: models.ByCash, Label: "Cash"}, {Value: models.ByTransfer, Label: "Transfer"}}

// Payments are the money that came in and went back. They are made on a
// stay and never changed: a mistake is refunded, so that the day adds up.
type Payments struct{ admin.Base[models.Payment] }

func (Payments) Meta() admin.Meta {
	return admin.Meta{Slug: "payments", Label: "Payments", Singular: "payment", Icon: "wallet", Group: "Front desk", DefaultSort: "-created_at"}
}

func (Payments) Table() []column.Column {
	return []column.Column{
		column.BelongsTo("reservation_id", "reservations").Label("Stay").Display("reference"),
		column.Money("amount").Label("Amount").Currency(currency).Sortable().Sum(),
		column.Badge("method").Label("How").Map(labels(methods)),
		column.Text("reference").Label("Reference").Searchable(),
		column.Date("created_at").Label("When").Sortable(),
	}
}

func (Payments) Filters() []filter.Filter {
	return []filter.Filter{filter.DateRange("created_at").Label("When"), filter.Select("method").Label("How").Options(methods)}
}

func (Payments) Can(_ *web.Request, op admin.Op, _ *models.Payment) error {
	return readOnly(op, "Take or give back a payment on the stay itself.")
}

// Invoices are numbered by the house, at check-out.
type Invoices struct{ admin.Base[models.Invoice] }

func (Invoices) Meta() admin.Meta {
	return admin.Meta{Slug: "invoices", Label: "Invoices", Singular: "invoice", Icon: "receipt", Group: "Front desk", DefaultSort: "-number"}
}

func (Invoices) Table() []column.Column {
	return []column.Column{
		column.Number("number").Label("Number").Sortable(),
		column.BelongsTo("reservation_id", "reservations").Label("Stay").Display("reference"),
		column.Date("day").Label("Day").Sortable(),
		column.Money("total").Label("Total").Currency(currency).Sortable().Sum(),
	}
}

func (Invoices) Filters() []filter.Filter {
	return []filter.Filter{filter.DateRange("day").Label("Day")}
}

func (Invoices) Can(_ *web.Request, op admin.Op, _ *models.Invoice) error {
	return readOnly(op, "Checking a guest out makes the invoice.")
}

// cents is a Money field's value, 0 when it is empty.
func cents(in action.Input, name string) int64 {
	n, _ := in.Values[name].(int64)
	return n
}

func pay(r *web.Request, in action.Input) (action.Result, error) {
	id, err := one(in)
	if err != nil {
		return action.Result{}, err
	}
	p, err := desk.Pay(r, id, cents(in, "amount"), in.Values.String("method"), in.Values.String("reference"), me(r))
	if err != nil {
		return action.Result{}, refusedUnder("amount", err)
	}
	return action.Message("€%d.%02d taken.", p.Amount/100, p.Amount%100), nil
}

func refund(r *web.Request, in action.Input) (action.Result, error) {
	id, err := one(in)
	if err != nil {
		return action.Result{}, err
	}
	if err := desk.Refund(r, id, cents(in, "amount"), in.Values.String("method"), in.Values.String("why"), me(r)); err != nil {
		return action.Result{}, refusedUnder("amount", err)
	}
	return action.Message("Given back."), nil
}

func moveRoom(r *web.Request, in action.Input) (action.Result, error) {
	id, err := one(in)
	if err != nil {
		return action.Result{}, err
	}
	room, err := found[models.Room](r, in, "room_id")
	if err != nil {
		return action.Result{}, err
	}
	if err := desk.Move(r, id, room.ID); err != nil {
		return action.Result{}, refusedUnder("room_id", err)
	}
	return action.Message("Moved to room %s.", room.Number), nil
}

func checkOut(r *web.Request, in action.Input) (action.Result, error) {
	id, err := one(in)
	if err != nil {
		return action.Result{}, err
	}
	invoice, err := desk.CheckOut(r, id)
	if err != nil {
		return action.Result{}, shown(err)
	}
	return action.Message("Checked out with invoice %d. The room is with housekeeping.", invoice.Number), nil
}
