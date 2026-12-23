package admin_test

import (
	"fmt"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/page"
)

// Keyed is a resource whose actions make a key.
type Keyed struct{ Companies }

func (Keyed) Actions() []action.Action {
	key := func(*web.Request, action.Input) (action.Result, error) {
		return action.Result{Message: "The key", Reveal: "tgk_once", Note: "For the till"}, nil
	}
	return []action.Action{
		action.Header("new_key", "New key").Form(field.Text("name")).Handle(key),
		action.Row("rekey", "New key").Handle(key),
		action.Row("quiet", "Quiet").Handle(func(*web.Request, action.Input) (action.Result, error) { return action.Message("Done"), nil }),
	}
}

// What an action or a page's form reveals reaches the user who ran it, and
// is not in the activity log for others to read.
func TestARevealedValueIsShownAndNotKept(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.ActivityLog = true
		c.Resources = []admin.Resource{Keyed{}, Categories{}}
		c.Pages = []page.Page{page.New("keys", "Keys").Blocks(page.Form("make", "Make", func(*web.Request, action.Input) (action.Result, error) {
			return action.Result{Reveal: "tgk_page"}, nil
		}))}
	})
	id := seed(t, client, 1)[0]
	signIn(t, client, "admin@example.com")

	client.PostJSON("/admin/api/r/companies/actions/new_key", map[string]any{"values": map[string]any{"name": "laptop"}}).AssertOK().
		AssertJSONPath("reveal", "tgk_once").AssertJSONPath("message", "The key").AssertJSONPath("note", "For the till").AssertHeader("Cache-Control", "no-store")
	client.PostJSON("/admin/api/r/companies/actions/rekey", map[string]any{"ids": []any{id}}).AssertOK().AssertJSONPath("reveal", "tgk_once")
	client.PostJSON("/admin/api/pages/keys/forms/make", map[string]any{}).AssertOK().AssertJSONPath("reveal", "tgk_page")
	client.PostJSON("/admin/api/r/companies/actions/quiet", map[string]any{"ids": []any{id}}).AssertOK().AssertJSONMissingPath("reveal")

	log := client.GetJSON("/admin/api/activity").AssertOK().Body
	if !strings.Contains(log, "new_key") || strings.Contains(log, "tgk_") {
		t.Errorf("the activity log = %s, want the actions without what they revealed", log)
	}
}

// standin is a plugin under which "admin" works as someone else, and which
// answers who the panel says is behind the request.
type standin struct{ blogPlugin }

func (standin) Behind(r *web.Request) string {
	if r.Header.Get("X-Behind") != "" && auth.ID(r) != "" {
		return r.Header.Get("X-Behind")
	}
	return ""
}

func TestBehindNamesTheOneAtTheKeyboard(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.Plugins = []admin.Plugin{standin{blogPlugin{"standin", "standin_name"}}}
		c.Pages = []page.Page{page.New("who", "Who").Blocks(page.MarkdownFunc(func(r *web.Request) (string, error) { return "behind: " + admin.Behind(r) + ".", nil }))}
	})
	signIn(t, client, "admin@example.com")
	client.GetJSON("/admin/api/pages/who").AssertOK().AssertSee("behind: .")
	client.WithHeader("X-Behind", "Ada").GetJSON("/admin/api/pages/who").AssertOK().AssertSee("behind: Ada.")
}

// Without roles Super lets everyone in, and IsSuper takes nobody for it.
func TestIsSuperNeedsRoles(t *testing.T) {
	who := func(c *admin.Config) {
		c.Pages = []page.Page{page.New("who", "Who").Can(func(*web.Request) error { return nil }).Blocks(page.MarkdownFunc(func(r *web.Request) (string, error) {
			return fmt.Sprintf("super: %v.", admin.IsSuper(r)), nil
		}))}
	}
	for want, configure := range map[string][]func(*admin.Config){"super: true.": {withRoles, who}, "super: false.": {who}} {
		t.Run(want, func(t *testing.T) {
			client := newAuthApp(t, configure...)
			signIn(t, client, "admin@example.com")
			client.GetJSON("/admin/api/pages/who").AssertOK().AssertSee(want)
		})
	}
}

// guarded asks for the user's password in an action's form.
type guarded struct {
	Companies
	got *[]action.Values
}

