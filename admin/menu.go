package admin

import (
	"slices"

	"go.laravel.com/web"
)

// menuResource says itself whether it stands in the menu.
type menuResource interface {
	Resource
	InMenu(r *web.Request) bool
}

// inMenu reports whether the resource has a place of its own in this user's
// menu and on their dashboard. One without is as open as ever: its pages by
// their address, as a list of related records, in pickers and in the search.
func inMenu(r *web.Request, res Resource) bool {
	m, ok := res.(menuResource)
	return !ok || m.InMenu(r)
}

// listed are the visible resources that stand in this user's menu.
func (p *Panel) listed(r *web.Request) []Resource {
	return slices.DeleteFunc(p.visible(r), func(res Resource) bool { return !inMenu(r, res) })
}
