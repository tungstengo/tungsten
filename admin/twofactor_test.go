package admin_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
)

func withTwoFactor(c *admin.Config) { c.TwoFactor = admin.TwoFactor[User]() }

func TestTwoFactorSignIn(t *testing.T) {
	client := newAuthApp(t, withTwoFactor)
	signIn(t, client, "admin@example.com")
	client.GetJSON("/admin/api/schema").AssertJSONPath("two_factor", true)
	client.GetJSON("/admin/api/two-factor").AssertJSONPath("enabled", false)

	// Turning it on asks for the password, then a code from the app.
	client.PostJSON("/admin/api/two-factor/enable", map[string]any{"password": "wrong"}).
		AssertUnprocessable().AssertJSONPath("errors.password.0.rule", "current_password")
	var setup struct{ Secret, URI string }
	if err := json.Unmarshal([]byte(client.PostJSON("/admin/api/two-factor/enable", map[string]any{"password": "password"}).AssertOK().Body), &setup); err != nil {
		t.Fatal(err)
	}
	if setup.Secret == "" || setup.URI == "" {
		t.Fatalf("setup = %+v", setup)
	}
	client.PostJSON("/admin/api/two-factor/confirm", map[string]any{"code": "000000"}).AssertUnprocessable().AssertJSONPath("errors.code.0.rule", "two_factor")
	now := time.Now()
	var confirmed struct {
		RecoveryCodes []string `json:"recovery_codes"`
	}
	if err := json.Unmarshal([]byte(client.PostJSON("/admin/api/two-factor/confirm", map[string]any{"code": admin.TOTPCode(setup.Secret, now)}).AssertOK().Body), &confirmed); err != nil {
		t.Fatal(err)
	}
	if len(confirmed.RecoveryCodes) != 8 {
		t.Fatalf("%d recovery codes", len(confirmed.RecoveryCodes))
	}
	client.GetJSON("/admin/api/two-factor").AssertJSONPath("enabled", true).AssertJSONPath("recovery_left", 8.0)

	// The password alone no longer signs in.
	client.PostJSON("/admin/api/logout", nil)
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK().AssertJSONPath("two_factor", true)
	client.GetJSON("/admin/api/schema").AssertUnauthorized()
	client.PostJSON("/admin/api/login/two-factor", map[string]any{"code": "000000"}).AssertUnprocessable().AssertJSONPath("errors.code.0.rule", "two_factor")
	// The step used to confirm cannot sign in again; the next one can.
	client.PostJSON("/admin/api/login/two-factor", map[string]any{"code": admin.TOTPCode(setup.Secret, now)}).AssertUnprocessable()
	client.PostJSON("/admin/api/login/two-factor", map[string]any{"code": admin.TOTPCode(setup.Secret, now.Add(30*time.Second)), "next": "/admin/r/companies"}).
		AssertOK().AssertJSONPath("redirect", "/admin/r/companies")
	client.GetJSON("/admin/api/schema").AssertOK()

	// A recovery code works once.
	code := confirmed.RecoveryCodes[0]
	for i, want := range []bool{true, false} {
		client.PostJSON("/admin/api/logout", nil)
		client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertJSONPath("two_factor", true)
		resp := client.PostJSON("/admin/api/login/two-factor", map[string]any{"recovery_code": code})
		if ok := resp.Status == 200; ok != want {
			t.Fatalf("recovery code use %d: status %d", i+1, resp.Status)
		}
	}

	// A second factor without a pending sign-in is refused.
	client.PostJSON("/admin/api/logout", nil)
	client.PostJSON("/admin/api/login/two-factor", map[string]any{"code": "123456"}).AssertUnprocessable().AssertJSONPath("restart", "1")
}

func TestTwoFactorCodesAreRateLimited(t *testing.T) {
	client := newAuthApp(t, withTwoFactor)
	signIn(t, client, "admin@example.com")
	var setup struct{ Secret string }
	_ = json.Unmarshal([]byte(client.PostJSON("/admin/api/two-factor/enable", map[string]any{"password": "password"}).Body), &setup)
	client.PostJSON("/admin/api/two-factor/confirm", map[string]any{"code": admin.TOTPCode(setup.Secret, time.Now())}).AssertOK()

	client.PostJSON("/admin/api/logout", nil)
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertJSONPath("two_factor", true)
	for range 5 {
		client.PostJSON("/admin/api/login/two-factor", map[string]any{"code": "000000"}).AssertJSONPath("errors.code.0.rule", "two_factor")
	}
	client.PostJSON("/admin/api/login/two-factor", map[string]any{"code": admin.TOTPCode(setup.Secret, time.Now().Add(30*time.Second))}).
		AssertUnprocessable().AssertJSONPath("errors.code.0.rule", "throttled")
}

