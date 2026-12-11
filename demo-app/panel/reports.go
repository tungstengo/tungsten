package panel

import (
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/admin/widget"

	"app/models"
)

// Reports is the directory's report page: what is live, where, and a tool
// to fix a misspelled city name everywhere at once.
func Reports() page.Page {
	return page.New("reports", "Reports").Icon("chart").Group("Directory").
		Description("How the directory splits by city and category, what is still in draft, and tools to tidy it up.").
		Can(func(r *web.Request) error {
			if models.CurrentUser(r).RoleOf() == models.RoleViewer {
				return auth.Deny("Reports are for editors and admins.")
			}
			return nil
		}).
		Blocks(
			page.Widgets(
				widget.NewStat("Published", publishedShare),
				widget.NewStat("Drafts", draftTotal).DownIsGood(),
				widget.NewStat("Added this week", addedThisWeek),
			),
			page.Table("By city", cityRows).With(
				column.Text("city").Label("City"),
				column.Number("total").Label("Companies"),
				column.Number("live").Label("Published"),
				column.Number("drafts").Label("Drafts"),
			).Description("Excludes companies in the trash").Half(),
			page.Table("By category", categoryRows).With(
				column.Text("category").Label("Category"),
				column.Number("total").Label("Companies"),
				column.Date("last").Label("Last added").Since(),
			).Half(),
			page.Form("rename_city", "Fix a city name", renameCity).
				Description("Renames the city on every company in it.").
				With(
					field.Section("").Columns(2),
					field.Select("from").Label("Current name").Options(cities).Required(),
					field.Text("to").Label("New name").Required().Max(60),
				).
				Submit("Rename").
				Confirm("This changes every company in this city. Continue?"),
			page.Markdown("**Note:** This page is defined in Go with the `admin/page` package; its tables and numbers come fresh from the database on every visit. "+
				"To add a page of your own, put a `page.New(...)` in `c.Pages`."),
		)
}

func draftTotal(r *web.Request) (widget.Stat, error) {
	n, err := liveCompanies(r).WhereEq("published", false).Count(r)
	return widget.Stat{Value: float64(n), Hint: "waiting to be published"}, err
}

func addedThisWeek(r *web.Request) (widget.Stat, error) {
	n, err := liveCompanies(r).WhereGe("created_at", date.Now(r).AddDate(0, 0, -7)).Count(r)
	return widget.Stat{Value: float64(n), Hint: "last 7 days"}, err
}

type cityRow struct {
	City   string `db:"city"`
	Total  int64  `db:"total"`
	Live   int64  `db:"live"`
	Drafts int64  `db:"drafts"`
}

func cityRows(r *web.Request) ([]map[string]any, error) {
	rows, err := companiesTable(r).
		Select("city").
		SelectRaw("count(*) as total").
		SelectRaw("sum(case when published then 1 else 0 end) as live").
		SelectRaw("sum(case when published then 0 else 1 end) as drafts").
		GroupBy("city").OrderByDesc("total").OrderBy("city").
		Get[cityRow](r)
	out := make([]map[string]any, len(rows))
	for i, c := range rows {
		out[i] = map[string]any{"city": c.City, "total": c.Total, "live": c.Live, "drafts": c.Drafts}
	}
	return out, err
}

type categoryRow struct {
	Category string    `db:"category"`
	Total    int64     `db:"total"`
	Last     time.Time `db:"last"`
}

func categoryRows(r *web.Request) ([]map[string]any, error) {
	rows, err := companiesTable(r).Join("categories", "categories.id", "=", "companies.category_id").
		Select("categories.name as category").
		SelectRaw("count(*) as total").
		SelectRaw("max(companies.created_at) as last").
		GroupBy("categories.name").OrderByDesc("total").
		Get[categoryRow](r)
	out := make([]map[string]any, len(rows))
	for i, c := range rows {
		out[i] = map[string]any{"category": c.Category, "total": c.Total, "last": c.Last}
	}
	return out, err
}

func renameCity(r *web.Request, in action.Input) (action.Result, error) {
	from := in.Values.String("from")
	to := strings.TrimSpace(in.Values.String("to"))
	// Under DEMO_TENANCY the city is the workspace: renaming one would move
	// its companies into another workspace, so the tool is off there.
	if _, split := admin.CurrentTenant(r); split {
		return action.Result{}, auth.Deny("Cities are workspaces here; renaming one is turned off.")
	}
	n, err := model.Query[models.Company]().WhereEq("city", from).Update(r, db.Values{"city": to})
	if err != nil {
		return action.Result{}, err
	}
	return action.Message("Renamed %q to %q on %s.", from, to, countOf(n, "company", "companies")), nil
}
