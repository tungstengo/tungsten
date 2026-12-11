package admin

import (
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/widget"
)

type widgetData struct {
	widget.Spec
	Data any `json:"data"`
	// Failed hides one broken widget instead of failing the dashboard.
	Failed bool `json:"failed,omitempty"`
}

// widgets answers GET {path}/api/widgets with every widget and its data.
// With roles on, a widget that does not say who sees it (VisibleTo) is the
// super role's, as a page without Can is: its numbers may come from any
// table, so a role's grants cannot decide it. admin.CanView ties one to a
// resource's view right.
func (p *Panel) widgets(r *web.Request) *web.Response {
	list := p.cfg.Widgets
	if limitedRole(r) {
		list = nil
		for _, w := range p.cfg.Widgets {
			if w.Spec().Visible != nil {
				list = append(list, w)
			}
		}
	}
	return web.JSON(map[string]any{"widgets": widgetsData(r, list)})
}
