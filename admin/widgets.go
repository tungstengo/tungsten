package admin

import (
	"fmt"
	"slices"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
	"github.com/tungstengo/tungsten/admin/widget"
)

type widgetData struct {
	def.Widget
	Data any `json:"data"`
	// Failed hides one broken widget instead of failing the dashboard.
	Failed bool `json:"failed,omitempty"`
}

// widgets answers GET {path}/api/widgets with every widget and its data.
// With roles on, a widget that does not say who sees it (VisibleTo) is the
// super role's, as a page without Can is: its numbers may come from any
// table, so a role's grants cannot decide it. admin.CanView ties one to a
// resource's view right; widget.Count and CountPerDay are tied to theirs.
func (p *Panel) widgets(r *web.Request) *web.Response {
	list := p.cfg.Widgets
	if limitedRole(r) {
		list = nil
		for _, w := range p.cfg.Widgets {
			if widgetDef(w).Visible != nil || widgetDef(w).Resource != "" {
				list = append(list, w)
			}
		}
	}
	return lg.JSON(map[string]any{"widgets": widgetsData(r, list)})
}

// scopedRows is scope.Rows for widgets: the rows of a resource the user
// may see, as its list shows them.
func (p *Panel) scopedRows(r *web.Request, slug string) (string, []any, error) {
	res, ok := p.bySlug[slug]
	if !ok {
		return "", nil, fmt.Errorf("admin: no resource %q", slug)
	}
	return res.scopedSQL(r, res, listQuery{})
}

// checkWidgets stops the app on a resource widget naming no resource.
func (p *Panel) checkWidgets() error {
	for _, w := range p.allWidgets() {
		if slug := widgetDef(w).Resource; slug != "" {
			res, ok := p.bySlug[slug]
			if !ok {
				return fmt.Errorf("admin: widget %q counts resource %q, which is not registered", widgetDef(w).Label, slug)
			}
			if col := widgetDef(w).Column; col != "" && !lg.HasColumn(res.modelType(), col) {
				return fmt.Errorf("admin: widget %q reads %s of %q, which is not a column of %s", widgetDef(w).Label, col, slug, res.modelType().Name())
			}
		}
	}
	return nil
}

// allWidgets are the dashboard's widgets and the pages'.
func (p *Panel) allWidgets() []widget.Widget {
	all := slices.Clone(p.cfg.Widgets)
	for _, pg := range p.cfg.Pages {
		for _, b := range readPage(pg).Blocks {
			all = append(all, readBlock(b).Widgets...)
		}
	}
	return all
}
