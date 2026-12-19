// Package panel is the hotel's back office: the stays, the guests, the
// rooms, and a dashboard that starts with who arrives today.
package panel

import (
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"

	"hotel/models"
)

const currency = "EUR"

// RoomTypes are what the site offers.
type RoomTypes struct{ admin.Base[models.RoomType] }

func (RoomTypes) Meta() admin.Meta {
	return admin.Meta{Slug: "room-types", Label: "Room types", Singular: "room type", Icon: "bed-double", Group: "House", DefaultSort: "position"}
}

func (RoomTypes) Table() []column.Column {
	return []column.Column{
		column.Media("photos").Label(""),
		column.Text("name").Label("Name").Sortable().Searchable(),
		column.Text("bed").Label("Bed"),
		column.Text("view").Label("View"),
		column.Number("sleeps").Label("Sleeps").Sortable(),
		column.Money("price").Label("A night").Currency(currency).Sortable().Editable(),
		column.Toggle("published").Label("On the site"),
	}
}

func (RoomTypes) Form() []field.Field {
	return []field.Field{
		field.Tab("Room"),
		field.Section("The room").Columns(2),
		field.Text("name").Label("Name").Required().Max(60),
		field.Text("bed").Label("Bed").Required().Max(60),
		field.Text("view").Label("View").Required().Max(60),
		field.Number("size").Label("Size (m²)").Required().Min(8).Max(400),
		field.Number("sleeps").Label("Sleeps").Required().Min(1).Max(8),
		field.BelongsToMany("amenities", "amenities").Label("In the room").Through("amenity_room_type", "room_type_id", "amenity_id"),
		field.Section("On the site").Columns(2),
		field.Money("price").Label("Ordinary price a night").Currency(currency).Required().Min(1).Max(10_000).
			Help("Before the season and the rate. Stays already booked keep their price."),
		field.Slug("slug", "name").Label("Address").Required().Max(80).Help("The room's page: /rooms/this-address"),
		field.Number("position").Label("Order").Default(0).Required(),
		field.Toggle("published").Label("Show on the site").Default(true),
		field.Tab("Words"),
		field.Text("summary").Label("One line").Required().Max(160),
		field.Textarea("description").Label("Description").Required().Max(3000),
		field.Tab("Photos"),
		field.Media("photos").Label("Photos").Image().Multiple(12).MaxKB(8192).Disk("public").Help("The first is the room's cover."),
	}
}

func (RoomTypes) Relations() []admin.Relation {
	return []admin.Relation{admin.HasMany("rooms", "room_type_id").Label("Rooms")}
}

// Rooms are the doors.
type Rooms struct{ admin.Base[models.Room] }

func (Rooms) Meta() admin.Meta {
	return admin.Meta{Slug: "rooms", Label: "Rooms", Singular: "room", Icon: "door-open", Group: "House", DefaultSort: "number"}
}

func (Rooms) Table() []column.Column {
	return []column.Column{
		column.Text("number").Label("Number").Sortable().Searchable(),
		column.BelongsTo("room_type_id", "room-types").Label("Type").Display("name"),
		column.Number("floor").Label("Floor").Sortable(),
		column.Badge("state").Label("State").Map(map[any]string{models.RoomReady: "Ready", models.RoomToClean: "To clean"}).
			Tones(map[any]string{models.RoomReady: "positive", models.RoomToClean: "warning"}),
		column.Boolean("in_service").Label("In service"),
	}
}

// Actions: housekeeping reports from the room it stands in.
func (Rooms) Actions() []action.Action {
	return []action.Action{
		action.Row("report", "Report a fault").Icon("tool").Form(faultForm(false)...).Handle(func(r *web.Request, in action.Input) (action.Result, error) {
			id, err := one(in)
			if err != nil {
				return action.Result{}, err
			}
			return report(r, in, &id)
		}),
	}
}

func (Rooms) Form() []field.Field {
	return []field.Field{
		field.BelongsTo("room_type_id", "room-types").Label("Type").Display("name").Required(),
		field.Text("number").Label("Number").Required().Max(10),
		field.Number("floor").Label("Floor").Required().Min(0).Max(60),
		field.Toggle("in_service").Label("In service").Default(true).Help("Off: not sold. Stays already booked in it are kept. A reported fault turns it off and on by itself."),
	}
}

func (Rooms) Filters() []filter.Filter {
	return []filter.Filter{
		filter.BelongsTo("room_type_id", "room-types").Label("Type"),
		filter.Boolean("in_service").Label("In service"),
	}
}

func (Rooms) Relations() []admin.Relation {
	return []admin.Relation{admin.HasMany("reservations", "room_id").Label("Stays in this room")}
}

// Amenities are what rooms can have.
type Amenities struct{ admin.Base[models.Amenity] }

