// Package impersonate lets support staff sign in as one of the app's
// users, from the panel, to see what that user sees, and go back to their
// own account with one click.
//
//	imp := impersonate.New[models.User]()
//	c.Plugins = []admin.Plugin{imp}
//
// and, on the app's users resource, the row action that starts it:
//
//	func (Users) Actions() []action.Action { return []action.Action{imp.Action()} }
//
// Every start and return is logged at warning level, with both users'
// IDs. While it lasts the panel shows a banner with "Back to my account";
// the app's own pages can show one too, with Active and StopPath.
package impersonate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	"reflect"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/lang"
	"go.laravel.com/middleware"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
)

// Name is the plugin's name.
const Name = "impersonate"

// StopPath is where a POST ends an impersonation and signs the user who
// started it back in. It is an app route, outside the panel, so it works
// for a user the panel does not let in. It checks CSRF itself, as the panel
// does, whatever the app's web group holds.
const StopPath = "/impersonate/stop"

// sessionKey holds the ID of the user who started the impersonation.
const sessionKey = "impersonate.by"

// proofKey holds a digest of that user's password hash, so a new password
// ends the impersonation as it ends their other sessions.
const proofKey = "impersonate.proof"

// nameKey holds that user's name, for the activity log.
const nameKey = "impersonate.name"

// Plugin is the impersonation. Build it with New, for the app's user type.
type Plugin[U auth.Authenticatable] struct {
	allow func(r *web.Request, target *U) error
	while func(r *web.Request, by *U) error
	then  string
	label func(*U) string
	path  string
}

// New returns the impersonation for users of type U. By default only the
// super role may start one, and nobody when roles are off, until Allow says
// who; the impersonated user lands on the app's home page, and is named by
// their Name or Email field.
func New[U auth.Authenticatable]() *Plugin[U] {
	return &Plugin[U]{
		allow: super[U],
		then:  "/",
		label: defaultLabel[U],
		path:  "/admin",
	}
}

// super is the rule without Allow. With roles off the panel cannot tell its
// users apart, and whoever may act as anybody may do everything.
func super[U auth.Authenticatable](r *web.Request, _ *U) error {
	if err := admin.Super(r); err != nil {
		return err
	}
	if !admin.IsSuper(r) {
		return auth.Deny(lang.Get(r, "Nobody may sign in as another user yet. The app has to say who, with impersonate.New().Allow(...)."))
	}
	return nil
}

// Allow decides who may sign in as whom, on top of the panel's rules. An app
// without roles needs it, for nobody may until then. Use it to keep your
// admins from being impersonated:
//
//	imp.Allow(func(r *web.Request, target *models.User) error {
//		return auth.Allow(models.CurrentUser(r).IsAdmin && !target.IsAdmin)
//	})
func (p *Plugin[U]) Allow(allow func(r *web.Request, target *U) error) *Plugin[U] {
	p.allow = allow
	return p
}

// While is asked on every request for as long as the impersonation lasts,
// with the user who started it; an error ends it and signs the browser out.
// Without it an admin who loses their rights stays signed in as the other
// user until the session ends:
//
//	imp.While(func(_ *web.Request, by *models.User) error { return auth.Allow(by.IsAdmin) })
//
// r has no signed-in user yet, so decide from by alone.
func (p *Plugin[U]) While(while func(r *web.Request, by *U) error) *Plugin[U] {
	p.while = while
	return p
}

// Then sets where the impersonated user lands, a path on this site: "/"
// unless set, or the panel's path for users who may use it.
func (p *Plugin[U]) Then(path string) *Plugin[U] {
	p.then = path
	return p
}

// Label sets how a user is named in the banner.
func (p *Plugin[U]) Label(label func(*U) string) *Plugin[U] {
	p.label = label
	return p
}

// Name is "impersonate".
func (*Plugin[U]) Name() string { return Name }

// Register adds the banner and the return route.
func (p *Plugin[U]) Register(r *admin.Registry) error {
	if err := translate(r); err != nil {
		return err
	}
	// "" or "/" for a panel at the root of its site.
	p.path = "/" + strings.TrimPrefix(r.Path(), "/")
	r.Banner(p.banner)
	if app := r.App(); app != nil {
		// A package's middleware comes before the app's own, so this runs
		// before auth.Session loads the user: what it ends is a guest's
		// request from there on.
		app.Middleware(func(m *laravel.Middleware) { m.Web.Append(watch[U]{p}) })
		app.Listeners(laravel.ListenAtDispatch(signedInOver[U]))
		app.Web(func(route *routing.Router, _ *config.Config) {
			route.Post(StopPath, p.stop).Name("impersonate.stop")
		})
	}
	return nil
}

