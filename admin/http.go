package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

const (
	defaultPerPage = 25
	maxPerPage     = 100
)

func (p *Panel) routes(route *routing.Router, _ *config.Config) {
	base := p.prefix()

	// Sign-in is open to guests; everything else passes the guard.
	route.Get(base+"/_assets/{file...}", p.serveAsset).Name("admin.assets")
	route.Get(base+"/login", p.secure(p.loginPage)).Name("admin.login")
	route.Post(base+"/api/login", p.secure(p.login)).Name("admin.login.store")
	route.Post(base+"/api/logout", p.secure(p.logout)).Name("admin.logout")
	route.Post(base+"/api/login/two-factor", p.secure(p.loginTwoFactor)).Name("admin.login.two_factor")
	route.Get(base+"/api/two-factor", p.guard(p.twoFactorStatus)).Name("admin.two_factor")
	route.Post(base+"/api/two-factor/enable", p.guard(p.enableTwoFactor)).Name("admin.two_factor.enable")
	route.Post(base+"/api/two-factor/confirm", p.guard(p.confirmTwoFactor)).Name("admin.two_factor.confirm")
	route.Post(base+"/api/two-factor/disable", p.guard(p.disableTwoFactor)).Name("admin.two_factor.disable")
	route.Post(base+"/api/two-factor/recovery-codes", p.guard(p.newRecovery)).Name("admin.two_factor.recovery")
	if p.cfg.PasswordReset != nil {
		route.Get(base+"/forgot-password", p.secure(p.guestPage)).Name("admin.password.forgot")
		route.Get(base+"/reset-password/{token}", p.secure(p.guestPage)).Name("password.reset")
		route.Post(base+"/api/password/forgot", p.secure(p.forgotPassword)).Name("admin.password.email")
		route.Get(base+"/api/password/check", p.secure(p.checkReset)).Name("admin.password.check")
		route.Post(base+"/api/password/reset", p.secure(p.resetPassword)).Name("admin.password.update")
	}

	route.Get(base+"/api/me", p.guard(p.me)).Name("admin.me")
	route.Get(base+"/api/alive", p.guard(p.alive)).Name("admin.alive")
	route.Get(base+"/api/profile", p.guard(p.profile)).Name("admin.profile")
	route.Get(base+"/api/settings", p.guard(p.settings)).Name("admin.settings")
	route.Get(base+"/api/profile/options/{field}", p.guard(searching(p.profileOptions))).Name("admin.profile.options")
	route.Get(base+"/api/settings/options/{field}", p.guard(searching(p.settingOptions))).Name("admin.settings.options")
	route.Get(base+"/api/notifications", p.guard(p.notifications)).Name("admin.notifications")
	route.Post(base+"/api/notifications/read", p.guard(p.readNotifications)).Name("admin.notifications.read")
	route.Get(base+"/api/views", p.guard(p.views)).Name("admin.views")
	route.Post(base+"/api/views", p.guard(p.storeView)).Name("admin.views.store")
	route.Delete(base+"/api/views/{id}", p.guard(p.destroyView)).Name("admin.views.destroy")
	route.Patch(base+"/api/settings", p.guard(p.updateSettings)).Name("admin.settings.update")
	route.Patch(base+"/api/profile", p.guard(p.updateProfile)).Name("admin.profile.update")
	route.Get(base+"/api/schema", p.guard(p.schema)).Name("admin.schema")
	route.Get(base+"/api/roles", p.guard(p.roles)).Name("admin.roles")
	route.Post(base+"/api/tenant", p.guard(p.switchTenant)).Name("admin.tenant")
	route.Put(base+"/api/roles", p.guard(p.updateRoles)).Name("admin.roles.update")
	route.Get(base+"/api/dashboard", p.guard(throttled("dashboard", dashboardRate, p.dashboard))).Name("admin.dashboard")
	route.Get(base+"/api/totals", p.guard(throttled("dashboard", dashboardRate, p.totals))).Name("admin.totals")
	route.Post(base+"/api/upload", p.guard(p.upload)).Name("admin.upload").Limits(web.Limits{Uploads: p.uploadRoom()}).Timeout(uploadTimeout)
	route.Get(base+"/api/files/{resource}/{field}", p.guard(p.privateFile)).Name("admin.files")
	route.Get(base+"/api/r/{resource}", p.guard(searching(p.list))).Name("admin.list")
	route.Post(base+"/api/r/{resource}", p.guard(p.store)).Name("admin.store")
	route.Get(base+"/api/search", p.guard(searching(p.search))).Name("admin.search")
	route.Get(base+"/api/widgets", p.guard(throttled("dashboard", dashboardRate, p.widgets))).Name("admin.widgets")
	route.Get(base+"/api/pages/{page}", p.guard(throttled("dashboard", dashboardRate, p.showPage))).Name("admin.page")
	route.Post(base+"/api/pages/{page}/forms/{form}", p.guard(p.runPageForm)).Name("admin.page.form")
	route.Get(base+"/api/pages/{page}/forms/{form}/options/{field}", p.guard(searching(p.pageFieldOptions))).Name("admin.page.options")
	route.Get(base+"/api/activity", p.guard(throttled("activity", activityRate, p.activity))).Name("admin.activity")
	route.Get(base+"/api/r/{resource}/export", p.guard(throttled("export", exportRate, p.export))).Name("admin.export")
	route.Get(base+"/api/r/{resource}/counts", p.guard(p.counts)).Name("admin.counts")
	route.Post(base+"/api/r/{resource}/import", p.guard(throttled("import", importRate, p.importCSV))).Name("admin.import").Timeout(importTimeout)
	route.Get(base+"/api/r/{resource}/import/template", p.guard(p.importTemplate)).Name("admin.import.template")
	route.Get(base+"/api/r/{resource}/options/{field}", p.guard(searching(p.fieldOptions))).Name("admin.options")
	route.Get(base+"/api/tags/{resource}/{field}", p.guard(searching(p.tagSuggestions))).Name("admin.tags")
	if p.cfg.Dashboards {
		route.Get(base+"/api/dashboards", p.guard(p.dashboards)).Name("admin.dashboards")
		route.Post(base+"/api/dashboards", p.guard(p.storeDashboard)).Name("admin.dashboards.store")
		route.Get(base+"/api/dashboards/{dashboard}", p.guard(p.showDashboard)).Name("admin.dashboards.show")
		route.Patch(base+"/api/dashboards/{dashboard}", p.guard(p.updateDashboard)).Name("admin.dashboards.update")
		route.Delete(base+"/api/dashboards/{dashboard}", p.guard(p.destroyDashboard)).Name("admin.dashboards.destroy")
		route.Get(base+"/api/dashboards/{dashboard}/data", p.guard(throttled("dashboard", dashboardRate, p.dashboardData))).Name("admin.dashboards.data")
	}
	route.Post(base+"/api/r/{resource}/actions/{action}", p.guard(p.runAction)).Name("admin.action")
	route.Get(base+"/api/r/{resource}/actions/{action}/values/{id}", p.guard(p.actionValues)).Name("admin.action.values")
	route.Get(base+"/api/r/{resource}/{id}", p.guard(p.show)).Name("admin.show")
	route.Get(base+"/api/view/{resource}/{id}", p.guard(p.view)).Name("admin.view")
	route.Patch(base+"/api/r/{resource}/{id}", p.guard(p.updateRecord)).Name("admin.update")
	route.Delete(base+"/api/r/{resource}/{id}", p.guard(p.destroy)).Name("admin.destroy")

	p.pluginRouting(route, base)

	route.Get(base, p.guard(p.shell)).Name("admin.home")
	route.Get(base+"/{rest...}", p.guard(p.shell)).Name("admin.shell")
}

