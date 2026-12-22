package panel

import (
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"

	"shop/models"
)

// lowStock is where a product's stock counts as running low.
const lowStock = 5

var productStatuses = []field.Option{
	{Value: models.ProductActive, Label: "On sale"},
	{Value: models.ProductDraft, Label: "Draft"},
	{Value: models.ProductArchived, Label: "Archived"},
}

type Products struct{ admin.Base[models.Product] }

func (Products) Meta() admin.Meta {
	return admin.Meta{Slug: "products", Label: "Products", Singular: "product", Icon: "package", Group: "Catalogue",
		DefaultSort: "-created_at", Search: []string{"sku"}, SoftDeletes: true, Import: true}
}

// Table lets staff fix a price or a stock count without opening the
// product: both are Editable, through the form's rules. Clerks see stock,
// not prices: hiding the column hides the form's price as well.
func (Products) Table() []column.Column {
	return []column.Column{
		column.Media("photos").Label(""),
		column.Text("name").Label("Product").Sortable().Searchable(),
		column.Text("sku").Label("SKU").Searchable(),
		column.BelongsTo("category_id", "categories").Label("Category"),
		column.Money("price").Label("Price").Currency(currency).Sortable().Editable().VisibleTo(managers),
		column.Number("stock").Label("Stock").Sortable().Editable().Sum(),
		column.Badge("status").Label("Status").Map(labels(productStatuses)).Tones(map[any]string{
			models.ProductActive: "positive", models.ProductDraft: "neutral", models.ProductArchived: "warning",
		}),
		column.Toggle("featured").Label("Featured"),
		column.Tags("tags").Label("Tags").Shared(),
		column.Date("created_at").Label("Added").Since().Sortable().HiddenByDefault(),
	}
}

func (Products) Form() []field.Field {
	return []field.Field{
		field.Section("Product").Columns(2),
		field.Text("name").Label("Name").Translatable().Required().Max(120),
		field.Text("sku").Label("SKU").Required().Max(40).Regex(`^[A-Z0-9-]+$`).Unique("products", "sku").Help("Capitals, digits and dashes."),
		field.BelongsTo("category_id", "categories").Label("Category").Display("name").Required(),
		field.Select("status").Label("Status").Options(productStatuses).Default(models.ProductActive).Required(),
		field.Section("Price and stock").Columns(3),
		field.Money("price").Label("Price").Currency(currency).Required().Min(0).Max(10000).VisibleTo(managers),
		field.Number("stock").Label("In stock").Required().Min(0).Max(100000),
		field.Toggle("featured").Label("Featured on the home page"),
		field.Section("Photos").Help("The first photo is the product's cover in the shop."),
		field.Media("photos").Label("Photos").Image().Multiple(8).MaxKB(8192).Disk("public"),
		field.Section("Description"),
		field.Tags("tags").Label("Tags").Shared().Help("Pick from the tags in use, or type a new one."),
		field.Markdown("description").Label("Description").Translatable().Max(5000),
	}
}

func (Products) Tabs() []admin.Tab {
	return []admin.Tab{
		admin.NewTab("on_sale", "On sale").Where("status", models.ProductActive),
		admin.NewTab("low_stock", "Low stock").Where("status", models.ProductActive).WhereLt("stock", lowStock),
		admin.NewTab("drafts", "Drafts").Where("status", models.ProductDraft),
		admin.NewTab("archived", "Archived").Where("status", models.ProductArchived),
	}
}

func (Products) Filters() []filter.Filter {
	return []filter.Filter{
		filter.BelongsTo("category_id", "categories").Label("Category"),
		filter.Select("status").Label("Status").Options(productStatuses),
		filter.Boolean("featured").Label("Featured"),
		filter.NumberRange("stock").Label("Stock"),
		filter.Tags("tags").Label("Tag"),
	}
}

func (Products) Actions() []action.Action {
	return []action.Action{
		action.Bulk("restock", "Restock").Form(
			field.Number("amount").Label("Add to stock").Required().Min(1).Max(10000),
		).Handle(restock),
		action.Bulk("archive", "Archive").Confirm("Take the selected products off sale?").Handle(setStatus(models.ProductArchived, "archived")),
		action.Bulk("publish", "Put on sale").Handle(setStatus(models.ProductActive, "put on sale")),
	}
}

// Can lets clerks look after stock; deleting and changing what is on sale
// is a manager's call.
func (Products) Can(r *web.Request, op admin.Op, _ *models.Product) error {
	switch op {
	case admin.OpView, admin.OpUpdate, admin.OpExport:
		return nil
	case admin.OpAction:
		if admin.ActionName(r) == "restock" || models.IsManager(r) {
			return nil
		}
	default:
		if models.IsManager(r) {
			return nil
		}
	}
	return auth.Deny("Ask a manager.")
}

func restock(r *web.Request, in action.Input) (action.Result, error) {
	n, _ := in.Values.Float("amount")
	amount := int64(n)
	products, err := model.Query[models.Product]().WhereIn("id", in.IDs).Get(r)
	if err != nil {
		return action.Result{}, err
	}
	for _, p := range products {
		if _, err := model.Query[models.Product]().WhereEq("id", p.ID).Update(r, db.Values{"stock": p.Stock + amount}); err != nil {
			return action.Result{}, err
		}
	}
	return action.Message("Added %d to the stock of %d %s.", amount, len(products), plural(int64(len(products)), "product", "products")), nil
}

func setStatus(status, done string) action.Handler {
	return func(r *web.Request, in action.Input) (action.Result, error) {
		n, err := model.Query[models.Product]().WhereIn("id", in.IDs).Update(r, db.Values{"status": status})
		return action.Message("%d %s %s.", n, plural(n, "product", "products"), done), err
	}
}

func managers(r *web.Request) bool { return models.IsManager(r) }

type Categories struct{ admin.Base[models.Category] }

func (Categories) Meta() admin.Meta {
	return admin.Meta{Slug: "categories", Label: "Categories", Singular: "category", Icon: "tags", Group: "Catalogue", DefaultSort: "name"}
}

func (Categories) Table() []column.Column {
	return []column.Column{column.Text("name").Label("Name").Sortable().Searchable().Editable()}
}

func (Categories) Form() []field.Field {
	return []field.Field{field.Text("name").Label("Name").Required().Max(60).Unique("categories", "name")}
}

func (Categories) Relations() []admin.Relation {
	return []admin.Relation{admin.HasMany("products", "category_id").Label("Products")}
}

func (Categories) Can(r *web.Request, op admin.Op, _ *models.Category) error {
	if op == admin.OpView || models.IsManager(r) {
		return nil
	}
	return auth.Deny("Ask a manager.")
}