// Active reports whether r's user is being impersonated, for the app's
// own layout:
//
//	{{if impersonating}}<form method="post" action="/impersonate/stop">{{csrfField}}<button>Back to my account</button></form>{{end}}
func Active(r *web.Request) bool {
	if !r.HasSession() {
		return false
	}
	by, ok := r.Session().Value[string](sessionKey)
	return ok && by != ""
}

type switchKey struct{}

// switching marks r's context for Switching, around the sign-ins the plugin
// makes itself.
func switching(r *web.Request) *web.Request {
	return r.WithContext(context.WithValue(r.Context(), switchKey{}, true))
}

// Switching reports whether ctx is that of an impersonation starting or
// ending. Laravel for Go dispatches auth.LoggedIn and auth.UserAuthenticated
// for both, though nobody signed in, so a listener that mails "new sign-in"
// or keeps a last-login time returns early on it:
//
//	laravel.Listen(func(ctx context.Context, e auth.LoggedIn[models.User]) error {
//		if impersonate.Switching(ctx) {
//			return nil
//		}
//		...
//	})
//
// It is for listeners that run in the request; a queued one has a context of
// its own.
func Switching(ctx context.Context) bool {
	on, _ := ctx.Value(switchKey{}).(bool)
	return on
}

// Action is the row action to add to the app's users resource: "Sign in
// as", one user at a time.
func (p *Plugin[U]) Action() action.Action {
	return action.Row("impersonate", "Sign in as").
		Confirm("Sign in as this user? You will see the app as they do, until you go back to your own account.").
		Handle(p.start)
}

func (p *Plugin[U]) start(r *web.Request, in action.Input) (action.Result, error) {
	if Active(r) {
		return action.Result{}, auth.Deny(lang.Get(r, "You are signed in as someone else already: go back to your own account first."))
	}
	if len(in.IDs) != 1 {
		return action.Result{}, auth.Deny(lang.Get(r, "Sign in as one user at a time."))
	}
	by := auth.User[U](r)
	if by == nil {
		return action.Result{}, auth.Deny(lang.Get(r, "Sign in first."))
	}
	target, err := model.Query[U]().WhereEq("id", in.IDs[0]).First(r)
	if err != nil {
		return action.Result{}, err
	}
	if target.AuthIdentifier() == (*by).AuthIdentifier() {
		return action.Result{}, auth.Deny(lang.Get(r, "That is you."))
	}
	if err := p.allow(r, &target); err != nil {
		return action.Result{}, err
	}
	if err := auth.Login(switching(r), &target, false); err != nil {
		return action.Result{}, err
	}
	r.Session().Put(sessionKey, (*by).AuthIdentifier())
	r.Session().Put(proofKey, proof(by))
	r.Session().Put(nameKey, p.label(by))
	// The user who started it showed their own code to reach the panel.
	admin.PassedTwoFactor(r)
	slog.WarnContext(r, "impersonation started", "by", (*by).AuthIdentifier(), "as", target.AuthIdentifier())
	return action.Redirect(p.then), nil
}

// proof is a digest of u's password hash. The session keeps it rather than
// the hash.
func proof[U auth.Authenticatable](u *U) string {
	sum := sha256.Sum256([]byte((*u).AuthPassword()))
	return hex.EncodeToString(sum[:])
}

// starter is the user who started the session's impersonation, or nil when
// it may not go on: the account is gone or in the trash, its password is
// another, or While refuses. why says which, for the log.
func (p *Plugin[U]) starter(r *web.Request) (by *U, why string, err error) {
	id, _ := r.Session().Value[string](sessionKey)
	found, err := model.Query[U]().WhereEq("id", id).First(r)
	if db.IsNotFound(err) {
		return nil, "the account is gone", nil
	} else if err != nil {
		return nil, "", err
	}
	if inTrash(&found) {
		return nil, "the account is in the trash", nil
	}
	if kept, _ := r.Session().Value[string](proofKey); kept != proof(&found) {
		return nil, "the password changed", nil
	}
	if p.while != nil {
		if err := p.while(r, &found); err != nil {
			return nil, err.Error(), nil
		}
	}
	return &found, "", nil
}

