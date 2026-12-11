package admin

import (
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// dashboardRecent is how many of each resource's latest records the
// dashboard lists.
const dashboardRecent = 5

type dashboardResource struct {
	Slug   string           `json:"slug"`
	Total  int              `json:"total"`
	Recent []map[string]any `json:"recent"`
	// Labels holds Relation columns' display values, as in a list page.
	Labels map[string]map[string]string `json:"labels,omitempty"`
}

// dashboard answers GET {path}/api/dashboard: every resource's record count
// and its latest records in the resource's default order.
func (p *Panel) dashboard(r *web.Request) *web.Response {
	visible := p.visible(r)
	out := make([]dashboardResource, 0, len(visible))
	for _, res := range visible {
		meta, table := metaFor(r, res), tableFor(r, res)
		q := listQuery{Page: 1, PerPage: dashboardRecent, Sort: meta.DefaultSort}
		if lg.HasColumn(res.modelType(), "created_at") {
			q.Order = "-created_at"
		}
		page, err := res.list(r, res, q, table, meta)
		if err != nil {
			return web.Fail(err)
		}
		labels, err := p.relationLabels(r, res, table, page.Data)
		if err != nil {
			return web.Fail(err)
		}
		// As on a list page: a Translatable value goes out as its
		// languages, for the browser to show the user's.
		p.expandTranslations(res, table, page.Data)
		cleanRichColumns(table, page.Data)
		labels = imageURLs(r, table, page.Data, labels)
		out = append(out, dashboardResource{Slug: meta.Slug, Total: page.Total, Recent: page.Data, Labels: labels})
	}
	return web.JSON(map[string]any{"resources": out})
}