func (Amenities) Meta() admin.Meta {
	return admin.Meta{Slug: "amenities", Label: "Amenities", Singular: "amenity", Icon: "sparkles", Group: "House", DefaultSort: "name"}
}

func (Amenities) Table() []column.Column {
	return []column.Column{column.Text("name").Label("Name").Sortable().Searchable()}
}

func (Amenities) Form() []field.Field {
	return []field.Field{field.Text("name").Label("Name").Required().Max(60).Unique("amenities", "name")}
}

// Can: the list is every house's, so only the director changes it.
func (Amenities) Can(r *web.Request, op admin.Op, _ *models.Amenity) error {
	if op == admin.OpView {
		return nil
	}
	return auth.Allow(models.CurrentUser(r).Role == models.Director)
}

// Hotels is the house one works in: its words on the site, its address. The
// houses have no hotel_id to be narrowed by, so Query does it.
type Hotels struct{ admin.Base[models.Hotel] }

func (Hotels) Meta() admin.Meta {
	return admin.Meta{Slug: "hotels", Label: "The house", Singular: "house", Icon: "hotel", Group: "House", DefaultSort: "position"}
}

func (Hotels) Query(r *web.Request, q *model.Builder[models.Hotel]) *model.Builder[models.Hotel] {
	return q.WhereEq("id", house(r))
}

// Can: a new house needs photographs and colours of its own, which are part
// of the site.
func (Hotels) Can(_ *web.Request, op admin.Op, _ *models.Hotel) error {
	if op == admin.OpCreate || op == admin.OpDelete || op == admin.OpImport {
		return auth.Deny("Houses are opened and closed with the site, not here.")
	}
	return nil
}

func (Hotels) Table() []column.Column {
	return []column.Column{
		column.Text("name").Label("Name").Sortable(),
		column.Text("place").Label("Place"),
		column.Text("phone").Label("Phone"),
		column.Text("email").Label("Email"),
	}
}

func (Hotels) Form() []field.Field {
	return []field.Field{
		field.Tab("The house"),
		field.Section("Finding and reaching it").Columns(2),
		field.Text("name").Label("Name").Required().Max(60),
		field.Text("place").Label("Place").Required().Max(120),
		field.Text("address").Label("Address").Required().Max(160),
		field.Text("phone").Label("Phone").Required().Max(40),
		field.Email("email").Label("Email").Required(),
		field.Time("check_in").Label("Check-in from").Required(),
		field.Time("check_out").Label("Check-out by").Required(),
		field.Tab("Words on the site"),
		field.Text("tagline").Label("Headline").Required().Max(80),
		field.Textarea("intro").Label("Introduction").Required().Max(1200),
		field.Text("rooms_title").Label("Above the rooms").Required().Max(120),
		field.Text("dinner_title").Label("Above the menu").Required().Max(120),
		field.Textarea("dinner_text").Label("About dinner").Required().Max(600),
		field.Text("morning_title").Label("Above how to get here").Required().Max(120),
		field.Text("night").Label("On the home page").Required().Max(120).Help("The house's line in the story of one night."),
	}
}

// Dishes are tonight's menu.
type Dishes struct{ admin.Base[models.Dish] }

func (Dishes) Meta() admin.Meta {
	return admin.Meta{Slug: "dishes", Label: "Tonight's menu", Singular: "dish", Icon: "utensils", Group: "House", DefaultSort: "position"}
}

func (Dishes) Table() []column.Column {
	return []column.Column{
		column.Text("name").Label("Dish").Searchable(),
		column.Money("price").Label("Price").Currency(currency).Editable(),
		column.Number("position").Label("Order").Sortable(),
	}
}

func (Dishes) Form() []field.Field {
	return []field.Field{
		field.Text("name").Label("Dish").Required().Max(100),
		field.Money("price").Label("Price").Currency(currency).Required().Min(0).Max(1_000),
		field.Number("position").Label("Order").Default(0).Required(),
	}
}

// Ways are how to get to the house.
type Ways struct{ admin.Base[models.Way] }

func (Ways) Meta() admin.Meta {
	return admin.Meta{Slug: "ways", Label: "Getting here", Singular: "way here", Icon: "map-pin", Group: "House", DefaultSort: "position"}
}

func (Ways) Table() []column.Column {
	return []column.Column{
		column.Text("title").Label("How").Searchable(),
		column.Text("text").Label("What to know"),
		column.Number("position").Label("Order").Sortable(),
	}
}

func (Ways) Form() []field.Field {
	return []field.Field{
		field.Text("title").Label("How").Required().Max(40),
		field.Textarea("text").Label("What to know").Required().Max(400),
		field.Number("position").Label("Order").Default(0).Required(),
	}
}
