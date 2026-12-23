// Package mcp is the Tungsten admin panel's MCP server: an AI assistant,
// such as Claude, reads the panel's records with a key its user makes, and
// sees only what that user sees.
//
//	c.Plugins = []admin.Plugin{
//		mcp.New[models.User]().Resources("orders", "customers"),
//	}
//
// It is read-only, and it reads only the resources you name: nothing is
// open by default. Records are read with admin.Rows and admin.Record, so
// the roles, each resource's Can and Query, the tenant and hidden columns
// apply as they do in the list.
//
// A user makes a key on the panel's "AI access" page, behind the panel's
// own sign-in and two-factor code, and gives it to the assistant. The key
// is shown once and stored as a hash. It ends on the day the user picked,
// when they revoke it, and when their password changes. What an assistant
// reads goes to the company that runs it: tell your users so.
package mcp

import (
	"errors"
	"fmt"
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
)

// Name is the plugin's name, and the start of its address:
// {panel}/plugins/mcp/server.
const Name = "mcp"

// Plugin is the MCP server and its keys. Build it with New.
type Plugin[U auth.Authenticatable] struct {
	resources []string
	users     auth.Users[U]
	can       func(*web.Request) error
	// address is the server's path, once registered.
	address string
}

// New returns the plugin for U, the app's user model. Name what assistants
// may read with Resources; without any the app does not start.
func New[U auth.Authenticatable]() *Plugin[U] {
	return &Plugin[U]{users: auth.ModelUsers[U]{}}
}

// Resources adds resources, by slug, that assistants may read. Each user
// still reads only what they may view in the panel.
func (p *Plugin[U]) Resources(slugs ...string) *Plugin[U] {
	for _, s := range slugs {
		if !slices.Contains(p.resources, s) {
			p.resources = append(p.resources, s)
		}
	}
	return p
}

// Users says how a key's user is found. An app that gives Laravel a finder
// of its own (Options.Users in bootstrap/app.go), to keep suspended
// accounts out for example, gives the same one here: Laravel does not ask
// it for a request that brings a key.
//
//	mcp.New[models.User]().Users(models.Users{})
func (p *Plugin[U]) Users(users auth.Users[U]) *Plugin[U] {
	p.users = users
	return p
}

// Can narrows who may connect an assistant, on top of the roles: without
// it, everyone who may use the panel, or with roles on, every role that may
// view AI access. A user it refuses does not see the page, and the keys
// they made before stop working.
func (p *Plugin[U]) Can(can func(*web.Request) error) *Plugin[U] {
	p.can = can
	return p
}

// Name is the plugin's name.
func (*Plugin[U]) Name() string { return Name }

// Register adds the page, its table and the server's address.
func (p *Plugin[U]) Register(r *admin.Registry) error {
	if len(p.resources) == 0 {
		return errors.New(`name what assistants may read, such as mcp.New[models.User]().Resources("orders")`)
	}
	if p.users == nil {
		return errors.New("Users needs a finder, not nil")
	}
	p.address = r.Path() + "/plugins/" + Name + "/server"
	r.Migrations(keysTable)
	r.Resources(access[U]{plugin: p})
	r.ClientRoutes(signIn[U]{p}, func(route *routing.Router) {
		route = route.Middleware(web.MiddlewareFunc(p.admit))
		route.Post("/server", p.serve)
		// Assistants try a GET as well, and are told it is not allowed. As
		// no route of this plugin's it would be the panel's, which sends a
		// guest to its sign-in page.
		route.Get("/server", p.serve)
	})
	r.Check(func() error {
		for _, slug := range p.resources {
			if slug == accessSlug {
				return fmt.Errorf("Resources: %q holds the keys themselves, so assistants cannot read it", slug)
			}
			if _, ok := r.ListColumns(slug); !ok {
				return fmt.Errorf("Resources: the panel has no resource %q", slug)
			}
		}
		return nil
	})
	return nil
}
