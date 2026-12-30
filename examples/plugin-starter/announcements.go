// Package announcements is a starter for a Tungsten admin panel plugin: a
// small but complete one, to copy and rename. It shows each part a plugin
// usually has:
//
//   - a migration for its own table (migration.go),
//   - a resource to list, create and edit its records (resource.go),
//   - a page every panel user may read (page.go),
//   - a dashboard widget, a setting and a banner (below),
//   - options set with methods on the plugin (Can),
//   - tests that run it inside a real app (announcements_test.go).
//
// An app adds it with one line:
//
//	c.Plugins = []admin.Plugin{announcements.New()}
package announcements

import (
	"log/slog"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/widget"
	"go.laravel.com/web"
)

// Name is the plugin's name: lowercase letters, digits and dashes, unique
// among the app's plugins. Settings the plugin adds start with it.
const Name = "announcements"

// bannerSetting turns the banner on and off on the panel's Settings page.
const bannerSetting = "announcements_banner"

// Plugin is the announcements plugin. Build it with New.
type Plugin struct {
	can func(*web.Request) error
}

// New returns the plugin with its defaults: with roles on, the resource is
// in the role matrix, so only the super role may manage announcements until
// the Roles page grants another role; every panel user may read the page.
func New() *Plugin { return &Plugin{} }

// Can limits who may manage announcements, on top of the panel's rules.
// Options are methods that return the plugin, so they chain.
func (p *Plugin) Can(can func(*web.Request) error) *Plugin {
	p.can = can
	return p
}

// Name is "announcements".
func (*Plugin) Name() string { return Name }

// Register adds the plugin's parts. It runs once at startup, after the
// app's own configuration; an error it returns stops the app at startup.
func (p *Plugin) Register(r *admin.Registry) error {
	r.Migrations(migrations...)
	r.Resources(Announcements{can: p.can})
	r.Pages(p.page())
	r.Widgets(widget.Count("Announcements", "announcements"))
	r.Settings(field.Toggle(bannerSetting).Label("Show the newest announcement above every panel page"))
	r.Banner(banner)
	return nil
}

// banner shows the newest published announcement while the setting is on.
// It runs on every panel page load, so it does one small query. An error is
// logged and shows no banner: the page itself still opens.
func banner(r *web.Request) *admin.Banner {
	on, _, err := admin.Setting(r, bannerSetting)
	if err != nil {
		slog.ErrorContext(r, "announcements: the banner's setting cannot be read", "error", err)
		return nil
	}
	if show, _ := on.(bool); !show {
		return nil
	}
	newest, err := published(r, 1)
	if err != nil {
		slog.ErrorContext(r, "announcements: the newest announcement cannot be read", "error", err)
		return nil
	}
	if len(newest) == 0 {
		return nil
	}
	return &admin.Banner{Text: newest[0].Title}
}