// shell serves a panel page, behind the guard.
func (p *Panel) shell(r *web.Request) *web.Response { return p.page(r, true) }

// page renders the shell. A panel page (withData) carries the menu and the
// user, encoded as the API encodes them: the browser starts on the page's
// own data at once instead of asking for them first. The sign-in and
// password pages carry nothing.
func (p *Panel) page(r *web.Request, withData bool) *web.Response {
	nonce, locale := nonceFor(r), interfaceLocale(r)
	boot := ""
	if withData {
		boot = `{"schema":` + string(lg.JSON(p.schemaFor(r)).Body) + `,"me":` + string(lg.JSON(p.meFor(r)).Body) + p.bootList(r) + `}`
	}
	// Signed in, and kept out for want of a code: the code step shows the
	// banner, whose button is the way back for who has no code to enter.
	banners := ""
	if need, err := p.needsCode(r); !withData && err == nil && need {
		if shown := p.bannersFor(r); len(shown) > 0 {
			banners = string(lg.JSON(shown).Body)
		}
	}
	return web.View("admin::shell", map[string]any{
		"Nonce":    nonce,
		"Boot":     boot,
		"Style":    p.assetURL("style.css"),
		"Script":   p.assetURL("app.js"),
		"Brand":    p.cfg.Brand,
		"Path":     p.prefix(),
		"BrandCSS": p.brandCSS(),
		"Scripts":  append(append([]string{}, p.cfg.Scripts...), p.pluginScriptURLs()...),
		"Favicon":  p.favicon(),
		"Logo":     p.cfg.Logo,
		"LogoDark": p.cfg.LogoDark,
		"Reset":    p.cfg.PasswordReset != nil,
		"Locale":   locale,
		"Idle":     int(p.cfg.IdleTimeout / time.Second),
		"Lang":     locale,
		"Dir":      htmlDir(locale),
		"Theme":    p.defaultTheme(),
		"Density":  p.defaultDensity(),
		"Themes":   p.themeStylesheets(),
		"Demo":     p.demoJSON(r),
		"Banners":  banners,
		"Version":  p.shownVersion(),
	}).WithHeader("Content-Security-Policy", p.contentSecurityPolicy(nonce)).
		// The page carries the menu, the user and a list's first rows: no
		// copy in the back/forward or a shared cache.
		WithHeader("Cache-Control", "no-store")
}

