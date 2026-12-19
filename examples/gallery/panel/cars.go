// Package panel is the dealership's back office: the cars on the lot, the
// makes, the visitors' questions and a dashboard.
package panel

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"

	"gallery/models"
)

const currency = "EUR"

var (
	statuses = []field.Option{
		{Value: models.Available, Label: "For sale"},
		{Value: models.Reserved, Label: "Reserved"},
		{Value: models.Sold, Label: "Sold"},
	}
	fuels     = options("Petrol", "Diesel", "Hybrid", "Electric")
	gearboxes = options("Automatic", "Manual")
	bodies    = options("Hatchback", "Sedan", "Estate", "SUV", "Coupe", "Convertible")
	colors    = options("White", "Black", "Silver", "Grey", "Blue", "Red", "Green", "Beige")
)

func options(values ...string) []field.Option {
	out := make([]field.Option, len(values))
	for i, v := range values {
		out[i] = field.Option{Value: v, Label: v}
	}
	return out
}

func labels(opts []field.Option) map[any]string {
	m := make(map[any]string, len(opts))
	for _, o := range opts {
		m[o.Value] = o.Label
	}
	return m
}

// Cars is the lot. What the public site shows is decided here: a car is on
// the site once Published is on, and stays there marked "Sold" after it
// goes.
type Cars struct{ admin.Base[models.Car] }

func (Cars) Meta() admin.Meta {
	return admin.Meta{Slug: "cars", Label: "Cars", Singular: "car", Icon: "car", Group: "Lot",
		DefaultSort: "-created_at", Search: []string{"model", "slug"}}
}

// Table lets staff change a price without opening the car.
func (Cars) Table() []column.Column {
	return []column.Column{
		column.Media("photos").Label(""),
		column.Text("model").Label("Model").Sortable().Searchable(),
		column.BelongsTo("make_id", "makes").Label("Make"),
		column.Text("year").Label("Year").Sortable(),
		column.Number("mileage").Label("km").Sortable(),
		column.Money("price").Label("Price").Currency(currency).Whole().Sortable().Editable().Sum(),
		column.Badge("status").Label("Status").Map(labels(statuses)).Tones(map[any]string{
			models.Available: "positive", models.Reserved: "warning", models.Sold: "neutral",
		}),
		column.Toggle("featured").Label("Featured"),
		column.Toggle("published").Label("On the site"),
		column.Text("fuel").Label("Fuel").HiddenByDefault(),
		column.Date("created_at").Label("Added").Since().Sortable(),
	}
}

func (Cars) Form() []field.Field {
	return []field.Field{
		field.Tab("Car"),
		field.Section("The car").Columns(3),
		field.BelongsTo("make_id", "makes").Label("Make").Display("name").Required(),
		field.Text("model").Label("Model").Required().Max(60),
		field.Number("year").Label("Year").Required().Min(1990).Max(float64(time.Now().Year() + 1)),
		field.Select("body").Label("Body").Options(bodies).Required(),
		field.Select("fuel").Label("Fuel").Options(fuels).Required(),
		field.Select("gearbox").Label("Gearbox").Options(gearboxes).Required(),
		field.Select("color").Label("Colour").Options(colors).Required(),
		field.Number("mileage").Label("Mileage (km)").Required().Min(0).Max(1_000_000),
		field.Section("On the site").Columns(3),
		field.Money("price").Label("Price").Currency(currency).Required().Min(0).Max(1_000_000),
		field.Select("status").Label("Status").Options(statuses).Default(models.Available).Required(),
		field.Text("slug").Label("Address").Required().Max(120).Regex(`^[a-z0-9-]+$`).Unique("cars", "slug").
			Help("The car's page: /cars/this-address. Small letters, digits and dashes."),
		field.Toggle("published").Label("Show on the site"),
		field.Toggle("featured").Label("Feature on the home page"),
		field.Tab("Photos"),
		field.Media("photos").Label("Photos").Image().Multiple(12).MaxKB(8192).Disk("public").
			Help("The first photo is the car's cover on the site."),
		field.Tab("Description"),
		field.Markdown("description").Label("Description").Max(5000),
	}
}