// Confirming the app with a code is limited like signing in with one: a
// session left open cannot try codes without end.
func TestTwoFactorConfirmIsRateLimited(t *testing.T) {
	client := newAuthApp(t, withTwoFactor)
	signIn(t, client, "admin@example.com")
	var setup struct{ Secret string }
	_ = json.Unmarshal([]byte(client.PostJSON("/admin/api/two-factor/enable", map[string]any{"password": "password"}).Body), &setup)
	for range 5 {
		client.PostJSON("/admin/api/two-factor/confirm", map[string]any{"code": "000000"}).AssertJSONPath("errors.code.0.rule", "two_factor")
	}
	client.PostJSON("/admin/api/two-factor/confirm", map[string]any{"code": admin.TOTPCode(setup.Secret, time.Now())}).
		AssertUnprocessable().AssertJSONPath("errors.code.0.rule", "throttled")
}

func TestTwoFactorCanBeTurnedOff(t *testing.T) {
	client := newAuthApp(t, withTwoFactor)
	signIn(t, client, "admin@example.com")
	var setup struct{ Secret string }
	_ = json.Unmarshal([]byte(client.PostJSON("/admin/api/two-factor/enable", map[string]any{"password": "password"}).Body), &setup)
	client.PostJSON("/admin/api/two-factor/confirm", map[string]any{"code": admin.TOTPCode(setup.Secret, time.Now())}).AssertOK()

	client.PostJSON("/admin/api/two-factor/disable", map[string]any{"password": "nope"}).AssertUnprocessable()
	client.PostJSON("/admin/api/two-factor/disable", map[string]any{"password": "password"}).AssertOK()
	client.PostJSON("/admin/api/logout", nil)
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK().AssertJSONPath("redirect", "/admin")
}

// A session the app's own login started (not the panel's) still has to
// show a code before the panel opens, when the user has two-factor on.
func TestTwoFactorHoldsForOtherSignIns(t *testing.T) {
	client := newAuthApp(t, withTwoFactor)
	signIn(t, client, "admin@example.com")
	var setup struct{ Secret string }
	_ = json.Unmarshal([]byte(client.PostJSON("/admin/api/two-factor/enable", map[string]any{"password": "password"}).Body), &setup)
	now := time.Now()
	client.PostJSON("/admin/api/two-factor/confirm", map[string]any{"code": admin.TOTPCode(setup.Secret, now)}).AssertOK()
	// The session that turned it on showed a code: it stays in.
	client.GetJSON("/admin/api/schema").AssertOK()

	client.PostJSON("/admin/api/logout", nil)
	client.PostJSON("/app-login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertOK()
	client.GetJSON("/admin/api/schema").AssertUnauthorized().AssertJSONPath("two_factor", true)
	client.GetJSON("/admin/api/r/companies").AssertUnauthorized()
	client.Get("/admin/r/companies").AssertRedirect("/admin/login?two_factor=1&next=%2Fadmin%2Fr%2Fcompanies")
	client.Get("/admin/login?two_factor=1").AssertOK()

	// The code opens it, for this session.
	client.PostJSON("/admin/api/login/two-factor", map[string]any{"code": admin.TOTPCode(setup.Secret, now.Add(30*time.Second))}).AssertOK()
	client.GetJSON("/admin/api/schema").AssertOK()
}

// Turned on twice at once, as by a double click, it is on once: the recovery
// codes of every answer that shows some are codes that work.
func TestTheRecoveryCodesShownAreTheOnesThatWork(t *testing.T) {
	client := newAuthApp(t, withTwoFactor)
	client.Freeze()
	signIn(t, client, "admin@example.com")
	var setup struct{ Secret string }
	decode(t, client.PostJSON("/admin/api/two-factor/enable", map[string]any{"password": "password"}).AssertOK().Body, &setup)
	answers := make(chan *webtest.Response, 5)
	together(cap(answers), func(int) *webtest.Response {
		res := client.PostJSON("/admin/api/two-factor/confirm", map[string]any{"code": admin.TOTPCode(setup.Secret, time.Now())})
		answers <- res
		return res
	})
	close(answers)
	shown := 0
	for res := range answers {
		if res.Status != http.StatusOK {
			// Too late, or so late that the code is owed already.
			if res.Status != http.StatusConflict && res.Status != http.StatusUnauthorized {
				t.Errorf("%d %s", res.Status, res.Body)
			}
			continue
		}
		shown++
		var got struct {
			Codes []string `json:"recovery_codes"`
		}
		decode(t, res.Body, &got)
		b := client.NewBrowser()
		b.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertJSONPath("two_factor", true)
		b.PostJSON("/admin/api/login/two-factor", map[string]any{"recovery_code": got.Codes[0]}).AssertOK()
	}
	if shown != 1 {
		t.Errorf("%d answers showed recovery codes, want 1", shown)
	}
}
