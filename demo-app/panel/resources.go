// Package panel holds the demo app's admin panel resources.
package panel

import (
	"fmt"
	"log/slog"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"

	"app/models"
)

type Companies struct{ admin.Base[models.Company] }

func (Companies) Meta() admin.Meta {
	return admin.Meta{
		Slug: "companies", Label: "Companies", Singular: "company", Icon: "building", Group: "Directory",
		Search: []string{"phone"}, DefaultSort: "-created_at", SoftDeletes: true, Import: true,
	}
}

func (Companies) Actions() []action.Action {
	return []action.Action{
		// Each only where it changes something: a row's menu offers the one.
		action.Bulk("publish", "Publish").AlsoRow().Icon("globe").When("published", false).Handle(setPublished(true)),
		action.Bulk("unpublish", "Unpublish").AlsoRow().Icon("lock").When("published", true).Handle(setPublished(false)),
		action.Row("duplicate", "Duplicate").Icon("layers").Handle(duplicateCompany),
		// From one company's row it opens on that company's category.
		action.Bulk("move", "Move to category").AlsoRow().Icon("folder").FromRecord().
			Form(
				field.BelongsTo("category_id", "categories").Label("New category").Required(),
				field.Toggle("publish").Label("Publish them too"),
			).
			Handle(moveCompanies),
		action.Header("publish_drafts", "Publish drafts").
			Form(field.Select("city").Label("City").Options(cities).Help("Leave empty to publish drafts in every city.")).
			Confirm("Put these companies on the site now?").
			Handle(publishDrafts),
	}
}

// publishDrafts puts every draft company (of one city, if picked) live.
func publishDrafts(r *web.Request, in action.Input) (action.Result, error) {
	// liveCompanies keeps to the current workspace under DEMO_TENANCY: an
	// app's own handlers narrow their queries themselves.
	q := liveCompanies(r).WhereEq("published", false)
	if city := in.Values.String("city"); city != "" {
		q = q.WhereEq("city", city)
	}
	n, err := q.Update(r, db.Values{"published": true})
	return action.Result{Message: lang.Choice(r, n, "Published :count draft company.", "Published :count draft companies.")}, err
}

func setPublished(on bool) action.Handler {
	return func(r *web.Request, in action.Input) (action.Result, error) {
		n, err := model.Query[models.Company]().WhereIn("id", in.IDs).Update(r, db.Values{"published": on})
		if err != nil {
			return action.Result{}, err
		}
		if on {
			notifyAdmins(r, admin.Notification{
				Title: fmt.Sprintf("%s published %s", models.CurrentUser(r).Name, countOf(n, "company", "companies")),
				URL:   "/admin/r/companies?tab=live",
				Level: "success",
			})
			return action.Result{Message: lang.Choice(r, n, "Published :count company.", "Published :count companies.")}, nil
		}
		return action.Result{Message: lang.Choice(r, n, "Moved :count company to drafts.", "Moved :count companies to drafts.")}, nil
	}
}

// moveCompanies puts the selected companies in another category, and
// publishes them too if asked.
func moveCompanies(r *web.Request, in action.Input) (action.Result, error) {
	values := db.Values{"category_id": in.Values["category_id"]}
	if in.Values.Bool("publish") {
		values["published"] = true
	}
	n, err := model.Query[models.Company]().WhereIn("id", in.IDs).Update(r, values)
	return action.Result{Message: lang.Choice(r, n, "Moved :count company.", "Moved :count companies.")}, err
}

func duplicateCompany(r *web.Request, in action.Input) (action.Result, error) {
	original, err := model.Find[models.Company](r, in.IDs[0])
	if err != nil {
		return action.Result{}, err
	}
	cp := original
	cp.ID, cp.Name, cp.Published = 0, original.Name+" (copy)", false
	cp.CreatedAt, cp.UpdatedAt = time.Time{}, time.Time{}
	if err := model.Create(r, &cp); err != nil {
		return action.Result{}, err
	}
	return action.Result{Message: lang.Get(r, "Duplicated “:name” as a draft.", "name", original.Name)}, nil
}

func (Companies) Filters() []filter.Filter {
	return []filter.Filter{
		filter.BelongsTo("category_id", "categories").Label("Category"),
		filter.Select("city").Label("City").Options(cities),
		filter.Boolean("published").Label("Status").Labels("Published", "Draft"),
		filter.NumberRange("employees").Label("Employees"),
		filter.NumberRange("min_order").Label("Min. order"),
		filter.Text("phone").Label("Phone"),
		filter.DateRange("created_at").Label("Added"),
	}
}

