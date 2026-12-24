// Package admin is an admin panel for Laravel for Go applications. Install
// it in bootstrap/app.go:
//
//	Packages: []laravel.Package{
//		admin.New(func(c *admin.Config) {
//			c.CanAccess = func(r *web.Request) error { return auth.Allow(isAdmin(r)) }
//			c.Resources = []admin.Resource{resources.Companies{}}
//		}),
//	},
//
// The panel is a React app served from the package's embedded build, so the
// application needs no Node or Vite of its own.
package admin

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/schedule"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/lg"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/admin/widget"
)

// Config is the panel's settings.
type Config struct {
	// Path is where the panel lives. ADMIN_PATH sets it; default "/admin".
	Path string
	// Brand is the name in the panel's header. ADMIN_BRAND sets it;
	// default "Admin".
	Brand string
	// Logo replaces the letter tile beside the brand, in the header and on
	// the sign-in page: an absolute path such as "/brand/logo.svg" (served
	// from the app's public folder) or an http(s) URL. LogoDark is used in
	// the dark theme when set. ADMIN_LOGO sets Logo.
	Logo, LogoDark string
	// Color is the brand colour, "#rrggbb": it replaces the blue accent
	// (links, toggles, focus rings) of the Classic theme, the panel's own
	// look; other themes keep their palettes. Pick one dark enough to read
	// on white; dark mode uses a lighter mix of it. ADMIN_COLOR sets it.
	Color string
	// Favicon is the tab icon, an absolute path or an http(s) URL. Without
	// one the tab shows the first letter of Brand on Color.
	Favicon string
	// Locale is the panel's language for users who have not picked one in
	// the user menu: "en", "ar", "de", "es", "fr", "pt-BR", "tr", or "auto"
	// for the first of the browser's languages the panel speaks. Without it
	// the panel follows the app's own language (APP_LOCALE), in English when
	// it does not speak that one. ADMIN_LOCALE sets it.
	Locale string
	// IdleTimeout signs a user out of this browser after that long without
	// using the panel: their next click opens the sign-in page, which says
	// why. Requests the panel sends by itself, such as the bell's, do not
	// count as use. With it, the sign-in page has no "Keep me signed in"
	// and a remember-me cookie does not open the panel. Panel and app share
	// one session, so timing out signs the browser out of the app too.
	// 0, the default, leaves it to SESSION_LIFETIME.
	// ADMIN_IDLE_MINUTES sets it in minutes.
	IdleTimeout time.Duration
	// UploadQuotaMB is how many megabytes of files one user may upload in
	// 24 hours, counted over every File and Media field; 0 means 500.
	// ADMIN_UPLOAD_QUOTA_MB sets it.
	UploadQuotaMB int
	// DemoAccounts are shown on the sign-in page, each a button that fills
	// the form: for a public demo, whose visitors should not guess. The
	// panel's version shows too, there and in the user menu. Never
	// set it in a real app; it prints the passwords on the page. These
	// accounts have no per-account sign-in limit, so no visitor can lock
	// the others out by guessing wrong on purpose.
	DemoAccounts []DemoAccount
	// Dashboards lets each user build dashboards of their own from the
	// resources they may see, and share them (adds a migration).
	Dashboards bool
	// ContentLocales are the content languages of Translatable fields,
	// the default first: []string{"en", "tr"}. The panel's own language is
	// Locale.
	ContentLocales []string
	// Theme is the look users start with, until they pick their own in
	// the Appearance dialog: "classic" (the default), "slate", "contrast",
	// or one of Themes or a plugin's. ADMIN_THEME sets it.
	Theme string
	// Density is the starting density: "comfortable" (the default) or
	// "compact", which tightens rows, controls and cards. ADMIN_DENSITY
	// sets it.
	Density string
	// Themes are the app's own themes; see Theme.
	Themes []Theme
	// Scripts are the app's own JavaScript modules, loaded after the panel:
	// an absolute path ("/js/admin.js", from the public folder) or
	// an https URL. They add React components with
	// window.Admin.register(kind, name, component) for fields, columns and
	// widgets that name them with Component. They run with the signed-in
	// user's rights in the panel: load only your own code.
	Scripts []string
	// CSP replaces the Content-Security-Policy of the panel's page, for an
	// app that loads assets from elsewhere (a CDN). {nonce} stands for the
	// request's nonce, which the panel's script and style tags carry. Empty
	// uses the panel's own strict policy; see SECURITY.md.
	CSP string
	// ImageSources narrows the images the panel's page may load to its own
	// site, data: and blob: URLs and these origins ("https://cdn.example.com",
	// your S3 bucket's), instead of any https address. An image elsewhere,
	// such as one pasted into rich text, then does not load, so it cannot
	// tell another site who is looking at the panel. Ignored with CSP.
	// ADMIN_IMAGE_SOURCES (comma-separated) sets it.
	ImageSources []string
	// AdminEmails is ADMIN_EMAILS, a comma-separated list of the email
	// addresses that may use the panel, for a CanAccess that checks it (as
	// the one admin/cmd/install writes does). The panel itself does not
	// read it: CanAccess decides.
	AdminEmails []string
	// CanAccess decides who may use the panel. Return nil to allow, or an
	// auth.Allow / auth.Deny error. When it is nil, every request is denied.
	CanAccess func(r *web.Request) error
	// Resources are the models the panel manages, in menu order.
	Resources []Resource
	// Widgets are the numbers and charts at the top of the dashboard.
	Widgets []widget.Widget
	// HideLatestRecords leaves the dashboard to the Widgets: without it,
	// each resource's five latest records follow below them.
	HideLatestRecords bool
	// Plugins add parts other people wrote: resources, pages, widgets,
	// settings, migrations, endpoints and scripts; see Plugin.
	Plugins []Plugin
	// Pages are the app's own pages in the menu, built from blocks (stats,
	// charts, tables, text, forms) at {path}/p/{slug}; see package page.
	Pages []page.Page
	// ActivityLog records every create, update, delete and action made in
	// the panel, with who made it and what changed. It adds a migration
	// for its admin_activity table; run migrate after turning it on.
	ActivityLog bool
	// ActivityAccess decides how much of the log each user reads. Nil lets
	// everyone read the entries about records they may see (ActivitySeen),
	// and the super role the whole log (ActivityAll). For a log that only
	// managers read:
	//
	//	c.ActivityAccess = func(r *web.Request) admin.ActivityAccess {
	//		if isManager(r) {
	//			return admin.ActivityAll
	//		}
	//		return admin.ActivityNone
	//	}
	ActivityAccess func(r *web.Request) ActivityAccess
	// Settings are app-wide values edited on a Settings page and read with
	// admin.Setting. Setting them adds a migration for the panel's
	// admin_settings table; run migrate.
	Settings []field.Field
	// CanSettings decides who may open the Settings page. Nil lets every
	// panel user in, or, with Roles, the Super role only.
	CanSettings func(r *web.Request) error
	// Notifications turns on the bell in the panel's header and Notify. It
	// adds a migration for the admin_notifications table; run migrate.
	Notifications bool
	// SavedViews lets each user save a list's filters, search and sort as a
	// named view of their own. It adds a migration for admin_views.
	SavedViews bool
	// Profile adds a page where each user edits their own account; see
	// Profile.
	Profile *ProfilePage
	// Roles adds a permission matrix (role × resource × operation) that the
	// Super role edits in the panel; see Roles.
	Roles *Roles
	// Tenancy splits the panel between tenants (teams, shops); see Tenancy.
	Tenancy *Tenancy
	// TwoFactor lets users turn on sign-in codes from an authenticator app
	// on their Security page; see TwoFactor.
	TwoFactor *TwoFactors
	// PasswordReset adds "Forgot password?" to the sign-in page; see
	// PasswordReset.
	PasswordReset *PasswordResets
	// User describes the signed-in user for the header (name, email,
	// avatar). Without it the header shows the user's id.
	User func(r *web.Request) UserInfo
}

