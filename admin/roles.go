package admin

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// Roles is a permission matrix the panel's own admins edit: for each role,
// which resources it may view, create, update, delete and run actions on.
// The app says which roles the signed-in user has; the panel stores the
// matrix in its admin_permissions table and checks it before every
// resource's own Can, so both must allow. Super, when set, is the role that
// may do everything and edit the matrix on the panel's Roles page.
//
//	c.Roles = &admin.Roles{
//		Of:    func(r *web.Request) []string { return []string{models.CurrentUser(r).Role} },
//		Super: "admin",
//		List: []admin.Role{
//			{Name: "editor", Label: "Editor", Grant: []string{"*:view", "*:create", "*:update"}},
//			{Name: "viewer", Label: "Viewer", Grant: []string{"*:view"}},
//		},
//	}
//
// Grant is each role's starting permissions, written once by the panel's
// migration as "resource:op" with * for every resource of the app or every
// op; from then on the matrix is edited on the Roles page. A plugin's lists,
// such as the app's log, are not in the *: name one ("logs:view") to grant
// it. A role added later starts with nothing.
//
// A user may hold several roles, such as front desk and billing: they may
// do what any of them allows, and everything if one is Super. The matrix
// only grants, so roles never contradict each other. A user with no role
// in List may do nothing.
type Roles struct {
	// Of lists the signed-in user's roles; none, or names not in List,
	// grant nothing.
	Of    func(r *web.Request) []string
	Super string
	// SuperLabel names the Super role on the Roles page; default Super.
	SuperLabel string
	List       []Role
}

// Role is one row group of the matrix.
type Role struct {
	Name  string
	Label string
	Grant []string
}

// RolesMigration names the permission table's migration.
const RolesMigration = "2026_12_06_000004_create_admin_permissions_table"

const permissionsTable = "admin_permissions"

// matrixOps are the matrix's columns, in order.
var matrixOps = []Op{OpView, OpCreate, OpUpdate, OpDelete, OpRestore, OpForceDelete, OpExport, OpImport, OpAction}

// opNames lists them for an error: "view, create, …, action".
func opNames() string {
	names := make([]string, len(matrixOps))
	for i, o := range matrixOps {
		names[i] = string(o)
	}
	return strings.Join(names, ", ")
}

type permissionRow struct {
	Role     string `db:"role"`
	Resource string `db:"resource"`
	Op       string `db:"op"`
}

func (p *Panel) createPermissionsTable(ctx context.Context) error {
	err := schema.Create(ctx, permissionsTable, func(table *schema.Blueprint) {
		table.String("role")
		table.String("resource")
		table.String("op")
		table.Primary("role", "resource", "op")
	})
	if err != nil {
		return err
	}
	var rows []db.Values
	for _, role := range p.cfg.Roles.List {
		for _, g := range p.expand(role.Grant) {
			rows = append(rows, db.Values{"role": role.Name, "resource": g[0], "op": g[1]})
		}
	}
	if len(rows) == 0 {
		return nil
	}
	return db.Table(permissionsTable).Insert(ctx, rows...)
}

// expand turns "resource:op" grants with * into pairs. The * is the app's own
// resources: what a plugin adds may hold what the app's people have no part
// in, such as its log, so a role gets it only by name.
func (p *Panel) expand(grants []string) [][2]string {
	var out [][2]string
	seen := map[[2]string]bool{}
	for _, g := range grants {
		res, op, _ := strings.Cut(g, ":")
		for _, r := range p.cfg.Resources {
			slug := r.Meta().Slug
			if res != slug && (res != "*" || p.ofPlugin(slug)) {
				continue
			}
			for _, o := range matrixOps {
				if op != "*" && op != string(o) {
					continue
				}
				pair := [2]string{slug, string(o)}
				if !seen[pair] {
					seen[pair] = true
					out = append(out, pair)
				}
			}
		}
	}
	return out
}

// checkRoles finds a broken matrix at startup.
func (p *Panel) checkRoles() error {
	rs := p.cfg.Roles
	if rs == nil {
		return nil
	}
	if rs.Of == nil {
		return fmt.Errorf("admin: Roles needs Of, the signed-in user's role")
	}
	names := map[string]bool{}
	for _, role := range rs.List {
		if role.Name == "" || names[role.Name] || role.Name == rs.Super {
			return fmt.Errorf("admin: role %q is empty, repeated or the Super role", role.Name)
		}
		names[role.Name] = true
		for _, g := range role.Grant {
			res, op, ok := strings.Cut(g, ":")
			if !ok || (res != "*" && p.bySlug[res] == nil) || (op != "*" && !slices.Contains(matrixOps, Op(op))) {
				return fmt.Errorf("admin: role %q grants %q; use resource:op with a resource slug or *, and %s or *", role.Name, g, opNames())
			}
		}
	}
	return nil
}