func (Companies) Tabs() []admin.Tab {
	return []admin.Tab{
		admin.NewTab("live", "Published").Where("published", true),
		admin.NewTab("drafts", "Drafts").Where("published", false),
		admin.NewTab("delivery", "Delivery").Where("delivery", true),
		admin.NewTab("no_logo", "No logo").WhereNull("logo"),
	}
}

var cities = []string{"Amsterdam", "Berlin", "Lisbon", "London", "Madrid", "Paris", "Prague", "Vienna"}

// phonePattern takes international numbers such as +44 20 555 0142.
const phonePattern = `^\+\d{1,3} \d{1,2} \d{3} \d{4}$`

func (Companies) Form() []field.Field {
	return []field.Field{
		field.Tab("General"),
		field.Text("name").Label("Company name").Required().Max(160),
		field.Slug("slug", "name").Label("Slug").Max(180),
		field.BelongsTo("category_id", "categories").Label("Category").Display("name").Required().Half(),
		field.Select("city").Label("City").Options(cities).Default("London").Required().Half(),
		field.Toggle("published").Label("Published"),

		field.Tab("Contact and media"),
		field.Section("Public details").Help("Shown on the company's public directory page."),
		field.Text("phone").Label("Phone").Placeholder("+44 20 555 0142").
			Regex(phonePattern).Help("Format: +44 20 555 0142").Required().Half(),
		field.Radio("price_level").Label("Price level").Options([]string{"$", "$$", "$$$"}).Half(),
		field.File("logo").Label("Logo").Image().MaxKB(2048),
		field.File("photos").Label("Photos").Image().MaxKB(4096).Multiple(8).Help("The first photo becomes the cover."),
		field.Section("Branches").Help("The company's other locations; reorder them with the arrows."),
		field.Repeater("branches").Label("Branches").Schema(
			field.Text("name").Label("Branch name").Required().Max(80).Half(),
			field.Select("city").Label("City").Options(cities).Required().Half(),
			field.Text("phone").Label("Phone").Placeholder("+44 20 555 0142").Regex(phonePattern).Half(),
			field.Toggle("sunday").Label("Open on Sundays").Half(),
		).ItemLabel("name").AddLabel("Add branch").MaxItems(10),

		field.Tab("Service"),
		field.Section("Delivery and staff").Columns(3),
		field.Toggle("delivery").Label("Delivery"),
		field.Number("delivery_km").Label("Delivery radius (km)").Required().Min(1).Max(50).
			VisibleWhen("delivery", true).Help("Asked only when delivery is on."),
		field.Number("employees").Label("Employees").Min(1).Max(10000).VisibleTo(isAdmin).Component("stepper"),
		field.Section("Orders").Columns(3),
		field.Money("min_order").Label("Minimum order").Currency("EUR").Min(0).Max(1000),
		field.Time("opens_at").Label("Opens at"),
		field.CheckboxList("payments").Label("Payment methods").Options(paymentMethods),
		field.Section("Opening hours"),
		field.KeyValue("hours").Label("Opening hours").Labels("Day", "Hours").
			Keys("Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday").MaxItems(7),

		field.Tab("Marketing"),
		field.BelongsToMany("amenities", "amenities").Through("amenity_company", "company_id", "amenity_id").
			Label("Amenities").Help("Missing one? Add it on the Amenities page."),
		field.Tags("tags").Label("Tags").Placeholder("terrace, vegan, appointments…").Max(255),
		field.Markdown("description").Label("Description").Max(5000),
		field.RichText("campaign").Label("Special offer").Max(4000).Help("Shown in a highlighted box on the company page."),
	}
}

// Detail lays the company page out in sections; the logo and the name head
// the page.
func (Companies) Detail() []column.Column {
	return []column.Column{
		column.Image("logo").Label(""),
		column.Text("name").Label("Company name"),

		column.Section("General").Columns(3),
		column.BelongsTo("category_id", "categories").Label("Category"),
		column.Text("city").Label("City"),
		column.Boolean("published").Label("Published"),
		column.Text("slug").Label("Slug"),
		column.Date("created_at").Label("Added").Since(),

		column.Section("Contact and service").Columns(3),
		column.Text("phone").Label("Phone"),
		column.Text("price_level").Label("Price level"),
		column.Boolean("delivery").Label("Delivery"),
		column.Number("employees").Label("Employees").VisibleTo(isAdmin),
		column.Money("min_order").Label("Minimum order").Currency("EUR"),
		column.Text("opens_at").Label("Opens at"),
		column.Tags("payments").Label("Payment methods").Map(paymentLabels),
		column.KeyValue("hours").Label("Opening hours").Span(3),
		column.Repeater("branches").Label("Branches").Span(3),

		column.Section("Marketing"),
		column.BelongsToMany("amenities", "amenities").Through("amenity_company", "company_id", "amenity_id").Label("Amenities"),
		column.Tags("tags").Label("Tags"),
		column.RichText("campaign").Label("Special offer").Span(2),
		column.Markdown("description").Label("Description").Span(2),

		column.Section("Photos").Columns(1),
		column.Image("photos").Label("Photos"),
	}
}