// DemoAccount is one account of a public demo, shown on the sign-in page.
type DemoAccount struct {
	// Label says who the account is ("Manager: every right").
	Label    string `json:"label"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

var resourceSlug = regexp.MustCompile(`^[a-z0-9]+([_-][a-z0-9]+)*$`)

// Panel is the admin package. Create it with New.
type Panel struct {
	configure  []func(*Config)
	cfg        Config
	bySlug     map[string]Resource
	countCache *countCache

	// What plugins registered (plugin.go).
	owners           map[string][]string
	demo             demoUsers
	demoMade         demoUsers // users that demo visitors made or changed
	pluginMigrations []db.Migration
	pluginRoutes     []pluginRoutes
	clientRoutes     []clientRoutes
	pluginAssets     map[string]fs.FS
	pluginAssetSets  map[string]map[string]*asset
	pluginScripts    []pluginScript
	pluginChecks     []pluginCheck
	pluginThemes     []pluginTheme
	banners          []func(*web.Request) *Banner
	assets           map[string]*asset
	words            lg.Words
}

// New returns the panel. Each configure function changes the settings read
// from the environment.
func New(configure ...func(*Config)) *Panel {
	return &Panel{configure: configure, countCache: newCountCache()}
}

//go:embed views
var views embed.FS

//go:embed all:dist
var dist embed.FS

// The folder is not called lang: in debug mode Laravel for Go would take that
// for the app's own where the panel's tests run.
//
//go:embed sentences/*.json
var sentences embed.FS

// Register installs the panel's views, assets and routes.
func (p *Panel) Register(app *laravel.Registrar) error {
	env := app.Env()
	p.cfg = Config{
		Path:    env.String("ADMIN_PATH", "/admin"),
		Brand:   env.String("ADMIN_BRAND", "Admin"),
		Logo:    env.String("ADMIN_LOGO", ""),
		Color:   env.String("ADMIN_COLOR", ""),
		Locale:  env.String("ADMIN_LOCALE", ""),
		Theme:   env.String("ADMIN_THEME", ""),
		Density: env.String("ADMIN_DENSITY", ""),

		AdminEmails:   env.List("ADMIN_EMAILS"),
		UploadQuotaMB: env.Int("ADMIN_UPLOAD_QUOTA_MB", 0),
		IdleTimeout:   time.Duration(env.Int("ADMIN_IDLE_MINUTES", 0)) * time.Minute,
		ImageSources:  env.List("ADMIN_IMAGE_SOURCES"),
	}
	for _, change := range p.configure {
		change(&p.cfg)
	}
	if len(p.cfg.DemoAccounts) > 0 && env.String("APP_ENV", "") == "production" {
		// A public demo means it; anywhere else it is a leak.
		slog.Warn("admin: DemoAccounts are set in production: their passwords show on the sign-in page to anyone")
	}
	p.cfg.Path = "/" + strings.Trim(p.cfg.Path, "/")
	if p.cfg.IdleTimeout > 0 {
		app.Middleware(func(m *laravel.Middleware) { m.Web.Append(web.MiddlewareFunc(watchRemembered)) })
	}
	if err := p.registerPlugins(app); err != nil {
		return err
	}
	p.pluginAssetSets = map[string]map[string]*asset{}
	for name, files := range p.pluginAssets {
		set, err := loadAssets(files)
		if err != nil {
			return fmt.Errorf("admin: plugin %s assets: %w", name, err)
		}
		p.pluginAssetSets[name] = set
	}

	p.bySlug = map[string]Resource{}
	for _, res := range p.cfg.Resources {
		slug := res.Meta().Slug
		if slug == "" {
			return fmt.Errorf("admin: resource %T has no Meta().Slug", res)
		}
		// Slugs are URL segments and permission keys; ":" is kept for
		// namespacing permissions (page:…, a plugin's), so it is refused.
		if !resourceSlug.MatchString(slug) {
			return fmt.Errorf("admin: resource slug %q must be lowercase letters, digits, dashes and underscores", slug)
		}
		if _, dup := p.bySlug[slug]; dup {
			return fmt.Errorf("admin: two resources use the slug %q", slug)
		}
		if res.Meta().SoftDeletes && !lg.HasColumn(res.modelType(), deletedAt) {
			return fmt.Errorf("admin: resource %q has SoftDeletes but %s has no deleted_at field; add DeletedAt *time.Time", slug, res.modelType().Name())
		}
		p.bySlug[slug] = res
	}
	for _, c := range p.pluginChecks {
		if err := c.run(); err != nil {
			return fmt.Errorf("admin: plugin %s: %w", c.plugin, err)
		}
	}

	if err := p.checkThemes(); err != nil {
		return err
	}
	if err := p.checkMethods(); err != nil {
		return err
	}
	if err := p.checkBuilds(); err != nil {
		return err
	}
	if err := p.checkActions(); err != nil {
		return err
	}
	if err := p.checkBrand(); err != nil {
		return err
	}
	if err := p.checkWidgets(); err != nil {
		return err
	}
	if err := p.checkDetails(); err != nil {
		return err
	}
	if err := p.checkPivots(); err != nil {
		return err
	}
	if err := p.checkRelated(); err != nil {
		return err
	}
	if err := p.checkFilters(); err != nil {
		return err
	}
	if err := p.checkColumns(); err != nil {
		return err
	}
	if err := p.checkForms(); err != nil {
		return err
	}
	if err := p.checkTabs(); err != nil {
		return err
	}
	if err := p.checkSummaries(); err != nil {
		return err
	}
	if err := p.checkSettings(); err != nil {
		return err
	}
	if err := p.checkPages(); err != nil {
		return err
	}
	if err := p.checkRoles(); err != nil {
		return err
	}
	if err := p.checkTenancy(); err != nil {
		return err
	}

	viewFiles, err := fs.Sub(views, "views")
	if err != nil {
		return err
	}
	app.Views("admin", viewFiles)
	said, err := fs.Sub(sentences, "sentences")
	if err != nil {
		return err
	}
	app.Translations(said)

	assets, err := fs.Sub(dist, "dist")
	if err != nil {
		return err
	}
	if p.assets, err = loadAssets(assets); err != nil {
		return err
	}

	if migrations := p.migrations(); len(migrations) > 0 {
		app.Migrations(migrations...)
	}
	if p.usesUploads() {
		app.Schedule(func(_ context.Context, s *schedule.Schedule) {
			// At seventeen past: apps put their own hourly work at the
			// top of the hour, and in a test the tasks of one minute share
			// the test's transaction.
			s.Call("admin-prune-uploads", func(ctx context.Context) error {
				_, err := p.pruneUploads(ctx)
				return err
			}).HourlyAt(17)
		})
	}
	app.Web(p.routes)
	app.Bare(p.clientRouting)
	app.Commands(&resourceCommand{}, &skillsCommand{}, &doctorCommand{p: p},
		&langCommand{p: p, dir: filepath.Join(app.Config().App.BasePath, "lang")})
	if p.usesUploads() {
		app.Commands(&pruneCommand{p: p})
	}
	return nil
}

// migrations are the panel's own and its plugins' migrations for this
// configuration: Register adds them to the app, and admin:doctor checks
// that each has run.
func (p *Panel) migrations() []db.Migration {
	var out []db.Migration
	if p.cfg.ActivityLog {
		out = append(out, db.Migration{Name: ActivityMigration, Run: createActivityTable})
	}
	if len(p.cfg.Settings) > 0 {
		out = append(out, db.Migration{Name: SettingsMigration, Run: createSettingsTable})
	}
	if p.cfg.Notifications {
		out = append(out, db.Migration{Name: NotificationsMigration, Run: createNotificationsTable})
	}
	if p.cfg.Roles != nil {
		out = append(out, db.Migration{Name: RolesMigration, Run: p.createPermissionsTable})
	}
	if p.cfg.ActivityLog && p.cfg.Tenancy != nil {
		out = append(out, db.Migration{Name: ActivityTenantMigration, Run: addActivityTenant})
	}
	if p.cfg.TwoFactor != nil {
		out = append(out, db.Migration{Name: TwoFactorMigration, Run: createTwoFactorTable})
	}
	if p.usesMedia() {
		out = append(out, db.Migration{Name: MediaMigration, Run: createMediaTable})
	}
	if p.usesTags() {
		out = append(out, db.Migration{Name: TagsMigration, Run: createTagTables})
	}
	if p.cfg.Dashboards {
		out = append(out, db.Migration{Name: DashboardsMigration, Run: createDashboardsTable})
	}
	if len(p.pluginMigrations) > 0 {
		out = append(out, p.pluginMigrations...)
	}
	if p.cfg.SavedViews {
		out = append(out, db.Migration{Name: ViewsMigration, Run: createViewsTable})
	}
	if p.usesUploads() {
		out = append(out, db.Migration{Name: UploadsMigration, Run: createUploadsTable})
	}
	return out
}
