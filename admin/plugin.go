package admin

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/event"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/admin/widget"
)

// A Plugin adds a part to the panel that someone else wrote: a blog, a
// shop's orders, an audit report. It is a Go package; the app adds it with
// go get and one line:
//
//	c.Plugins = []admin.Plugin{blog.New()}
//
// A plugin names itself and registers what it brings through the
// Registry it is given. The interface stays this small on purpose: what a
// plugin may add grows as new Registry methods, which never break a plugin
// already written.
type Plugin interface {
	// Name is the plugin's short, unique name, lowercase letters, digits
	// and dashes ("blog"). It prefixes the plugin's settings, its
	// endpoints and its files.
	Name() string
	// Register adds the plugin's parts. It runs once, at startup, after
	// the app's own configure function.
	Register(r *Registry) error
}

// Registry is what a plugin registers its parts through. Every name it
// adds (a resource or page slug, a setting, a migration) must be free: the
// app refuses to start, naming the plugin, when two parts claim one name.
type Registry struct {
	panel  *Panel
	plugin string
	app    *laravel.Registrar
}

// Banner is a line above every panel page, for a state the user should not
// miss: "You are signed in as Ada". With Button and Post it has a button
// that POSTs to Post, a path on this site, and then follows the answer's
// "redirect" or reloads the page.
type Banner struct {
	Text   string `json:"text"`
	Button string `json:"button,omitempty"`
	Post   string `json:"post,omitempty"`
}

// Banner adds a banner: show is asked on each page load and returns nil
// for no banner.
func (r *Registry) Banner(show func(*web.Request) *Banner) {
	r.panel.banners = append(r.panel.banners, show)
}

// Path is what the panel's addresses start with, for links a plugin builds:
// "/admin", or "" for a panel at the root of its site, so that
// r.Path()+"/r/orders" is right in both.
func (r *Registry) Path() string { return r.panel.prefix() }

// App is the app's own Laravel for Go registrar, for what a plugin brings
// beyond the panel: event listeners, scheduled tasks, console commands,
// queued jobs, a log handler. Name what it adds after the plugin
// ("queue-panel-heartbeat"), as the app's own names share it.
func (r *Registry) App() *laravel.Registrar { return r.app }

// Resources adds resources to the menu and the role matrix, after the
// app's own.
func (r *Registry) Resources(resources ...Resource) {
	r.panel.cfg.Resources = append(r.panel.cfg.Resources, resources...)
	for _, res := range resources {
		r.panel.owners["resource "+res.Meta().Slug] = append(r.panel.owners["resource "+res.Meta().Slug], r.plugin)
	}
}

// ofPlugin tells whether a plugin added the resource.
func (p *Panel) ofPlugin(slug string) bool {
	return slices.ContainsFunc(p.owners["resource "+slug], func(o string) bool { return o != "the app" })
}

// Pages adds pages to the menu.
func (r *Registry) Pages(pages ...page.Page) {
	r.panel.cfg.Pages = append(r.panel.cfg.Pages, pages...)
	for _, pg := range pages {
		r.panel.owners["page "+readPage(pg).Def.Slug] = append(r.panel.owners["page "+readPage(pg).Def.Slug], r.plugin)
	}
}

// Widgets adds widgets to the dashboard, after the app's own.
func (r *Registry) Widgets(widgets ...widget.Widget) {
	r.panel.cfg.Widgets = append(r.panel.cfg.Widgets, widgets...)
}

// Settings adds fields to the Settings page. Their names must start with
// the plugin's name and an underscore ("blog_posts_per_page"), so they
// never take a setting the app or another plugin keeps.
func (r *Registry) Settings(fields ...field.Field) {
	r.panel.cfg.Settings = append(r.panel.cfg.Settings, fields...)
	for _, f := range fields {
		if fieldDef(f).IsInput() {
			key := "setting " + fieldDef(f).Name
			r.panel.owners[key] = append(r.panel.owners[key], r.plugin)
		}
	}
}

// Migrations adds the plugin's own tables. Name them after the plugin
// ("2027_01_10_000000_create_blog_posts_table"); like the app's, they only
// go forward: removing the plugin keeps its tables.
func (r *Registry) Migrations(migrations ...db.Migration) {
	r.panel.pluginMigrations = append(r.panel.pluginMigrations, migrations...)
	for _, m := range migrations {
		r.panel.owners["migration "+m.Name] = append(r.panel.owners["migration "+m.Name], r.plugin)
	}
}