func (Companies) Table() []column.Column {
	return []column.Column{
		column.Image("logo").Label(""),
		column.Text("name").Label("Company name").Sortable().Searchable(),
		column.BelongsTo("category_id", "categories").Label("Category"),
		column.Text("city").Label("City").Sortable().Searchable().Editable(),
		column.Text("phone").Label("Phone").Editable(),
		column.Toggle("published").Label("Published"),
		column.Text("price_level").Label("Price").HiddenByDefault(),
		column.Number("employees").Label("Employees").Help("Everyone on the payroll, the branches included.").Sortable().Sum().Avg().VisibleTo(isAdmin).Component("headcount"),
		column.Boolean("delivery").Label("Delivery").HiddenByDefault(),
		column.Money("min_order").Label("Min. order").Currency("EUR").Sortable().Avg().Editable().HiddenByDefault(),
		column.Tags("payments").Label("Payments").Map(paymentLabels).HiddenByDefault(),
		column.BelongsToMany("amenities", "amenities").Through("amenity_company", "company_id", "amenity_id").Label("Amenities"),
		column.Tags("tags").Label("Tags").HiddenByDefault(),
		column.Date("created_at").Label("Added").Since().Sortable(),
	}
}

type Categories struct{ admin.Base[models.Category] }

func (Categories) Meta() admin.Meta {
	return admin.Meta{Slug: "categories", Label: "Categories", Singular: "category", Icon: "tags", Group: "Directory", DefaultSort: "name"}
}

func (Categories) Relations() []admin.Relation {
	return []admin.Relation{admin.HasMany("companies", "category_id").Label("Companies in this category")}
}

func (Categories) Form() []field.Field {
	return []field.Field{
		field.Text("name").Label("Category").Required().Max(80).Unique("categories", "name"),
		field.Color("color").Label("Color").Help("Used in badges and charts."),
	}
}

func (Categories) Table() []column.Column {
	return []column.Column{
		column.Text("name").Label("Category").Sortable().Searchable(),
		column.Color("color").Label("Color"),
		column.Date("created_at").Label("Added").Sortable(),
	}
}

type Amenities struct{ admin.Base[models.Amenity] }

func (Amenities) Meta() admin.Meta {
	return admin.Meta{Slug: "amenities", Label: "Amenities", Singular: "amenity", Icon: "sparkles", Group: "Directory", DefaultSort: "name"}
}

func (Amenities) Form() []field.Field {
	return []field.Field{
		field.Text("name").Label("Amenity").Required().Max(60).Unique("amenities", "name"),
	}
}

func (Amenities) Table() []column.Column {
	return []column.Column{
		column.Text("name").Label("Amenity").Sortable().Searchable(),
		column.Date("created_at").Label("Added").Sortable(),
	}
}

// countOf spells out a count with the right noun, as in "1 company" or
// "3 companies".
func countOf[N ~int | ~int64](n N, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// notifyAdmins tells every admin but the one acting; a failed notification
// is logged, not shown, since the action itself succeeded.
func notifyAdmins(r *web.Request, n admin.Notification) {
	me := models.CurrentUser(r)
	admins, err := model.Query[models.User]().WhereEq("role", models.RoleAdmin).Get(r)
	if err != nil {
		slog.ErrorContext(r, "notify admins", "error", err)
		return
	}
	for _, a := range admins {
		if me != nil && a.ID == me.ID {
			continue
		}
		if err := admin.Notify(r, a.ID, n); err != nil {
			slog.ErrorContext(r, "notify admins", "error", err)
		}
	}
}

var paymentMethods = []field.Option{
	{Value: "card", Label: "Card"},
	{Value: "cash", Label: "Cash"},
	{Value: "contactless", Label: "Contactless"},
	{Value: "invoice", Label: "Invoice"},
}

// paymentLabels shows the stored values by their labels in the table.
var paymentLabels = map[any]string{"card": "Card", "cash": "Cash", "contactless": "Contactless", "invoice": "Invoice"}