func (Cars) Tabs() []admin.Tab {
	return []admin.Tab{
		admin.NewTab("for_sale", "For sale").Where("status", models.Available),
		admin.NewTab("reserved", "Reserved").Where("status", models.Reserved),
		admin.NewTab("sold", "Sold").Where("status", models.Sold),
		admin.NewTab("not_on_site", "Not on the site").Where("published", false),
	}
}

func (Cars) Filters() []filter.Filter {
	return []filter.Filter{
		filter.BelongsTo("make_id", "makes").Label("Make"),
		filter.Select("fuel").Label("Fuel").Options(fuels),
		filter.Select("body").Label("Body").Options(bodies),
		filter.NumberRange("year").Label("Year"),
		filter.NumberRange("mileage").Label("Mileage (km)"),
		filter.Boolean("featured").Label("Featured"),
	}
}

// Actions record when a car sold, which the dashboard counts by.
func (Cars) Actions() []action.Action {
	return []action.Action{
		action.Bulk("sold", "Mark as sold").AlsoRow().Icon("banknote").When("status", models.Available, models.Reserved).Confirm("Mark the selected cars as sold?").Handle(markSold),
		action.Bulk("reserve", "Reserve").AlsoRow().Icon("bookmark").When("status", models.Available).Handle(setStatus(models.Reserved, "reserved")),
		action.Bulk("for_sale", "Back on sale").AlsoRow().Icon("tag").When("status", models.Reserved, models.Sold).Handle(setStatus(models.Available, "back on sale")),
		action.Bulk("publish", "Show on the site").Handle(setPublished(true)),
		action.Bulk("unpublish", "Take off the site").Handle(setPublished(false)),
	}
}

// Relations show a car's questions on its page.
func (Cars) Relations() []admin.Relation {
	return []admin.Relation{admin.HasMany("inquiries", "car_id").Label("Questions about this car")}
}

func markSold(r *web.Request, in action.Input) (action.Result, error) {
	n, err := model.Query[models.Car]().WhereIn("id", in.IDs).WhereNe("status", models.Sold).
		Update(r, db.Values{"status": models.Sold, "sold_at": time.Now(), "featured": false})
	return action.Message("%d %s marked as sold.", n, plural(n, "car", "cars")), err
}

func setStatus(status, done string) action.Handler {
	return func(r *web.Request, in action.Input) (action.Result, error) {
		n, err := model.Query[models.Car]().WhereIn("id", in.IDs).Update(r, db.Values{"status": status, "sold_at": nil})
		return action.Message("%d %s %s.", n, plural(n, "car", "cars"), done), err
	}
}

func setPublished(on bool) action.Handler {
	return func(r *web.Request, in action.Input) (action.Result, error) {
		n, err := model.Query[models.Car]().WhereIn("id", in.IDs).Update(r, db.Values{"published": on})
		where := "on the site"
		if !on {
			where = "off the site"
		}
		return action.Message("%d %s now %s.", n, plural(n, "car is", "cars are"), where), err
	}
}

func plural(n int64, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// Makes are the makers the lot carries.
type Makes struct{ admin.Base[models.Make] }

func (Makes) Meta() admin.Meta {
	return admin.Meta{Slug: "makes", Label: "Makes", Singular: "make", Icon: "tags", Group: "Lot", DefaultSort: "name"}
}

func (Makes) Table() []column.Column {
	return []column.Column{
		column.Text("name").Label("Make").Sortable().Searchable(),
		column.Text("country").Label("Country").Sortable(),
	}
}

func (Makes) Form() []field.Field {
	return []field.Field{
		field.Text("name").Label("Make").Required().Max(40).Unique("makes", "name"),
		field.Text("country").Label("Country").Required().Max(40),
	}
}

func (Makes) Relations() []admin.Relation {
	return []admin.Relation{admin.HasMany("cars", "make_id").Label("Cars")}
}