// Routes adds the plugin's own endpoints under {path}/plugins/{name}/,
// behind the panel's sign-in, access, tenancy and role checks, as its other
// pages are.
//
//	r.Routes(func(route *routing.Router) {
//		route.Get("/stats", stats) // GET /admin/plugins/blog/stats
//	})
func (r *Registry) Routes(register func(route *routing.Router)) {
	r.panel.pluginRoutes = append(r.panel.pluginRoutes, pluginRoutes{plugin: r.plugin, register: register})
}

// ClientRoutes adds endpoints for programs instead of the browser, such as
// a command-line tool or an assistant that reads the panel, under the same
// {path}/plugins/{name}/ as Routes. signIn says whose request it is, from
// what the program sends with it; it is a middleware such as auth.Via
// returns:
//
//	r.ClientRoutes(auth.Via(func(r *web.Request) (*models.User, error) {
//		return userOfKey(r, r.BearerToken()) // nil for a wrong key
//	}), func(route *routing.Router) {
//		route.Get("/orders", orders) // GET /admin/plugins/shop-api/orders
//	})
//
// Then the panel's own checks run on every request, as they do for a page:
// CanAccess, the tenant (see InTenant) and the roles. A request signIn
// names no user for is a 401, and every error is JSON, never a page.
//
// No session is started and no cookie is read: being signed in to the
// panel in a browser opens nothing here, and r.Session must not be called.
// So the panel's two-factor code and idle sign-out, which live in the
// session, do not guard these endpoints: whatever signIn accepts must be
// made behind them, in the panel. Nor does the panel limit how often signIn
// is tried.
func (r *Registry) ClientRoutes(signIn web.Middleware, register func(route *routing.Router)) {
	r.panel.clientRoutes = append(r.panel.clientRoutes, clientRoutes{plugin: r.plugin, signIn: signIn, register: register})
}

// Assets serves the plugin's built files (JS, CSS, images) at
// {path}/plugins/{name}/assets/, and Script loads one of them on every
// panel page, where it can add React components with
// window.Admin.register (see Config.Scripts).
//
//	//go:embed dist
//	var dist embed.FS
//	files, _ := fs.Sub(dist, "dist")
//	r.Assets(files)
//	r.Script("blog.js")
func (r *Registry) Assets(files fs.FS) {
	r.panel.pluginAssets[r.plugin] = files
}

// Check runs check once every plugin has registered and the panel knows
// all its resources, before the app starts: a plugin that names resources
// or columns refuses there a mistake its Register could not see yet. The
// error stops the app, with the plugin's name.
func (r *Registry) Check(check func() error) {
	r.panel.pluginChecks = append(r.panel.pluginChecks, pluginCheck{plugin: r.plugin, run: check})
}

// ListColumns names a resource's list columns, whoever may see them, for a
// Check: a plugin that reads a resource's records with Rows can refuse at
// startup a column the list does not have. False for a resource the panel
// does not have, and before Check runs.
func (r *Registry) ListColumns(slug string) ([]string, bool) {
	res, ok := r.panel.bySlug[slug]
	if !ok {
		return nil, false
	}
	return columnNames(specs(res.Table())), true
}

// pluginCheck is a plugin's Check, run with its name.
type pluginCheck struct {
	plugin string
	run    func() error
}

// Script loads one of the plugin's Assets on every panel page.
func (r *Registry) Script(file string) {
	r.panel.pluginScripts = append(r.panel.pluginScripts, pluginScript{plugin: r.plugin, file: file})
}

type pluginRoutes struct {
	plugin   string
	register func(route *routing.Router)
}

type clientRoutes struct {
	plugin   string
	signIn   web.Middleware
	register func(route *routing.Router)
}

type pluginScript struct {
	plugin, file string
}