type schemaResponse struct {
	Brand     string           `json:"brand"`
	Path      string           `json:"path"`
	Resources []resourceSchema `json:"resources"`
	// Activity is whether the activity log is on.
	Activity bool `json:"activity,omitempty"`
	// Profile is whether users have a profile page.
	Profile bool `json:"profile,omitempty"`
	// Settings is whether this user may open the Settings page.
	Settings bool `json:"settings,omitempty"`
	// Notifications and SavedViews mirror the Config switches.
	Notifications bool `json:"notifications,omitempty"`
	SavedViews    bool `json:"saved_views,omitempty"`
	// Tenants are the tenants this user may switch between; Tenant is the
	// current one.
	Tenants     []Tenant `json:"tenants,omitempty"`
	Tenant      *Tenant  `json:"tenant,omitempty"`
	TenantLabel string   `json:"tenant_label,omitempty"`
	// TwoFactor is whether users may turn on sign-in codes.
	TwoFactor bool `json:"two_factor,omitempty"`
	// Roles is whether this user may edit the role matrix.
	Roles bool `json:"roles,omitempty"`
	// Pages are the app's own pages this user may open.
	Pages []def.Page `json:"pages"`
	// Banners are the plugins' lines above every page, for this request.
	Banners []Banner `json:"banners,omitempty"`
	// Locales are the content languages of Translatable fields.
	Locales []string `json:"locales,omitempty"`
	// Dashboards is whether users may build their own dashboards.
	Dashboards bool `json:"dashboards,omitempty"`
	// Themes are the looks on offer; Theme and Density the app's defaults.
	Themes  []themeSpec `json:"themes"`
	Theme   string      `json:"theme"`
	Density string      `json:"density"`
}

type resourceSchema struct {
	Slug        string `json:"slug"`
	Label       string `json:"label"`
	Singular    string `json:"singular,omitempty"`
	Icon        string `json:"icon,omitempty"`
	DefaultSort string `json:"default_sort,omitempty"`
	SoftDeletes bool   `json:"soft_deletes,omitempty"`
	Import      bool   `json:"import,omitempty"`
	Group       string `json:"group,omitempty"`
	// Unlisted is a resource its InMenu keeps out of this user's menu.
	Unlisted   bool         `json:"unlisted,omitempty"`
	Searchable bool         `json:"searchable"`
	Table      []def.Column `json:"table"`
	// Form is empty for a read-only resource.
	Form      []def.Field    `json:"form"`
	Filters   []def.Filter   `json:"filters"`
	Tabs      []tabSpec      `json:"tabs"`
	Actions   []actionSchema `json:"actions"`
	Detail    []def.Column   `json:"detail"`
	Relations []relationSpec `json:"relations"`
	// Can answers the resource's Can for "any record", so the frontend can
	// hide buttons; the server checks every request regardless.
	Can permissions `json:"can"`
}

type permissions struct {
	Create      bool `json:"create"`
	Update      bool `json:"update"`
	Delete      bool `json:"delete"`
	Restore     bool `json:"restore"`
	ForceDelete bool `json:"force_delete"`
	Export      bool `json:"export"`
	Import      bool `json:"import"`
	// Trash is whether the user may open the trash: see trashOpen.
	Trash bool `json:"trash"`
}

func (p *Panel) schema(r *web.Request) *web.Response {
	return lg.JSON(p.schemaFor(r))
}

func (p *Panel) schemaFor(r *web.Request) schemaResponse {
	out := schemaResponse{Brand: p.cfg.Brand, Path: p.cfg.Path, Resources: []resourceSchema{}, Activity: p.activityAccess(r) > ActivityNone, Profile: p.cfg.Profile != nil,
		Themes: p.themeSpecs(r), Theme: p.defaultTheme(), Density: p.defaultDensity(), Locales: p.cfg.ContentLocales, Dashboards: p.cfg.Dashboards}
	out.Notifications, out.SavedViews = p.cfg.Notifications, p.cfg.SavedViews
	out.Pages = p.pagesFor(r)
	out.Roles = p.cfg.Roles != nil && superOnly(r) == nil
	out.TwoFactor = p.cfg.TwoFactor != nil
	if s := tenantOf(r); s != nil {
		out.Tenants, out.Tenant, out.TenantLabel = s.all, &s.current, p.cfg.Tenancy.Label
		say(r, &out.TenantLabel)
	}
	out.Settings = len(p.cfg.Settings) > 0 && p.settingsAllowed(r) == nil
	for _, res := range p.visible(r) {
		meta, table := metaFor(r, res), tableFor(r, res)
		editable, removable := len(formOf(res)) > 0, deletes(res)
		label := meta.Label
		if label == "" {
			label = def.Humanize(meta.Slug)
		}
		say(r, &label, &meta.Singular, &meta.Group)
		out.Resources = append(out.Resources, resourceSchema{
			Slug:        meta.Slug,
			Label:       label,
			Singular:    meta.Singular,
			Icon:        meta.Icon,
			DefaultSort: meta.DefaultSort,
			Group:       meta.Group,
			Unlisted:    !inMenu(r, res),
			SoftDeletes: meta.SoftDeletes && removable,
			Import:      meta.Import && editable,
			Searchable:  len(searchColumns(table, meta)) > 0,
			Table:       sayAll(r, table, sayColumn),
			Form:        fieldSpecs(r, formFor(r, res)),
			Filters:     sayAll(r, filtersFor(r, res), sayFilter),
			Tabs:        sayAll(r, tabSpecs(tabsFor(r, res)), sayTab),
			Actions:     actionSpecsFor(r, res),
			Detail:      sayAll(r, detailFor(r, res), sayColumn),
			Relations:   sayAll(r, relationsFor(r, p, res), sayRelation),
			Can: permissions{
				Create:      editable && res.permits(r, res, OpCreate) == nil,
				Update:      editable && res.permits(r, res, OpUpdate) == nil,
				Delete:      removable && res.permits(r, res, OpDelete) == nil,
				Restore:     removable && res.permits(r, res, OpRestore) == nil,
				ForceDelete: removable && res.permits(r, res, OpForceDelete) == nil,
				Export:      res.permits(r, res, OpExport) == nil,
				Import:      editable && res.permits(r, res, OpImport) == nil && res.permits(r, res, OpCreate) == nil,
				Trash:       trashOpen(r, res),
			},
		})
		if out.Resources[len(out.Resources)-1].Filters == nil {
			out.Resources[len(out.Resources)-1].Filters = []def.Filter{}
		}
	}
	out.Banners = p.bannersFor(r)
	return out
}

