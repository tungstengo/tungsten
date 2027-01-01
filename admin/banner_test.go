package admin_test

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/page"
)

// noticePlugin shows a banner while the request asks for one, with a
// button whose Post is safe or not.
type noticePlugin struct{ post string }

func (noticePlugin) Name() string { return "notice" }
func (n noticePlugin) Register(r *admin.Registry) error {
	r.Banner(func(req *web.Request) *admin.Banner {
		if req.URL.Query().Get("banner") == "" {
			return nil
		}
		return &admin.Banner{Text: "You are signed in as Ada.", Button: "Back to my account", Post: n.post}
	})
	return nil
}

// A plugin's banner reaches the schema while it says so.
func TestBanners(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Plugins = []admin.Plugin{noticePlugin{post: "/admin/plugins/notice/stop"}} })
	signIn(t, client, "admin@example.com")
	client.GetJSON("/admin/api/schema").AssertOK().AssertJSONMissingPath("banners")
	client.GetJSON("/admin/api/schema?banner=1").AssertOK().
		AssertJSONPath("banners.0.text", "You are signed in as Ada.").
		AssertJSONPath("banners.0.post", "/admin/plugins/notice/stop")
}

// A banner's Post that is not a path on this site is dropped.
func TestBannerPostStaysOnSite(t *testing.T) {
	evil := newAuthApp(t, func(c *admin.Config) { c.Plugins = []admin.Plugin{noticePlugin{post: "//evil.example/x"}} })
	signIn(t, evil, "admin@example.com")
	evil.GetJSON("/admin/api/schema?banner=1").AssertOK().AssertJSONMissingPath("banners.0.post")
}

// Redirecting companies' Go and Away actions send the browser to a path on
// this site, or nowhere.
type RedirectingCompanies struct{ Companies }

func (RedirectingCompanies) Meta() admin.Meta       { return admin.Meta{Slug: "redirecting"} }
func (RedirectingCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }
func (RedirectingCompanies) Actions() []action.Action {
	return []action.Action{
		action.Header("go", "Go").Handle(func(*web.Request, action.Input) (action.Result, error) { return action.Redirect("/orders/7"), nil }),
		action.Header("away", "Away").Handle(func(*web.Request, action.Input) (action.Result, error) {
			return action.Redirect("https://evil.example"), nil
		}),
	}
}

func TestActionRedirects(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.Resources = append(c.Resources, RedirectingCompanies{})
		c.Pages = []page.Page{page.New("tools", "Tools").Blocks(page.Form("run", "Run", func(*web.Request, action.Input) (action.Result, error) {
			return action.Redirect("/admin/r/companies"), nil
		}))}
	})
	signIn(t, client, "admin@example.com")
	client.PostJSON("/admin/api/r/redirecting/actions/go", map[string]any{}).AssertOK().AssertJSONPath("redirect", "/orders/7")
	client.PostJSON("/admin/api/r/redirecting/actions/away", map[string]any{}).AssertOK().AssertJSONPath("redirect", "")
	client.PostJSON("/admin/api/pages/tools/forms/run", map[string]any{}).AssertOK().AssertJSONPath("redirect", "/admin/r/companies")
}

// A signed-in user the panel refuses still gets a plugin's banner, so the
// way back from an impersonation of a non-admin stays one click away: the
// API's 403 carries it, and a page opens the shell to show it.
func TestRefusedUserSeesTheBanner(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.Plugins = []admin.Plugin{noticePlugin{post: "/admin/plugins/notice/stop"}}
		// X-Deny stands for a signed-in user the panel refuses, as the
		// one an admin impersonates may be.
		c.CanAccess = func(r *web.Request) error { return auth.Allow(r.Header.Get("X-Deny") == "") }
	})
	signIn(t, client, "admin@example.com")
	refused := client.WithHeader("X-Deny", "1")
	refused.GetJSON("/admin/api/schema?banner=1").AssertForbidden().
		AssertJSONPath("banners.0.text", "You are signed in as Ada.")
	refused.Get("/admin?banner=1").AssertForbidden().AssertSee(`id="admin"`)

	// Without a banner, a refusal is the plain one.
	refused.GetJSON("/admin/api/schema").AssertForbidden().AssertJSONMissingPath("banners")
}

// brokenNotice has a banner that panics.
type brokenNotice struct{}

func (brokenNotice) Name() string { return "broken" }
func (brokenNotice) Register(r *admin.Registry) error {
	r.Banner(func(*web.Request) *admin.Banner { panic("a banner broke") })
	return nil
}

// One plugin's broken banner is left out: the panel opens, with the others'.
func TestABannerThatPanicsIsLeftOut(t *testing.T) {
	var log bytes.Buffer
	was := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	defer slog.SetDefault(was)
	client := newAuthApp(t, func(c *admin.Config) {
		c.Plugins = []admin.Plugin{brokenNotice{}, noticePlugin{post: "/admin/plugins/notice/stop"}}
	})
	signIn(t, client, "admin@example.com")
	client.Get("/admin").AssertOK()
	client.GetJSON("/admin/api/schema?banner=1").AssertOK().
		AssertJSONPath("banners.0.text", "You are signed in as Ada.").
		AssertJSONMissingPath("banners.1")
	if !strings.Contains(log.String(), "a banner broke") {
		t.Errorf("the log does not name what broke:\n%s", log.String())
	}
}