var pluginName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// registerPlugins runs each plugin's Register after the app's own
// configuration, then checks that no two parts claim one name.
func (p *Panel) registerPlugins(app *laravel.Registrar) error {
	// Register may run more than once (a test boots the app again), so
	// start each time from what the app itself configured.
	p.owners = map[string][]string{}
	p.pluginAssets = map[string]fs.FS{}
	p.pluginMigrations, p.pluginRoutes, p.pluginScripts, p.pluginThemes = nil, nil, nil, nil
	p.banners, p.clientRoutes, p.pluginChecks = nil, nil, nil
	for _, res := range p.cfg.Resources {
		// Register names the resource without a slug; "claimed twice" would not.
		if slug := res.Meta().Slug; slug != "" {
			p.owners["resource "+slug] = append(p.owners["resource "+slug], "the app")
		}
	}
	for _, pg := range p.cfg.Pages {
		p.owners["page "+readPage(pg).Def.Slug] = append(p.owners["page "+readPage(pg).Def.Slug], "the app")
	}
	for _, f := range p.cfg.Settings {
		if fieldDef(f).IsInput() {
			p.owners["setting "+fieldDef(f).Name] = append(p.owners["setting "+fieldDef(f).Name], "the app")
		}
	}
	for _, name := range panelMigrations {
		p.owners["migration "+name] = append(p.owners["migration "+name], "the panel")
	}

	seen := map[string]bool{}
	for _, plugin := range p.cfg.Plugins {
		name := plugin.Name()
		if !pluginName.MatchString(name) {
			return fmt.Errorf("admin: plugin name %q must be lowercase letters, digits and dashes", name)
		}
		if seen[name] {
			return fmt.Errorf("admin: two plugins are named %q", name)
		}
		seen[name] = true
		settingsBefore := len(p.cfg.Settings)
		if err := plugin.Register(&Registry{panel: p, plugin: name, app: app}); err != nil {
			return fmt.Errorf("admin: plugin %s: %w", name, err)
		}
		prefix := strings.ReplaceAll(name, "-", "_") + "_"
		for _, f := range p.cfg.Settings[settingsBefore:] {
			if fieldDef(f).IsInput() && !strings.HasPrefix(fieldDef(f).Name, prefix) {
				return fmt.Errorf("admin: plugin %s: setting %q must start with %q", name, fieldDef(f).Name, prefix)
			}
		}
	}
	for _, c := range p.clientRoutes {
		if c.signIn == nil {
			return fmt.Errorf("admin: plugin %s: ClientRoutes needs a sign-in: without one nobody could use its endpoints", c.plugin)
		}
	}
	for _, s := range p.pluginScripts {
		if p.pluginAssets[s.plugin] == nil {
			return fmt.Errorf("admin: plugin %s loads script %q but registers no Assets", s.plugin, s.file)
		}
		if _, err := fs.Stat(p.pluginAssets[s.plugin], s.file); err != nil {
			return fmt.Errorf("admin: plugin %s: script %q is not in its Assets", s.plugin, s.file)
		}
	}
	for key, owners := range p.owners {
		if len(owners) > 1 {
			return fmt.Errorf("admin: %s is claimed by %s", key, strings.Join(owners, " and "))
		}
	}
	return nil
}

// panelMigrations are the panel's own migration names, which a plugin's
// must not reuse.
var panelMigrations = []string{ActivityMigration, SettingsMigration, NotificationsMigration, ViewsMigration, RolesMigration, TwoFactorMigration, ActivityTenantMigration, MediaMigration, TagsMigration, DashboardsMigration, UploadsMigration}

// pluginRouting mounts each plugin's endpoints behind the panel's guard.
func (p *Panel) pluginRouting(route *routing.Router, base string) {
	// A plugin's endpoints answer like the panel's API: from behind the
	// guard, with no copy in a cache. Its assets, served below without the
	// guard, stay cacheable.
	guard := web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		return p.guard(web.Handler(next))(r)
	})
	for _, pr := range p.pluginRoutes {
		route.Prefix(base+"/plugins/"+pr.plugin).Middleware(noStore, guard).Group(pr.register)
	}
	if len(p.pluginAssets) > 0 {
		route.Get(base+"/plugins/{plugin}/assets/{file...}", p.servePluginAsset).Name("admin.plugin.assets")
	}
}

// noStore keeps a plugin's answers out of a browser's or a proxy's cache.
var noStore = web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if res != nil {
		res = res.WithHeader("Cache-Control", "no-store")
	}
	return res
})

// clientKey marks the requests of ClientRoutes, which a program sends.
type clientKey struct{}

func fromClient(r *web.Request) bool { return r.Context().Value(clientKey{}) != nil }

