package admin

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// Tab is a named, ready-made view of a resource's list, shown as a tab
// above it with its row count, e.g. "Live" and "Drafts":
//
//	func (Companies) Tabs() []admin.Tab {
//		return []admin.Tab{
//			admin.NewTab("live", "Live").Where("published", true),
//			admin.NewTab("drafts", "Drafts").Where("published", false),
//		}
//	}
//
// An "All" tab comes first on its own. Filters and search apply on top of
// the chosen tab.
type Tab struct {
	spec  TabSpec
	where []condition
}

// TabSpec is the tab as the frontend receives it in the schema.
type TabSpec struct {
	Name  string `json:"name"`
	Label string `json:"label"`
}

// NewTab starts a tab; name goes in the URL (?tab=live), label on screen.
func NewTab(name, label string) Tab { return Tab{spec: TabSpec{Name: name, Label: label}} }

// Where keeps rows whose column equals value.
func (t Tab) Where(column string, value any) Tab {
	t.where = append(t.where, condition{column, "=", value})
	return t
}

// WhereNot keeps rows whose column differs from value, those where it is
// empty (NULL) included; WhereNot(column, "") keeps the ones that hold
// something.
func (t Tab) WhereNot(column string, value any) Tab {
	t.where = append(t.where, condition{column, "!=", value})
	return t
}

// WhereNull keeps rows whose column is empty (NULL).
func (t Tab) WhereNull(column string) Tab {
	t.where = append(t.where, condition{column, "null", nil})
	return t
}

// WhereNotNull keeps rows whose column has a value.
func (t Tab) WhereNotNull(column string) Tab {
	t.where = append(t.where, condition{column, "not_null", nil})
	return t
}

// WhereLt keeps rows whose column is below value, e.g. a "Low stock" tab:
// WhereLt("stock", 5).
func (t Tab) WhereLt(column string, value any) Tab {
	t.where = append(t.where, condition{column, "<", value})
	return t
}

// WhereLe keeps rows whose column is value or below.
func (t Tab) WhereLe(column string, value any) Tab {
	t.where = append(t.where, condition{column, "<=", value})
	return t
}

// WhereGe keeps rows whose column is value or above.
func (t Tab) WhereGe(column string, value any) Tab {
	t.where = append(t.where, condition{column, ">=", value})
	return t
}

// Spec returns the tab's description for the schema.
func (t Tab) Spec() TabSpec { return t.spec }

type tabResource interface {
	Resource
	Tabs() []Tab
}

func tabsOf(res Resource) []Tab {
	if tr, ok := res.(tabResource); ok {
		return tr.Tabs()
	}
	return nil
}

// tabsFor drops the tabs on a value hidden from this user: which records a
// tab keeps tells as much as the value would.
func tabsFor(r *web.Request, res Resource) []Tab {
	tabs := tabsOf(res)
	if len(tabs) == 0 {
		return nil
	}
	hidden := hiddenValues(r, res)
	return slices.DeleteFunc(slices.Clone(tabs), func(t Tab) bool {
		return slices.ContainsFunc(t.where, func(c condition) bool { return slices.Contains(hidden, c.Column) })
	})
}

func tabSpecs(tabs []Tab) []TabSpec {
	out := []TabSpec{}
	for _, t := range tabs {
		out = append(out, t.spec)
	}
	return out
}

// tabConditions returns the conditions of the tab the request names; an
// unknown tab, or one on a hidden column, is ignored, like such a filter.
func tabConditions(r *web.Request, res Resource, name string) []condition {
	if name == "" {
		return nil
	}
	for _, t := range tabsFor(r, res) {
		if t.spec.Name == name {
			return t.where
		}
	}
	return nil
}

// counts answers GET {path}/api/r/{resource}/counts: how many records the
// "All" tab, each Tab and the trash hold, without search or filters, for
// the badges on the tabs.
func (p *Panel) counts(r *web.Request) *web.Response {
	res, ok := p.bySlug[r.PathValue("resource")]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	// Every badge is its own COUNT; they run side by side, so the slowest
	// one, not their sum, is what the user waits for.
	queries := map[string]listQuery{"all": {}}
	for _, t := range tabsFor(r, res) {
		queries["tab:"+t.spec.Name] = listQuery{Where: t.where}
	}
	trash := trashOpen(r, res)
	if trash {
		queries["trash"] = listQuery{Trashed: true}
	}
	results := make(map[string]int, len(queries))
	var mu sync.Mutex
	var wg sync.WaitGroup
	var firstErr error
	for key, q := range queries {
		wg.Go(func() {
			var n int
			err := sheltered(func() (err error) {
				n, err = res.countWhere(r, res, q)
				return err
			})
			mu.Lock()
			defer mu.Unlock()
			if err != nil && firstErr == nil {
				firstErr = err
			}
			results[key] = n
		})
	}
	wg.Wait()
	if firstErr != nil {
		return failRecord(firstErr)
	}
	tabs := map[string]int{}
	for key, n := range results {
		if name, ok := strings.CutPrefix(key, "tab:"); ok {
			tabs[name] = n
		}
	}
	out := map[string]any{"all": results["all"], "tabs": tabs}
	if trash {
		out["trash"] = results["trash"]
	}
	return lg.JSON(out)
}

// checkTabs finds tab rules on columns the model lacks, at startup: the
// model's query builder would panic on them at the first request.
func (p *Panel) checkTabs() error {
	for _, res := range p.cfg.Resources {
		for _, t := range tabsOf(res) {
			for _, c := range t.where {
				if !lg.HasColumn(res.modelType(), c.Column) {
					return fmt.Errorf("admin: tab %q of %q filters on %q, which is not a column of %s", t.spec.Name, res.Meta().Slug, c.Column, res.modelType().Name())
				}
			}
		}
	}
	return nil
}

// checkSummaries finds Sum and Avg on columns the model lacks, at startup,
// for the same reason as checkTabs.
func (p *Panel) checkSummaries() error {
	for _, res := range p.cfg.Resources {
		for _, c := range specs(res.Table()) {
			if len(c.Summary) > 0 && !lg.HasColumn(res.modelType(), c.Name) {
				return fmt.Errorf("admin: column %q of %q has Sum or Avg but is not a column of %s", c.Name, res.Meta().Slug, res.modelType().Name())
			}
		}
	}
	return nil
}
