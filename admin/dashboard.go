package admin

import (
	"sync"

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

// dashboard answers GET {path}/api/dashboard: each listed resource's record
// count and its latest records in the resource's default order.
func (p *Panel) dashboard(r *web.Request) *web.Response {
	if p.cfg.HideLatestRecords {
		return lg.JSON(map[string]any{"resources": []dashboardResource{}})
	}
	listed := p.listed(r)
	out := make([]dashboardResource, 0, len(listed))
	for _, res := range listed {
		meta, table := metaFor(r, res), tableFor(r, res)
		q := listQuery{Page: 1, PerPage: dashboardRecent, Sort: meta.DefaultSort, Order: newestFirst(res)}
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
		labels = p.imageURLs(r, res, table, page.Data, labels)
		out = append(out, dashboardResource{Slug: meta.Slug, Total: page.Total, Recent: page.Data, Labels: labels})
	}
	return lg.JSON(map[string]any{"resources": out})
}

// newestFirst is the order of a resource's latest records. An integer key
// grows with each record and its primary key index serves the order, where
// created_at is often not indexed: on a large table, sorting by it reads
// every row. Other keys (a UUID) need not grow, so those records go by
// created_at, and a model with neither keeps its default sort.
func newestFirst(res Resource) string {
	switch t := res.modelType(); {
	case lg.IsInteger(t, "id"):
		return "-id"
	case lg.HasColumn(t, "created_at"):
		return "-created_at"
	}
	return ""
}

type resourceTotal struct {
	Slug  string `json:"slug"`
	Total int    `json:"total"`
}

// totals answers GET {path}/api/totals: every listed resource's record
// count, for the menu's badges. Every page asks for it, so it reads no rows:
// the dashboard's latest records are ordered by created_at, which a large
// table may not index, and the menu never shows them. The counts run side
// by side and come from the panel's count cache (querycache.go).
func (p *Panel) totals(r *web.Request) *web.Response {
	listed := p.listed(r)
	out := make([]resourceTotal, len(listed))
	errs := make([]error, len(listed))
	var wg sync.WaitGroup
	for i, res := range listed {
		wg.Go(func() {
			errs[i] = sheltered(func() error {
				n, err := res.countWhere(r, res, listQuery{})
				out[i] = resourceTotal{Slug: res.Meta().Slug, Total: n}
				return err
			})
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return failRecord(err)
		}
	}
	return lg.JSON(map[string]any{"resources": out})
}
