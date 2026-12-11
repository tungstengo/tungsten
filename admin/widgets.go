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
func (p *Panel) widgets(r *web.Request) *web.Response {
	return web.JSON(map[string]any{"widgets": widgetsData(r, p.cfg.Widgets)})
}