// clientRouting mounts the endpoints plugins have for programs, outside the
// app's web middleware: no session, no cookie, no CSRF token. Their errors
// are JSON whatever the request accepts, so that a guest is told so and not
// sent to a sign-in page.
func (p *Panel) clientRouting(route *routing.Router, _ *config.Config) {
	guard := web.MiddlewareFunc(func(r *web.Request, next web.Next) *web.Response {
		// A CanAccess that lets everyone in still means everyone signed in.
		if auth.ID(r) == "" {
			return web.Fail(auth.ErrUnauthenticated)
		}
		return p.guard(web.Handler(next))(r.WithContext(context.WithValue(r.Context(), clientKey{}, true)))
	})
	for _, c := range p.clientRoutes {
		route.JSON().Prefix(p.prefix()+"/plugins/"+c.plugin).Middleware(noStore, c.signIn, guard).Group(c.register)
	}
}

// servePluginAsset serves a plugin's file. Plugin files are not
// pre-compressed; the versioned URL from pluginScriptURLs is cached.
func (p *Panel) servePluginAsset(r *web.Request) *web.Response {
	files, ok := p.pluginAssetSets[r.PathValue("plugin")]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	a := files[r.PathValue("file")]
	if a == nil {
		return web.Abort(http.StatusNotFound)
	}
	return a.respond(r, r.PathValue("file"))
}

// pluginScriptURLs are the plugins' scripts as Config.Scripts entries.
func (p *Panel) pluginScriptURLs() []string {
	base := p.prefix()
	var out []string
	for _, s := range p.pluginScripts {
		v := ""
		if a := p.pluginAssetSets[s.plugin][s.file]; a != nil {
			v = "?v=" + a.version
		}
		out = append(out, base+"/plugins/"+s.plugin+"/assets/"+s.file+v)
	}
	return out
}

// The panel's own pages, as RecordChanged.Resource and the activity log
// name them. A resource's slug never starts with @, so none is taken for
// one of these.
const (
	// ResourceSettings is the settings page.
	ResourceSettings = "@settings"
	// ResourceAccount is a user's change to their own account, a new
	// password through a reset link (the action password_reset) included.
	ResourceAccount = "@account"
	// ResourceRoles is the roles page.
	ResourceRoles = "@roles"
)

// RecordChanged is dispatched, through the framework's events, after the
// panel writes a record (inside a transaction, once it commits). Listen to
// it in the app's listeners.All with laravel.Listen, or in a plugin
// through the app its Registry gives:
//
//	func (b *Blog) Register(r *admin.Registry) error {
//		r.App().Listeners(laravel.Listen(b.reindex))
//		return nil
//	}
//	func (b *Blog) reindex(ctx context.Context, e admin.RecordChanged) error { ... }
//
// The panel's own pages dispatch it too, with Resource one of
// ResourceSettings, ResourceAccount and ResourceRoles.
type RecordChanged struct {
	// Resource is the resource's slug.
	Resource string
	// RecordID is the record's id; empty for a header action, which is
	// about the resource as a whole.
	RecordID string
	// Title is the record's name as the panel shows it ("Harbour Market");
	// empty when there is none.
	Title string
	// Action is created, updated, deleted, restored, force_deleted,
	// imported, or an action's name.
	Action string
	// UserID is the signed-in user's id.
	UserID string
	// Changes are the fields an update changed, by field name, old and new
	// value, both as the model's field holds them. A password shows only that it changed ("••••••").
	Changes map[string]Change
	// Values are what was written, by field name, with passwords masked:
	// a new or imported record's fields, an action's form, or the names of
	// the settings or account fields that changed ("fields"). A value has the
	// type of the model's field, and a BelongsTo is the id, in an action's
	// form too.
	Values map[string]any
}

// changeHeard tells whether anything listens to RecordChanged.
func changeHeard(ctx context.Context) bool {
	return event.HasListeners[RecordChanged](ctx)
}

// dispatchChange tells the listeners of a write that is saved already. One
// that fails or panics is logged: to the user the write would seem to have
// failed, and be made a second time.
func dispatchChange(ctx context.Context, e RecordChanged) {
	if err := sheltered(func() error { return event.Dispatch(ctx, e) }); err != nil {
		slog.ErrorContext(ctx, "admin: a RecordChanged listener failed; those registered after it may not have heard of this", append([]any{"resource", e.Resource, "action", e.Action, "error", err}, stackOf(err)...)...)
	}
}