// bannersFor are the plugins' banners for this request. Every page asks for
// them, so one that panics is left out: it would close the whole panel.
func (p *Panel) bannersFor(r *web.Request) []Banner {
	var out []Banner
	for _, show := range p.banners {
		var b *Banner
		if err := sheltered(func() error { b = show(r); return nil }); err != nil {
			slog.ErrorContext(r, "admin: a banner failed", append([]any{"error", err}, stackOf(err)...)...)
			continue
		}
		if b != nil {
			b.Post = sitePath(b.Post)
			out = append(out, *b)
		}
	}
	return out
}

// visible lists the resources the request's user may view, in menu order.
func (p *Panel) visible(r *web.Request) []Resource {
	var out []Resource
	for _, res := range p.cfg.Resources {
		if res.permits(r, res, OpView) == nil {
			out = append(out, res)
		}
	}
	return out
}

func (p *Panel) list(r *web.Request) *web.Response {
	res, ok := p.bySlug[r.PathValue("resource")]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	return p.listPage(r, res, r.URL.Query())
}

// listPage answers a list request for params: the API's, or the page
// address's when the shell embeds the first page.
func (p *Panel) listPage(r *web.Request, res Resource, params url.Values) *web.Response {
	q, resp := p.listQueryFrom(r, res, params)
	if resp != nil {
		return resp
	}

	table, meta := tableFor(r, res), metaFor(r, res)
	q.Also = conditionColumns(res)
	page, err := res.list(r, res, q, table, meta)
	if err != nil {
		return web.Fail(fmt.Errorf("admin: %w", err))
	}
	markUnavailable(r, res, page.Data, columnNames(table))
	if page.Summary, err = res.summarize(r, res, q, table, meta, page.matched); err != nil {
		return web.Fail(err)
	}
	if page.Labels, err = p.relationLabels(r, res, table, page.Data); err != nil {
		return web.Fail(err)
	}
	p.expandTranslations(res, table, page.Data)
	cleanRichColumns(table, page.Data)
	page.Labels = p.imageURLs(r, res, table, page.Data, page.Labels)
	return lg.JSON(page)
}

// listQueryOf reads a list request's page, sort, search, filters and
// parent; the export reads the same, so a download matches the screen.
func (p *Panel) listQueryOf(r *web.Request, res Resource) (listQuery, *web.Response) {
	return p.listQueryFrom(r, res, r.URL.Query())
}

func (p *Panel) listQueryFrom(r *web.Request, res Resource, params url.Values) (listQuery, *web.Response) {
	filters := filtersFor(r, res)
	var dateOnly map[string]bool
	if filtersByDate(params, filters) {
		var err error
		if dateOnly, err = lg.DateColumns(r, res.tableName(r)); err != nil {
			return listQuery{}, web.Fail(err)
		}
	}
	q := listQuery{
		Page:    atoi(params.Get("page"), 1),
		PerPage: min(max(atoi(params.Get("per_page"), defaultPerPage), 1), maxPerPage),
		Sort:    params.Get("sort"),
		Search:  params.Get("search"),
		Where:   conditions(params, filters, res.modelType(), viewerZone(r), dateOnly),
		Trashed: res.Meta().SoftDeletes && params.Get("trashed") == "1",
	}
	if q.Trashed && !trashOpen(r, res) {
		return q, web.Fail(auth.Deny(tell(r, "You may not open this.")))
	}
	if !q.Trashed {
		q.Where = append(q.Where, tabConditions(r, res, params.Get("tab"))...)
	}
	c, resp := p.parentCondition(r, res)
	if resp != nil {
		return q, resp
	}
	if c != nil {
		q.Where = append(q.Where, *c)
	}
	return q, nil
}

