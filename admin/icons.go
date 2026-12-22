package admin

import (
	"fmt"
	"slices"
)

// iconNames are the menu icons the interface carries, by the names
// admin/ui/src/icons.ts gives them. Another name shows as a plain circle.
var iconNames = []string{
	"activity", "award", "banknote", "bar-chart", "bed", "bed-double", "bell", "book", "book-open", "bookmark",
	"box", "briefcase", "bug", "building", "building-2", "calendar", "calendar-check", "calendar-days",
	"camera", "campaign", "car", "chart", "chart-column", "chart-pie", "clipboard", "clock", "cloud", "code",
	"coffee", "coupon", "credit-card", "database", "discount", "door", "door-open", "dumbbell", "file",
	"file-text", "flag", "folder", "gauge", "gift", "globe", "graduation-cap", "grid", "hammer", "headphones",
	"heart", "home", "hotel", "house", "image", "inbox", "invoice", "key", "landmark", "layers", "layout-grid",
	"leaf", "life-buoy", "list", "list-checks", "lock", "mail", "map", "map-pin", "megaphone", "message",
	"message-circle", "message-square", "money", "news", "newspaper", "order", "package", "palette", "percent",
	"phone", "pie-chart", "plane", "plugin", "puzzle", "receipt", "report", "restaurant", "school", "server",
	"settings", "shield", "ship", "shipping", "shop", "shopping-bag", "shopping-cart", "sparkles", "star",
	"stethoscope", "store", "support", "tag", "tags", "tasks", "terminal", "ticket", "tool", "trending-up",
	"truck", "user", "users", "utensils", "video", "wallet", "warehouse", "wrench",
}

// strangeIcons lists the menu entries and actions whose icon the interface lacks, for
// admin:doctor: the menu works all the same, with a circle in its place.
func (p *Panel) strangeIcons() []doctorProblem {
	var out []doctorProblem
	check := func(kind, slug, icon string) {
		if icon == "" || slices.Contains(iconNames, icon) {
			return
		}
		out = append(out, doctorProblem{
			Check: "icon", Subject: slug,
			Message: fmt.Sprintf("The %s %q has the icon %q, which the panel does not carry: the menu shows a circle.", kind, slug, icon),
			Fix:     "Pick one of the names at https://tungstengo.com/docs/resources/#icons.",
		})
	}
	for _, res := range p.cfg.Resources {
		check("resource", res.Meta().Slug, res.Meta().Icon)
	}
	for _, pg := range p.cfg.Pages {
		check("page", readPage(pg).Def.Slug, readPage(pg).Def.Icon)
	}
	for _, res := range p.cfg.Resources {
		for _, a := range actionsOf(res) {
			check("action", res.Meta().Slug+"/"+readAction(a).Def.Name, readAction(a).Def.Icon)
		}
	}
	return out
}