// inTrash reports whether u, a pointer to a model, has a deleted_at that is
// set: where a users resource with SoftDeletes puts a deleted account. The
// panel turns such a user away, but while the impersonation lasts it is
// asked about the other one.
func inTrash(u any) bool {
	v := reflect.ValueOf(u).Elem()
	if v.Kind() != reflect.Struct {
		return false
	}
	for _, f := range reflect.VisibleFields(v.Type()) {
		column, _, _ := strings.Cut(f.Tag.Get("db"), ",")
		if column == "deleted_at" || column == "" && f.Name == "DeletedAt" {
			at, err := v.FieldByIndexErr(f.Index)
			return err == nil && !at.IsZero()
		}
	}
	return false
}

// watch ends an impersonation that may not go on, on any page of the app:
// the browser is signed out, as the starter's other sessions are.
type watch[U auth.Authenticatable] struct{ p *Plugin[U] }

// signedInOver forgets the impersonation when somebody signs in while it
// lasts, on the panel's page or the app's: the way back to the account
// behind it is not theirs.
func signedInOver[U auth.Authenticatable](ctx context.Context, _ auth.LoggedIn[U]) error {
	r, ok := ctx.Value(requestKey{}).(*web.Request)
	if ok && !Switching(ctx) {
		id, _ := r.Session().Value[string](sessionKey)
		r.Session().Forget(sessionKey, proofKey, nameKey)
		slog.WarnContext(ctx, "impersonation ended by a sign-in", "by", id)
	}
	return nil
}

// requestKey holds an impersonating browser's request, for signedInOver:
// an event's context has no session of its own.
type requestKey struct{}

// Handle costs a request nothing unless it is impersonating, and then one
// query.
func (w watch[U]) Handle(r *web.Request, next web.Next) *web.Response {
	if !Active(r) {
		return next(r)
	}
	by, why, err := w.p.starter(r)
	if err != nil {
		return web.Fail(err)
	}
	if by == nil {
		id, _ := r.Session().Value[string](sessionKey)
		r.Session().Invalidate()
		slog.WarnContext(r, "impersonation cut short", "by", id, "reason", why)
	}
	return next(r.WithContext(context.WithValue(r.Context(), requestKey{}, r)))
}

// Behind names the user who started the impersonation, for the panel's
// activity log: what they change as someone else is logged as theirs.
func (p *Plugin[U]) Behind(r *web.Request) string {
	if !Active(r) {
		return ""
	}
	if name, ok := r.Session().Value[string](nameKey); ok && name != "" {
		return name
	}
	id, _ := r.Session().Value[string](sessionKey)
	return "#" + id
}

// stop signs back in the user who started the impersonation.
func (p *Plugin[U]) stop(r *web.Request) *web.Response {
	if !Active(r) {
		return p.answer(r, "/")
	}
	return middleware.ValidateCSRFToken{}.Handle(r, p.goBack)
}

func (p *Plugin[U]) goBack(r *web.Request) *web.Response {
	as := auth.ID(r)
	by, why, err := p.starter(r)
	if err != nil {
		return web.Fail(err)
	}
	if by == nil {
		// watch caught it already, unless the app took that out.
		r.Session().Invalidate()
		slog.WarnContext(r, "impersonation cut short", "as", as, "reason", why)
		return p.answer(r, "/")
	}
	if err := auth.Login(switching(r), by, false); err != nil {
		return web.Fail(err)
	}
	r.Session().Forget(sessionKey, proofKey, nameKey)
	admin.PassedTwoFactor(r)
	slog.WarnContext(r, "impersonation ended", "by", (*by).AuthIdentifier(), "as", as)
	return p.answer(r, p.path)
}

// answer sends a fetch the redirect as JSON, as the panel's banner reads
// it, and a form post a redirect.
func (p *Plugin[U]) answer(r *web.Request, to string) *web.Response {
	if r.WantsJSON() {
		return web.JSON(map[string]string{"redirect": to})
	}
	return web.Redirect(to).WithStatus(http.StatusSeeOther)
}

func (p *Plugin[U]) banner(r *web.Request) *admin.Banner {
	if !Active(r) {
		return nil
	}
	user := auth.User[U](r)
	name := "another user"
	if user != nil {
		name = p.label(user)
	}
	return &admin.Banner{Text: lang.Get(r, "You are signed in as :name.", "name", name), Button: lang.Get(r, "Back to my account"), Post: StopPath}
}

// defaultLabel names a user by a Name or Email field, else by their ID.
func defaultLabel[U auth.Authenticatable](u *U) string {
	v := reflect.ValueOf(u).Elem()
	if v.Kind() == reflect.Struct {
		for _, f := range []string{"Name", "Email"} {
			if fv := v.FieldByName(f); fv.IsValid() && fv.Kind() == reflect.String && fv.String() != "" {
				return fv.String()
			}
		}
	}
	return "user " + (*u).AuthIdentifier()
}