// show returns one record's form values, without password fields, plus the
// labels BelongsTo pickers show for the current values.
func (p *Panel) show(r *web.Request) *web.Response {
	res, fields, resp := p.formTarget(r)
	if resp != nil {
		return resp
	}
	// The form's values are for those who may edit: a viewer reads the
	// record through the detail page, which shows only its columns.
	if err := res.authorize(r, res, OpUpdate, r.PathValue("id")); err != nil {
		return failRecord(err)
	}

	var cols []string
	for _, f := range fields {
		if fieldDef(f).IsInput() && fieldDef(f).Type != "password" && fieldDef(f).Type != manyType && fieldDef(f).Type != mediaType {
			cols = append(cols, fieldDef(f).Name)
		}
	}
	// The version comes from the same read as the values. Read after them, it
	// could be that of a save made in between: the form would show the old
	// values under the new version, and write them back without a conflict.
	shown := slices.Contains(cols, updatedAt)
	if !shown && lg.HasColumn(res.modelType(), updatedAt) {
		cols = append(cols, updatedAt)
	}
	values, err := res.find(r, res, r.PathValue("id"), cols)
	if err != nil {
		return failRecord(err)
	}
	version := versionOf(values)
	if !shown {
		delete(values, updatedAt)
	}
	for _, f := range fields {
		if s := fieldDef(f); isSharedTags(s) {
			names, err := tagsFor(r, res.Meta().Slug, []string{r.PathValue("id")}, s.Shared)
			if err != nil {
				return web.Fail(err)
			}
			values[s.Name] = joinTags(names[r.PathValue("id")])
		}
		if fieldDef(f).Type == mediaType {
			all, err := p.mediaShown(r, res, []string{r.PathValue("id")}, fieldDef(f).Name)
			if err != nil {
				return web.Fail(err)
			}
			items := all[r.PathValue("id")]
			if items == nil {
				items = []MediaItem{}
			}
			values[fieldDef(f).Name] = items
		}
	}
	p.openValues(fields, values)

	// A BelongsToMany value is its linked ids; choices labels them.
	choices := map[string][]field.Option{}
	for _, f := range fields {
		spec := fieldDef(f)
		if spec.Type != manyType {
			continue
		}
		opts, err := p.visibleLinks(r, res, spec, r.PathValue("id"))
		if err != nil {
			return web.Fail(err)
		}
		ids := make([]any, len(opts))
		for i, o := range opts {
			ids[i] = o.Value
		}
		values[spec.Name], choices[spec.Name] = ids, opts
	}

	labels := map[string]string{}
	for _, f := range fields {
		spec := fieldDef(f)
		if spec.Type != "belongs_to" || values[spec.Name] == nil {
			continue
		}
		related, ok := p.bySlug[spec.Resource]
		if !ok {
			continue
		}
		opts, err := related.options(r, related, spec.Display, "", []string{fmt.Sprint(values[spec.Name])}, 1)
		if err != nil {
			return web.Fail(err)
		}
		if len(opts) == 1 {
			labels[spec.Name] = opts[0].Label
		}
	}

	return lg.JSON(map[string]any{"data": values, "labels": labels, "choices": choices, "urls": p.fileURLs(r, res, r.PathValue("id"), fields, values), "version": version})
}

func (p *Panel) store(r *web.Request) *web.Response {
	res, fields, resp := p.formTarget(r)
	if resp != nil {
		return resp
	}
	// A user who may not create here at all hears so before their input is
	// checked, not "this field is invalid"; Can then sees the new record.
	if err := res.permits(r, res, OpCreate); err != nil {
		return failRecord(err)
	}
	body, resp := readBody(r)
	if resp != nil {
		return resp
	}

	parent, resp := p.parentCondition(r, res)
	if resp != nil {
		return resp
	}

	values, errs, err := p.recordInput(r, res, fields, body, "")
	if err != nil {
		return web.Fail(err)
	}
	if len(errs) > 0 {
		return invalid(errs)
	}
	// New on a parent's page makes a record of that parent, also when the
	// form has no field for it, or one the user cannot change.
	if parent != nil && !chosen(fields, body, values, parent.Column) {
		values[parent.Column] = parent.Value
	}

	// Always in a transaction: outside one, Laravel for Go inserts a record
	// again when the connection drops, though the database may have kept it.
	var id any
	attached, err := p.saveForm(r, res, fields, "", values, true, func(tr *web.Request) (string, error) {
		var err error
		id, err = res.create(tr, res, values)
		return fmt.Sprint(id), err
	})
	if err != nil {
		if resp := brokeUnique(r, err, fields); resp != nil {
			return resp
		}
		if resp := p.tooLarge(r, err, res, fields, values); resp != nil {
			return resp
		}
		return failRecord(err, sentOf(fields, body)...)
	}
	logged := loggedValues(res.modelType(), fields, values)
	for name, c := range attached {
		logged[name] = c.To
	}
	p.logActivity(r, res, id, p.titleFor(r, res, fmt.Sprint(id)), activityCreated, logged)
	return lg.JSON(map[string]any{"id": id}).WithStatus(http.StatusCreated)
}

// chosen tells whether name's value is the one the request sent in the
// form, not a default or one the form does not take.
func chosen(fields []field.Field, body, values map[string]any, name string) bool {
	_, sent := body[name]
	_, taken := values[name]
	return sent && taken && slices.ContainsFunc(fields, func(f field.Field) bool {
		s := fieldDef(f)
		return s.IsInput() && s.Name == name && !s.ReadOnly
	})
}

// saveForm is what a create and an update share once the input is valid:
// the relation, media and tag values come out of values; then, in one
// transaction when any of them (or uploads, or force) needs it, write puts
// the record and returns its id, and its media, tags and links follow and
// its uploads are claimed. Files prepared for it are discarded if it fails.
// key is the record an update writes, "" for a create. It returns which
// media, tags and links the save changed, for the activity log.
func (p *Panel) saveForm(r *web.Request, res Resource, fields []field.Field, key string, values map[string]any, force bool, write func(tr *web.Request) (string, error)) (map[string]Change, error) {
	picked := takeMany(fields, values)
	media := takeMedia(fields, values)
	tags := takeTags(fields, values)
	names := attachedNames(picked, tags, media)
	var changes map[string]Change
	if err := prepareMedia(r, fields, media); err != nil {
		return nil, err
	}
	err := p.inTransaction(r, force || len(names) > 0 || hasUploads(res), func(tr *web.Request) error {
		if err := claimOnce(tr, res, fields, key, values, media); err != nil {
			return err
		}
		var before map[string]attachedValue
		var version string
		if key != "" && len(names) > 0 {
			var err error
			if version, err = res.lockedVersion(tr, res, key); err != nil {
				return err
			}
			if before, err = p.attached(tr, res, fields, key, names); err != nil {
				return err
			}
		}
		id, err := write(tr)
		if err != nil {
			return err
		}
		if err := p.syncMedia(tr, res, fields, id, media); err != nil {
			return err
		}
		if err := p.syncTags(tr, res, fields, id, tags); err != nil {
			return err
		}
		if err := p.syncMany(tr, res, fields, id, picked); err != nil {
			return err
		}
		if len(names) > 0 {
			after, err := p.attached(tr, res, fields, id, names)
			if err != nil {
				return err
			}
			if changes = attachedChanges(before, after); key != "" && len(changes) > 0 {
				if err := res.touch(tr, key, version); err != nil {
					return err
				}
			}
		}
		return claimUploads(tr, fields, values, media)
	})
	if err != nil {
		discardPrepared(r, fields, media)
		return nil, err
	}
	return changes, nil
}