// grants is what the signed-in user's roles may do together, read once per
// request.
type grants struct {
	super bool
	set   map[[2]string]bool
	// resources are the matrix's rows; the panel's own forms (profile,
	// settings, a page's form) are not resources and are not in it.
	resources map[string]bool
}

type grantsKey struct{}

// withGrants reads the user's permissions into the request, for can.
func (p *Panel) withGrants(r *web.Request) (*web.Request, error) {
	var known []string
	g := &grants{set: map[[2]string]bool{}, resources: map[string]bool{}}
	for _, role := range p.cfg.Roles.Of(r) {
		switch {
		case role != "" && role == p.cfg.Roles.Super:
			g.super = true
		case p.knownRole(role) && !slices.Contains(known, role):
			known = append(known, role)
		}
	}
	for slug := range p.bySlug {
		g.resources[slug] = true
	}
	// Together they may do what any of them may: the matrix only grants.
	if !g.super && len(known) > 0 {
		rows, err := db.Table(permissionsTable).WhereIn("role", known).Get[permissionRow](r)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			g.set[[2]string{row.Resource, row.Op}] = true
		}
	}
	return r.WithContext(context.WithValue(r.Context(), grantsKey{}, g)), nil
}

func (p *Panel) knownRole(name string) bool {
	return slices.ContainsFunc(p.cfg.Roles.List, func(r Role) bool { return r.Name == name })
}

// matrixAllows is the matrix's answer for op on a resource; with no matrix
// (Roles unset, or a request that did not pass the guard) it allows. A
// slug the matrix has no row for is refused: anything that is not one of
// the panel's resources must say it is one of its own forms (panelForm)
// rather than slip past the matrix.
func matrixAllows(ctx context.Context, slug string, op Op) error {
	g, ok := ctx.Value(grantsKey{}).(*grants)
	if !ok || g.super || (g.resources[slug] && g.set[[2]string{slug, string(op)}]) {
		return nil
	}
	return auth.Deny(tell(ctx, "Your role may not do this."))
}

// CanView is a VisibleTo for a dashboard widget made from a resource's
// rows: it shows the widget to users who may view that resource, as its
// list asks: the role matrix, when Roles is set, and the resource's own
// Can(OpView) with no record. A slug the panel does not have shows it to
// no one.
//
//	widget.TableCount("Orders", "orders").VisibleTo(admin.CanView("orders"))
func CanView(slug string) func(r *web.Request) bool {
	return func(r *web.Request) bool {
		p, ok := r.Context().Value(panelKey{}).(*Panel)
		if !ok {
			return false
		}
		res, ok := p.bySlug[slug]
		return ok && res.permits(r, res, OpView) == nil
	}
}

// panelKey holds the panel serving the request, for helpers such as
// CanView that are written before the panel exists.
type panelKey struct{}

// limitedRole reports whether roles are on and the user's role is not the
// super one.
func limitedRole(ctx context.Context) bool {
	g, ok := ctx.Value(grantsKey{}).(*grants)
	return ok && !g.super
}

// Super allows the super role when roles are on, and everyone the panel
// lets in when they are off: the rule the panel applies to a page without
// Can, for a plugin's page or endpoint that should keep it.
//
//	page.New("backups", "Backups").Can(admin.Super)
//
// It knows the user from the panel's own check, so it refuses everyone on a
// route that is not the panel's, such as one a plugin adds to the app.
func Super(r *web.Request) error {
	if _, in := r.Context().Value(panelKey{}).(*Panel); in && !limitedRole(r) {
		return nil
	}
	return auth.Deny(tell(r, "Only the super role may open this."))
}

// IsSuper reports whether roles are on and the user has the super one, for
// a plugin that shows such a user more, such as everyone's records where
// others see their own. Unlike Super it is false when roles are off: the
// panel cannot tell its users apart then.
func IsSuper(r *web.Request) bool {
	g, ok := r.Context().Value(grantsKey{}).(*grants)
	return ok && g.super
}

func superOnly(r *web.Request) error {
	if IsSuper(r) {
		return nil
	}
	return auth.Deny(tell(r, "Only the super role edits roles."))
}

type matrixRole struct {
	Name   string              `json:"name"`
	Label  string              `json:"label"`
	Grants map[string][]string `json:"grants"`
}

type matrixResource struct {
	Slug  string `json:"slug"`
	Label string `json:"label"`
	Group string `json:"group,omitempty"`
}

