package impersonate_test

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // TOTP is HMAC-SHA1 by its standard
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"

	"github.com/tungstengo/tungsten/plugins/impersonate"
)

// code is the authenticator app's code for a base32 secret now.
func code(t *testing.T, secret string) string {
	t.Helper()
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha1.New, raw)
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(time.Now().Unix()/30)) //nolint:gosec // a positive Unix time
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(sum[off:off+4])&0x7fffffff%1_000_000)
}

// An impersonation passes on a two-factor code only when the session that
// starts it showed one: as someone who has two-factor on, an admin who
// never showed a code is asked for that person's.
func TestImpersonationPassesOnTwoFactorOnlyWhenShown(t *testing.T) {
	client, ids := newAppOf(t, func(c *admin.Config) {
		c.TwoFactor = admin.TwoFactor[User]()
		c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
	}, nil)
	// Cem has two-factor on.
	if err := db.Table("admin_two_factor").Insert(client.Context(), map[string]any{
		"user_id": fmt.Sprint(ids["cem@example.com"]), "secret": "unused", "last_step": 0, "confirmed_at": time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	start := func() {
		t.Helper()
		client.PostJSON("/admin/api/r/users/actions/impersonate", map[string]any{"ids": []any{ids["cem@example.com"]}}).AssertOK()
	}

	// Ada has no code of her own to show, so she has shown none.
	signIn(t, client, "ada@example.com")
	start()
	client.GetJSON("/admin/api/schema").AssertStatus(401).AssertJSONPath("two_factor", true)
	client.WithHeader("Accept", "application/json").Post(impersonate.StopPath, nil).AssertOK()

	// With two-factor on and her code shown, the impersonation counts it,
	// and so does her return.
	var setup struct{ Secret string }
	if err := json.Unmarshal([]byte(client.PostJSON("/admin/api/two-factor/enable", map[string]any{"password": "password"}).AssertOK().Body), &setup); err != nil {
		t.Fatal(err)
	}
	client.PostJSON("/admin/api/two-factor/confirm", map[string]any{"code": code(t, setup.Secret)}).AssertOK()
	start()
	client.GetJSON("/admin/api/schema").AssertOK()
	client.WithHeader("Accept", "application/json").Post(impersonate.StopPath, nil).AssertOK()
	client.GetJSON("/admin/api/schema").AssertOK()
}

// needsPanel skips a test of what the panel itself does since a release:
// CI also runs the plugin's tests on the oldest panel its go.mod names. In
// the workspace the panel is this commit's and has no release's version.
func needsPanel(t *testing.T, alpha int) {
	t.Helper()
	info, ok := debug.ReadBuildInfo()
	if !ok {
		t.Fatal("the test program does not say which panel it holds")
	}
	for _, m := range info.Deps {
		if m.Path != "github.com/tungstengo/tungsten/admin" {
			continue
		}
		if n, ok := strings.CutPrefix(m.Version, "v0.1.0-alpha."); ok {
			if have, err := strconv.Atoi(n); err == nil && have < alpha {
				t.Skipf("the panel does this since alpha.%d; this is alpha.%d", alpha, have)
			}
		}
		return
	}
	t.Fatal("the test program holds no panel")
}

// Asked for the user's code, whoever started the impersonation may have it
// from them. The code signed them in anew, which ended the impersonation in
// all but the user: the log named the user alone, the banner and the way back
// were gone, and the starter's new password ended nothing.
func TestAnImpersonationOutlivesTheUsersCode(t *testing.T) {
	needsPanel(t, 54)
	enter := func(t *testing.T) (*laraveltest.Client, map[string]int64) {
		t.Helper()
		client, ids := newAppOf(t, func(c *admin.Config) {
			c.TwoFactor = admin.TwoFactor[User]()
			c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
			c.User = func(r *web.Request) admin.UserInfo { return admin.UserInfo{Name: auth.User[User](r).Name} }
			c.Profile = admin.Profile[User]()
			c.ActivityLog = true
		}, nil)
		cem := client.NewBrowser()
		signIn(t, cem, "cem@example.com")
		var setup struct{ Secret string }
		if err := json.Unmarshal([]byte(cem.PostJSON("/admin/api/two-factor/enable", map[string]any{"password": "password"}).AssertOK().Body), &setup); err != nil {
			t.Fatal(err)
		}
		cem.PostJSON("/admin/api/two-factor/confirm", map[string]any{"code": code(t, setup.Secret)}).AssertOK()
		// As if a minute had passed: a code works once.
		if _, err := db.Table("admin_two_factor").WhereEq("user_id", fmt.Sprint(ids["cem@example.com"])).Update(client.Context(), db.Values{"last_step": 0}); err != nil {
			t.Fatal(err)
		}
		signIn(t, client, "ada@example.com")
		client.PostJSON("/admin/api/r/users/actions/impersonate", map[string]any{"ids": []any{ids["cem@example.com"]}}).AssertOK()
		client.GetJSON("/admin/api/schema").AssertStatus(401).AssertJSONPath("two_factor", true)
		client.PostJSON("/admin/api/login/two-factor", map[string]any{"code": code(t, setup.Secret)}).AssertOK()
		return client, ids
	}

	t.Run("the log, the banner and the way back", func(t *testing.T) {
		client, ids := enter(t)
		client.PatchJSON("/admin/api/profile", map[string]any{"name": "Cem Changed"}).AssertOK()
		client.GetJSON("/admin/api/activity").AssertJSONPath("data.0.action", "profile").AssertJSONPath("data.0.user_name", "Ada Admin → Cem Customer")
		client.GetJSON("/admin/api/schema").AssertOK().AssertSee(impersonate.StopPath)
		client.PostJSON(impersonate.StopPath, nil).AssertOK()
		client.GetJSON("/").AssertJSONPath("id", strconv.FormatInt(ids["ada@example.com"], 10))
	})
	t.Run("a new password of who started it", func(t *testing.T) {
		client, ids := enter(t)
		hashed, err := hash.Make(client.Context(), "another")
		if err != nil {
			t.Fatal(err)
		}
		update(t, client, ids["ada@example.com"], db.Values{"password": hashed})
		client.GetJSON("/").AssertOK().AssertJSONPath("id", "")
	})
}

// Whoever started the impersonation and has no code of the user's finds the
// way back where they are asked for it.
func TestTheCodeStepHasTheWayBack(t *testing.T) {
	needsPanel(t, 54)
	client, ids := newAppOf(t, func(c *admin.Config) {
		c.TwoFactor = admin.TwoFactor[User]()
		c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
	}, nil)
	if err := db.Table("admin_two_factor").Insert(client.Context(), map[string]any{
		"user_id": fmt.Sprint(ids["cem@example.com"]), "secret": "unused", "last_step": 0, "confirmed_at": time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	signIn(t, client, "ada@example.com")
	client.Get("/admin/login").AssertRedirect("/admin")
	client.PostJSON("/admin/api/r/users/actions/impersonate", map[string]any{"ids": []any{ids["cem@example.com"]}}).AssertOK()
	client.GetJSON("/admin/api/schema").AssertStatus(401).AssertJSONPath("two_factor", true).AssertJSONPath("banners.0.post", impersonate.StopPath)
	client.Get("/admin/login?two_factor=1").AssertOK().AssertSee("data-banners=").AssertSee("You are signed in as Cem Customer.").AssertDontSee("data-boot")
	client.PostJSON(impersonate.StopPath, nil).AssertOK()
	client.GetJSON("/admin/api/schema").AssertOK()

	// Someone who signed in with their own password goes nowhere back.
	cem := client.NewBrowser()
	cem.PostJSON("/admin/api/login", map[string]any{"email": "cem@example.com", "password": "password"}).AssertJSONPath("two_factor", true)
	cem.Get("/admin/login?two_factor=1").AssertOK().AssertDontSee("data-banners")
}