func (p *Panel) updateRecord(r *web.Request) *web.Response {
	res, fields, resp := p.formTarget(r)
	if resp != nil {
		return resp
	}
	// May they edit this record at all? Asked before the input is checked,
	// so a refusal never shows which values would have passed.
	id, err := res.authorized(r, res, OpUpdate, r.PathValue("id"))
	if err != nil {
		return failRecord(err)
	}
	key := fmt.Sprint(id)
	before, err := res.find(r, res, key, inputNames(fields))
	if err != nil {
		return failRecord(err)
	}
	body, resp := readBody(r)
	if resp != nil {
		return resp
	}
	seen, _ := body["_version"].(string)
	if resp := p.checkVersion(r, res, key, body); resp != nil {
		return resp
	}
	changed := takeChanged(body)

	in := &formTaker{p: p, r: r, res: res, key: key, errs: fieldErrors{}, record: true, changed: changed}
	values, errs, err := p.takeForm(in, fields, body)
	if err != nil {
		return web.Fail(err)
	}
	if len(errs) > 0 {
		return invalid(errs)
	}
	keepChanged(values, changed)

	// The version is checked again with the row locked: an edit saved since
	// the check above is not overwritten.
	attached, err := p.saveForm(r, res, fields, key, values, seen != "", func(tr *web.Request) (string, error) {
		if seen != "" {
			current, err := res.lockedVersion(tr, res, key)
			if err != nil {
				return "", err
			}
			if current != "" && current != seen {
				return "", errStale
			}
		}
		return key, res.update(tr, res, key, values)
	})
	if errors.Is(err, errStale) {
		// Without a version the answer still says that there is a conflict.
		current, _ := p.version(r, res, key)
		return p.conflict(r, res, key, current)
	}
	if resp := brokeUnique(r, err, fields); resp != nil {
		return resp
	}
	if resp := p.tooLarge(r, err, res, fields, values); resp != nil {
		return resp
	}
	if err != nil {
		return failRecord(err, sentOf(fields, body)...)
	}
	changes := diff(res.modelType(), fields, before, values)
	maps.Copy(changes, attached)
	if len(changes) > 0 {
		p.logActivity(r, res, key, p.titleFor(r, res, key), activityUpdated, changes)
	}
	return lg.JSON(map[string]any{"id": key})
}

func (p *Panel) destroy(r *web.Request) *web.Response {
	res, ok := p.bySlug[r.PathValue("resource")]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	if !deletes(res) {
		return web.Abort(http.StatusMethodNotAllowed)
	}
	key := r.PathValue("id")
	title := p.titleFor(r, res, key)
	if err := p.deleting(r, res, key, !res.Meta().SoftDeletes, res.remove); err != nil {
		return failDelete(r, err)
	}
	p.logActivity(r, res, key, title, activityDeleted, nil)
	return web.NoContent()
}

// inputNames lists the columns a form writes, passwords left out.
func inputNames(fields []field.Field) []string {
	var out []string
	for _, f := range fields {
		if fieldDef(f).IsInput() && fieldDef(f).Type != "password" && fieldDef(f).Type != manyType && fieldDef(f).Type != mediaType {
			out = append(out, fieldDef(f).Name)
		}
	}
	return out
}

// fieldOptions searches the related resource of a BelongsTo form field or
// filter, for its picker.
func (p *Panel) fieldOptions(r *web.Request) *web.Response {
	res, ok := p.bySlug[r.PathValue("resource")]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	if err := res.permits(r, res, OpView); err != nil {
		return web.Fail(err)
	}

	name := r.PathValue("field")
	var target, display string
	for _, f := range formFor(r, res) {
		if s := fieldDef(f); s.Name == name && (s.Type == "belongs_to" || s.Type == manyType) {
			target, display = s.Resource, s.Display
		}
	}
	for _, a := range actionsFor(r, res) {
		for _, f := range visibleFields(r, readAction(a).Fields) {
			if s := fieldDef(f); s.Name == name && (s.Type == "belongs_to" || s.Type == manyType) && target == "" {
				target, display = s.Resource, s.Display
			}
		}
	}
	for _, f := range filtersFor(r, res) {
		if f.Name == name && f.Type == "belongs_to" && target == "" {
			target, display = f.Resource, f.Display
		}
	}
	if target == "" {
		return web.Abort(http.StatusNotFound)
	}
	return p.optionsOf(r, target, display)
}