func (g guarded) Actions() []action.Action {
	return []action.Action{action.Header("pay", "Pay out").Form(
		field.Text("to").Required(),
		field.CurrentPassword("password").Label("Your password"),
	).Handle(func(_ *web.Request, in action.Input) (action.Result, error) {
		*g.got = append(*g.got, in.Values)
		return action.Message("Paid"), nil
	})}
}

// The panel asks for the user's own password before the handler runs, and
// gives it to nobody: not to the handler, not to the log.
func TestCurrentPasswordIsCheckedAndNotPassedOn(t *testing.T) {
	var got []action.Values
	client := newAuthApp(t, func(c *admin.Config) {
		c.ActivityLog = true
		c.Resources = []admin.Resource{guarded{got: &got}, Categories{}}
		c.Pages = []page.Page{page.New("pay", "Pay").Blocks(page.Form("out", "Pay out", func(*web.Request, action.Input) (action.Result, error) {
			return action.Message("Paid"), nil
		}).With(field.CurrentPassword("password")))}
	}).Freeze()
	signIn(t, client, "admin@example.com")
	const pay, onPage = "/admin/api/r/companies/actions/pay", "/admin/api/pages/pay/forms/out"
	with := func(password any) map[string]any {
		return map[string]any{"values": map[string]any{"to": "Ada", "password": password}}
	}

	for _, blank := range []any{"", nil, 5, []string{"password"}} {
		client.PostJSON(pay, with(blank)).AssertUnprocessable().AssertJSONPath("errors.password.0.rule", "required")
	}
	client.PostJSON(pay, map[string]any{"values": map[string]any{"to": "Ada"}}).AssertUnprocessable().AssertJSONPath("errors.password.0.rule", "required")
	client.PostJSON(pay, with("password")).AssertOK()
	client.PostJSON(onPage, map[string]any{"password": "guess"}).AssertUnprocessable().AssertJSONPath("errors.password.0.rule", "current_password")
	client.PostJSON(onPage, map[string]any{"password": "password"}).AssertOK()
	if len(got) != 1 || got[0].String("to") != "Ada" || len(got[0]) != 1 {
		t.Errorf("the handler got %v, want the name alone, once", got)
	}
	if log := client.GetJSON("/admin/api/activity").AssertOK().Body; !strings.Contains(log, `"pay"`) || strings.Contains(log, "password") {
		t.Errorf("the activity log = %s, want the action without a password", log)
	}

	// The right one gave the count back; five wrong ones hold the next.
	for range 5 {
		client.PostJSON(pay, with("guess")).AssertUnprocessable().AssertJSONPath("errors.password.0.rule", "current_password")
	}
	client.PostJSON(pay, with("password")).AssertUnprocessable().AssertJSONPath("errors.password.0.rule", "throttled")
	if len(got) != 1 {
		t.Errorf("the handler ran %d times, want once", len(got))
	}
}

// writable is a resource whose own form asks for the password.
type writable struct{ Companies }

func (writable) Form() []field.Field { return []field.Field{field.CurrentPassword("name")} }

func TestCurrentPasswordIsNotForARecord(t *testing.T) {
	_, err := laravel.New(laravel.Options{Drivers: testDrivers, Packages: []laravel.Package{admin.New(func(c *admin.Config) {
		c.CanAccess = allow
		c.Resources = []admin.Resource{writable{}, Categories{}}
	})}})
	if err == nil || !strings.Contains(err.Error(), "is a CurrentPassword, which goes in an action's or a page's Form") {
		t.Errorf("the app's start = %v, want the field refused", err)
	}
}

// archiver is a resource whose action takes the record away.
type archiver struct{ Companies }

func (archiver) Actions() []action.Action {
	return []action.Action{action.Row("archive", "Archive").Handle(func(r *web.Request, in action.Input) (action.Result, error) {
		_, err := model.Query[Company]().WhereIn("id", in.IDs).Delete(r)
		return action.Message("Archived"), err
	})}
}

func TestTheLogNamesARecordItsActionTookAway(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.ActivityLog = true
		c.Resources = []admin.Resource{archiver{}, Categories{}}
	})
	id := seed(t, client, 1)[0]
	name := client.Find[Company](id).Name
	signIn(t, client, "admin@example.com")
	client.PostJSON("/admin/api/r/companies/actions/archive", map[string]any{"ids": []any{id}}).AssertOK()
	client.AssertDatabaseHas("admin_activity", map[string]any{"action": "archive", "title": name})
}