// roles answers GET {path}/api/roles: the matrix's rows, columns and ticks.
func (p *Panel) roles(r *web.Request) *web.Response {
	if p.cfg.Roles == nil {
		return web.Abort(http.StatusNotFound)
	}
	if err := superOnly(r); err != nil {
		return web.Fail(err)
	}
	rows, err := db.Table(permissionsTable).Get[permissionRow](r)
	if err != nil {
		return web.Fail(err)
	}
	out := make([]matrixRole, 0, len(p.cfg.Roles.List))
	for _, role := range p.cfg.Roles.List {
		m := matrixRole{Name: role.Name, Label: cmp.Or(role.Label, role.Name), Grants: map[string][]string{}}
		say(r, &m.Label)
		for _, row := range rows {
			if row.Role == role.Name && p.bySlug[row.Resource] != nil {
				m.Grants[row.Resource] = append(m.Grants[row.Resource], row.Op)
			}
		}
		out = append(out, m)
	}
	resources := make([]matrixResource, 0, len(p.cfg.Resources))
	for _, res := range p.cfg.Resources {
		meta := res.Meta()
		about := matrixResource{Slug: meta.Slug, Label: cmp.Or(meta.Label, meta.Slug), Group: meta.Group}
		say(r, &about.Label, &about.Group)
		resources = append(resources, about)
	}
	ops := make([]string, len(matrixOps))
	for i, o := range matrixOps {
		ops[i] = string(o)
	}
	super := cmp.Or(p.cfg.Roles.SuperLabel, p.cfg.Roles.Super)
	say(r, &super)
	return lg.JSON(map[string]any{"roles": out, "resources": resources, "ops": ops, "super": super})
}

// updateRoles answers PUT {path}/api/roles with {"role": {"resource":
// ["view", ...]}}: each role sent has its rows replaced, in one
// transaction. Unknown roles, resources and ops are refused. "_seen" holds,
// in the same shape, what the page showed of those roles: when one has other
// grants by now the answer is 409, as writing it would take back what someone
// else did meanwhile, a right taken away included. A request without it, a
// program's, is not checked.
func (p *Panel) updateRoles(r *web.Request) *web.Response {
	if p.cfg.Roles == nil {
		return web.Abort(http.StatusNotFound)
	}
	if err := superOnly(r); err != nil {
		return web.Fail(err)
	}
	body, bad := readBody(r)
	if bad != nil {
		return bad
	}
	said, checked := body["_seen"]
	seen, _ := said.(map[string]any)
	delete(body, "_seen")
	var rows []db.Values
	var roles []string
	for name, raw := range body {
		byRes, ok := raw.(map[string]any)
		if !p.knownRole(name) || !ok {
			return lg.JSON(map[string]string{"message": fmt.Sprintf("Unknown role %q.", name)}).WithStatus(http.StatusUnprocessableEntity)
		}
		roles = append(roles, name)
		for slug, rawOps := range byRes {
			ops, ok := rawOps.([]any)
			if p.bySlug[slug] == nil || !ok {
				return lg.JSON(map[string]string{"message": fmt.Sprintf("Unknown resource %q.", slug)}).WithStatus(http.StatusUnprocessableEntity)
			}
			for _, o := range ops {
				op, _ := o.(string)
				if !slices.Contains(matrixOps, Op(op)) {
					return lg.JSON(map[string]string{"message": fmt.Sprintf("Unknown operation %v.", o)}).WithStatus(http.StatusUnprocessableEntity)
				}
				rows = append(rows, db.Values{"role": name, "resource": slug, "op": op})
			}
		}
	}
	// Two saves of one role at the same moment: MySQL may end one of them as a
	// deadlock. Made again, it finds the other's grants and is told of them.
	err := db.TransactionWithAttempts(r, 3, func(ctx context.Context) error {
		if checked {
			stored, err := db.Table(permissionsTable).WhereIn("role", roles).LockForUpdate().Get[permissionRow](ctx)
			if err != nil {
				return err
			}
			for _, name := range roles {
				if !p.sameGrants(name, stored, seen[name]) {
					return errStale
				}
			}
		}
		if len(roles) > 0 {
			if _, err := db.Table(permissionsTable).WhereIn("role", roles).Delete(ctx); err != nil {
				return err
			}
		}
		if len(rows) == 0 {
			return nil
		}
		return db.Table(permissionsTable).Insert(ctx, rows...)
	})
	if errors.Is(err, errStale) {
		return lg.JSON(map[string]string{"message": tell(r, "Someone changed the roles after you opened this page. It now shows their version: make your change again.")}).WithStatus(http.StatusConflict)
	}
	if err != nil {
		return web.Fail(err)
	}
	// Listeners hear of it, log or not.
	p.logActivity(r, formOnly[settingsModel]{slug: rolesEntries}, "", "", "roles", map[string]any{"roles": roles})
	return lg.JSON(map[string]bool{"saved": true})
}

// sameGrants reports whether the role's stored grants are those a page was
// shown, which leaves out those of a resource the panel no longer has.
func (p *Panel) sameGrants(role string, stored []permissionRow, seen any) bool {
	var now, then []string
	for _, row := range stored {
		if row.Role == role && p.bySlug[row.Resource] != nil {
			now = append(now, row.Resource+":"+row.Op)
		}
	}
	shown, _ := seen.(map[string]any)
	for slug, raw := range shown {
		ops, _ := raw.([]any)
		for _, op := range ops {
			then = append(then, fmt.Sprintf("%s:%v", slug, op))
		}
	}
	slices.Sort(now)
	slices.Sort(then)
	return slices.Equal(now, then)
}