// optionsOf answers a picker with the records of the resource target, as
// display labels them: those matching ?q=, or the ?ids= it already holds.
func (p *Panel) optionsOf(r *web.Request, target, display string) *web.Response {
	related, ok := p.bySlug[target]
	if !ok {
		return web.Fail(fmt.Errorf("admin: a picker names unknown resource %q", target))
	}

	var ids []string
	if raw := r.URL.Query().Get("ids"); raw != "" {
		ids = strings.Split(raw, ",")
	}
	opts, err := related.options(r, related, display, r.URL.Query().Get("q"), ids, 20)
	if err != nil {
		return web.Fail(err)
	}
	return lg.JSON(map[string]any{"data": opts})
}

// formTarget finds the request's resource and its form; resources without
// a Form are read-only, so their write endpoints answer 405.
func (p *Panel) formTarget(r *web.Request) (Resource, []field.Field, *web.Response) {
	res, ok := p.bySlug[r.PathValue("resource")]
	if !ok {
		return nil, nil, web.Abort(http.StatusNotFound)
	}
	if len(formOf(res)) == 0 {
		return nil, nil, web.Abort(http.StatusMethodNotAllowed)
	}
	return res, formFor(r, res), nil
}

// formOf is the resource's form. A day the model cannot leave empty is asked
// for, whether or not the field says Required.
func formOf(res Resource) []field.Field {
	fr, ok := res.(formResource)
	if !ok {
		return nil
	}
	form := fr.Form()
	for i, f := range form {
		if s := fieldDef(f); s.Type == "date" && !s.Rules.Required && lg.NeedsDay(res.modelType(), s.Name) {
			// The app may keep its fields in a variable.
			form = slices.Clone(form)
			form[i] = f.Required()
		}
	}
	return form
}

// fieldSpecs are the fields as the browser receives them, in ctx's language.
func fieldSpecs(ctx context.Context, fields []field.Field) []def.Field {
	out := make([]def.Field, len(fields))
	for i, f := range fields {
		out[i] = fieldDef(f)
		sayField(ctx, &out[i])
	}
	return out
}

const maxBody = 1 << 20

func readBody(r *web.Request) (map[string]any, *web.Response) {
	body := map[string]any{}
	if err := decodeObject(r.Body, maxBody, &body); err != nil {
		if errors.Is(err, errBodyTooLarge) {
			return nil, lg.JSON(map[string]string{"message": tell(r, "This is more than the panel takes in one save (1 MB). Shorten the text, or put large files in a file field.")}).WithStatus(http.StatusRequestEntityTooLarge)
		}
		return nil, lg.JSON(map[string]string{"message": "The request body must be a JSON object."}).WithStatus(http.StatusBadRequest)
	}
	return body, nil
}

var (
	errBodyTooLarge = errors.New("admin: the request body is too large")
	errNotAnObject  = errors.New("admin: the request body is not one JSON object")
)

// decodeObject reads exactly one JSON object of at most limit bytes into v:
// an empty body, null, another kind of value or anything after the object
// is refused, so a handler always gets the object it was sent.
func decodeObject(body io.Reader, limit int64, v any) error {
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return err
	}
	if int64(len(data)) > limit {
		return errBodyTooLarge
	}
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '{' {
		return errNotAnObject
	}
	// Unmarshal, unlike a Decoder's one Decode, refuses what follows the
	// first value.
	if err := json.Unmarshal(data, v); err != nil {
		return errors.Join(errNotAnObject, err)
	}
	return nil
}

func invalid(errs fieldErrors) *web.Response {
	return lg.JSON(map[string]any{"message": "The given data was invalid.", "errors": errs}).
		WithStatus(http.StatusUnprocessableEntity)
}

// brokeUnique answers a write that broke a unique index as the form's own
// error, never with the database's message (which quotes the SQL): on the
// field whose index it was, or above the form when the index covers several of
// its fields or none. Nil for any other error.
func brokeUnique(ctx context.Context, err error, fields []field.Field) *web.Response {
	if err == nil || !lg.IsUniqueViolation(err) {
		return nil
	}
	if name := takenField(err, fields); name != "" {
		errs := fieldErrors{}
		errs.add(name, "unique", nil)
		return invalid(errs)
	}
	return lg.JSON(map[string]any{"message": takenText(ctx)}).WithStatus(http.StatusUnprocessableEntity)
}

// takenField is the field whose unique index the write broke, "" when that is
// not one field of the form.
func takenField(err error, fields []field.Field) string {
	var names []string
	for _, f := range fields {
		if d := fieldDef(f); d.IsInput() {
			names = append(names, d.Name)
		}
	}
	return lg.TakenColumn(err, names)
}

func takenText(ctx context.Context) string {
	return tell(ctx, "A record with these values already exists.")
}

// refusedValue answers a write of the app's own, in an action or a page's
// form, that the database refused for one of its values: another record has
// it, or it is larger than its column. Nil for any other error.
func refusedValue(ctx context.Context, err error, fields []field.Field) *web.Response {
	if resp := brokeUnique(ctx, err, fields); resp != nil {
		return resp
	}
	if lg.IsTooLarge(err) {
		return refuseTooLarge(ctx)
	}
	return nil
}

// failDelete answers a delete that a foreign key stopped with a sentence,
// never with the database's message (which quotes the SQL).
func failDelete(ctx context.Context, err error) *web.Response {
	if lg.IsForeignKeyViolation(err) {
		return lg.JSON(map[string]any{"message": tell(ctx, "Other records still use this one, so it cannot be deleted. Delete or move those first.")}).
			WithStatus(http.StatusUnprocessableEntity)
	}
	return failRecord(err)
}

