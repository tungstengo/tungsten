package panel

import (
	"cmp"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/widget"

	"app/models"
)

// Widgets are the dashboard's numbers and charts.
func Widgets() []widget.Widget {
	// Counts over the whole directory need not be to the second: each is
	// kept for a minute, so the dashboard opens at once on a large table.
	// With roles on, each widget says whose it is: a role that may view
	// companies sees the companies' numbers.
	companies, categories := admin.CanView("companies"), admin.CanView("categories")
	return []widget.Widget{
		widget.NewStat("Companies", companyTotal).Description("last 30 days vs the 30 before").CacheFor(time.Minute).VisibleTo(companies),
		widget.NewStat("Published", publishedShare).CacheFor(time.Minute).VisibleTo(companies),
		widget.NewStat("Categories", categoryTotal).CacheFor(time.Minute).VisibleTo(categories),
		widget.CountPerDay("New companies", "companies", "created_at", 30).Description("Last 30 days, per day").CacheFor(time.Minute),
		widget.Bar("Companies by city", companiesByCity).Half().CacheFor(time.Minute).VisibleTo(companies),
		widget.Bar("Companies by category", companiesByCategory).Half().CacheFor(time.Minute).VisibleTo(companies),
		widget.Custom("Publishing status", "publish-ring", publishRing).Description("The app's own component: public/js/admin.js").Half().CacheFor(time.Minute).VisibleTo(companies),
	}
}

// liveCompanies leaves out the trash, which the panel keeps in deleted_at,
// and, with DEMO_TENANCY, the other cities: the panel narrows its own
// queries to the workspace, an app's widgets do it with CurrentTenant.
func liveCompanies(r *web.Request) *model.Builder[models.Company] {
	q := model.Query[models.Company]().WhereNull("deleted_at")
	if t, ok := admin.CurrentTenant(r); ok {
		q = q.WhereEq("city", t.ID)
	}
	return q
}

// companiesTable is liveCompanies for grouped counts.
func companiesTable(r *web.Request) *db.Query {
	q := db.Table("companies").WhereNull("companies.deleted_at")
	if t, ok := admin.CurrentTenant(r); ok {
		q = q.WhereEq("companies.city", t.ID)
	}
	return q
}

func companyTotal(r *web.Request) (widget.Stat, error) {
	s, err := widget.Count("", "companies").Data(r)
	if err != nil {
		return widget.Stat{}, err
	}
	stat := s.(widget.Stat)
	n, err := liveCompanies(r).Count(r)
	stat.Value = float64(n)
	return stat, err
}

func publishedShare(r *web.Request) (widget.Stat, error) {
	total, err := liveCompanies(r).Count(r)
	if err != nil {
		return widget.Stat{}, err
	}
	live, err := liveCompanies(r).WhereEq("published", true).Count(r)
	if err != nil || total == 0 {
		return widget.Stat{Value: float64(live)}, err
	}
	return widget.Stat{Value: float64(live), Hint: lang.Get(r, ":percent% of companies are published", "percent", live*100/total)}, nil
}

// publishRing's words go with its numbers: the component has no language files.
func publishRing(r *web.Request) (any, error) {
	total, err := liveCompanies(r).Count(r)
	if err != nil {
		return nil, err
	}
	live, err := liveCompanies(r).WhereEq("published", true).Count(r)
	return map[string]any{"live": live, "total": total, "words": map[string]string{
		"live": lang.Get(r, "Published"), "drafts": lang.Get(r, "Drafts"), "total": lang.Get(r, "Total"),
	}}, err
}

func categoryTotal(r *web.Request) (widget.Stat, error) {
	n, err := model.Query[models.Category]().Count(r)
	return widget.Stat{Value: float64(n), Hint: lang.Get(r, "business types in the directory")}, err
}

// The bar charts let the database count, one row per group, instead of
// loading every company: the dashboard stays fast with thousands of them.

type groupCount struct {
	Label string `db:"label"`
	N     int64  `db:"n"`
}

func companiesByCity(r *web.Request) (widget.Chart, error) {
	rows, err := companiesTable(r).
		Select("city as label").SelectRaw("count(*) as n").GroupBy("city").
		Get[groupCount](r)
	return chartOf(rows), err
}

func companiesByCategory(r *web.Request) (widget.Chart, error) {
	rows, err := companiesTable(r).Join("categories", "categories.id", "=", "companies.category_id").
		Select("categories.name as label").SelectRaw("count(*) as n").GroupBy("categories.name").
		Get[groupCount](r)
	return chartOf(rows), err
}

// chartOf orders groups largest first, then by name.
func chartOf(rows []groupCount) widget.Chart {
	slices.SortFunc(rows, func(a, b groupCount) int { return cmp.Or(cmp.Compare(b.N, a.N), cmp.Compare(a.Label, b.Label)) })
	c := widget.Chart{}
	for _, row := range rows {
		c.Labels = append(c.Labels, row.Label)
		c.Values = append(c.Values, float64(row.N))
	}
	return c
}