func specs(cols []column.Column) []def.Column {
	out := make([]def.Column, len(cols))
	for i, c := range cols {
		out[i] = columnDef(c)
	}
	return out
}

func atoi(s string, fallback int) int {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 {
		return fallback
	}
	return n
}

// version is what an edit form saw of the record: its updated_at, or "" for
// a model without one. Sent back as "_version", it lets a save notice that
// someone else changed the record in the meantime.
func (p *Panel) version(r *web.Request, res Resource, key string) (string, error) {
	if !lg.HasColumn(res.modelType(), updatedAt) {
		return "", nil
	}
	values, err := res.find(r, res, key, []string{updatedAt})
	return versionOf(values), err
}

const updatedAt = "updated_at"

// versionOf is a record's version: its updated_at, to the nanosecond.
func versionOf(values map[string]any) string {
	if t, ok := deref(values[updatedAt]).(time.Time); ok {
		return t.UTC().Format(time.RFC3339Nano)
	}
	return ""
}

// errStale stops an edit whose version changed between checkVersion and
// the write.
var errStale = errors.New("admin: the record changed during the edit")

// checkVersion answers 409 when an edit was made on an older version of
// the record than the stored one, naming who changed it last if the
// activity log knows. An edit without "_version" (an API client, or a user
// who chose to overwrite) is not checked.
func (p *Panel) checkVersion(r *web.Request, res Resource, key string, body map[string]any) *web.Response {
	seen, _ := body["_version"].(string)
	delete(body, "_version")
	if seen == "" {
		return nil
	}
	current, err := p.version(r, res, key)
	if err != nil {
		return failRecord(err)
	}
	if current == "" || current == seen {
		return nil
	}
	return p.conflict(r, res, key, current)
}

// takeChanged takes "_changed" out of a save's body: the names of the fields
// the user changed, of all that the form sends. The others are checked, as a
// rule may look at them, but not written: the app, or someone else, may have
// given them a new value since the form was opened. nil means that the
// request does not say, as an API client's: every field it sends is written.
func takeChanged(body map[string]any) map[string]bool {
	names, ok := body["_changed"].([]any)
	delete(body, "_changed")
	if !ok {
		return nil
	}
	changed := map[string]bool{}
	for _, name := range names {
		if s, ok := name.(string); ok {
			changed[s] = true
		}
	}
	return changed
}

// keepChanged leaves in values what takeChanged found changed.
func keepChanged(values map[string]any, changed map[string]bool) {
	if changed != nil {
		maps.DeleteFunc(values, func(name string, _ any) bool { return !changed[name] })
	}
}

// conflict is checkVersion's 409. It names who made the change to whoever may
// update the record, ActivityAccess or not: they have someone to talk to.
func (p *Panel) conflict(r *web.Request, res Resource, key, current string) *web.Response {
	out := map[string]any{"message": tell(r, "This record was changed after you opened it."), "version": current}
	if p.cfg.ActivityLog {
		rows, err := db.Table(activityTable).WhereEq("resource", res.Meta().Slug).WhereEq("record_id", key).
			OrderByDesc("id").Limit(1).Get[activityRow](r)
		if err == nil && len(rows) == 1 {
			out["changed_by"] = rows[0].UserName
			out["changed_at"] = rows[0].CreatedAt
		}
	}
	return lg.JSON(out).WithStatus(http.StatusConflict)
}

var listPath = regexp.MustCompile(`^/r/([^/]+)$`)

// bootList is, on a list page, the list's first answer for the page's own
// address, so the table draws with its rows at once: the same handler, the
// same checks and scope as the API. The browser uses it only when its own
// request would be the same (bootList's params); otherwise it asks.
func (p *Panel) bootList(r *web.Request) string {
	base := p.prefix()
	m := listPath.FindStringSubmatch(strings.TrimPrefix(r.URL.Path, base))
	if m == nil {
		return ""
	}
	res, ok := p.bySlug[m[1]]
	if !ok || res.permits(r, res, OpView) != nil {
		return ""
	}
	params := r.URL.Query()
	if filtersByDate(params, filtersFor(r, res)) {
		return "" // the days are the browser's, whose time zone is not known yet
	}
	if params.Get("page") == "" {
		params.Set("page", "1")
	}
	if params.Get("per_page") == "" {
		params.Set("per_page", strconv.Itoa(defaultPerPage))
	}
	if isSearch(params) && count(r, "search", searchRate) != nil {
		return "" // the browser asks for it itself, and is told to wait
	}
	resp := p.listPage(r, res, params)
	if resp.Status != 0 && resp.Status != http.StatusOK || resp.Body == nil {
		return ""
	}
	flat := map[string]string{}
	for k := range params {
		flat[k] = params.Get(k)
	}
	return `,"list":{"slug":` + string(lg.JSON(m[1]).Body) + `,"params":` + string(lg.JSON(flat).Body) + `,"data":` + string(resp.Body) + `}`
}

// demoJSON is Config.DemoAccounts for the sign-in page, or "".
func (p *Panel) demoJSON(ctx context.Context) string {
	if len(p.cfg.DemoAccounts) == 0 {
		return ""
	}
	b, err := json.Marshal(sayAll(ctx, p.cfg.DemoAccounts, sayAccount))
	if err != nil {
		return ""
	}
	return string(b)
}
