package admin_test

import (
	"net/url"
	"strings"
	"testing"

	"go.laravel.com/auth"
	"go.laravel.com/mail"
	"go.laravel.com/mailtest"

	"github.com/tungstengo/tungsten/admin"
)

func (u User) MailAddress() mail.Address { return mail.Address{Name: u.Name, Email: u.Email} }

func withResets(c *admin.Config) { c.PasswordReset = admin.PasswordReset[User]() }

func TestPasswordReset(t *testing.T) {
	client := newAuthApp(t, withResets)
	emails := mailtest.New(client)

	client.Get("/admin/login").AssertOK().AssertSee("data-reset")
	client.Get("/admin/forgot-password").AssertOK()

	// The same answer for an unknown email: no account is revealed.
	client.PostJSON("/admin/api/password/forgot", map[string]any{"email": "nobody@example.com"}).AssertOK().AssertJSONPath("sent", true)
	if n := len(emails.Queued[auth.ResetPasswordEmail]()); n != 0 {
		t.Fatalf("%d emails for an unknown address", n)
	}
	client.PostJSON("/admin/api/password/forgot", map[string]any{"email": "admin@example.com"}).AssertOK().AssertJSONPath("sent", true)
	sent := emails.Queued[auth.ResetPasswordEmail]()
	if len(sent) != 1 {
		t.Fatalf("%d reset emails, want 1", len(sent))
	}
	link, err := url.Parse(sent[0].Mailable.URL)
	if err != nil || !strings.HasPrefix(link.Path, "/admin/reset-password/") {
		t.Fatalf("link %q does not open the panel's reset page", sent[0].Mailable.URL)
	}
	token := strings.TrimPrefix(link.Path, "/admin/reset-password/")
	email := link.Query().Get("email")
	client.Get(link.RequestURI()).AssertOK()

	check := "/admin/api/password/check?email=" + url.QueryEscape(email) + "&token="
	client.GetJSON(check+token).AssertJSONPath("valid", true)
	client.GetJSON(check+"forged").AssertJSONPath("valid", false)

	reset := func(token, password, confirm string) map[string]any {
		return map[string]any{"email": email, "token": token, "password": password, "password_confirmation": confirm}
	}
	client.PostJSON("/admin/api/password/reset", reset(token, "short", "short")).AssertUnprocessable().AssertJSONPath("errors.password.0.rule", "min_length")
	client.PostJSON("/admin/api/password/reset", reset(token, "new-password", "other-password")).AssertUnprocessable().AssertJSONPath("errors.password_confirmation.0.rule", "confirmed")
	client.PostJSON("/admin/api/password/reset", reset("forged", "new-password", "new-password")).AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "reset_invalid")
	client.PostJSON("/admin/api/password/reset", reset(token, "new-password", "new-password")).AssertOK().AssertJSONPath("redirect", "/admin/login?reset=1")

	// Single use; the new password signs in, the old one does not.
	client.PostJSON("/admin/api/password/reset", reset(token, "again-password", "again-password")).AssertUnprocessable()
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "password"}).AssertUnprocessable()
	client.PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "new-password"}).AssertOK()
}

func TestForgotPasswordIsRateLimited(t *testing.T) {
	client := newAuthApp(t, withResets)
	mailtest.New(client)
	for range 5 {
		client.PostJSON("/admin/api/password/forgot", map[string]any{"email": "nobody@example.com"}).AssertOK()
	}
	client.PostJSON("/admin/api/password/forgot", map[string]any{"email": "admin@example.com"}).
		AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "throttled")
}

// Wrong reset links are limited per address, on the check and the reset.
func TestResetLinksAreRateLimited(t *testing.T) {
	client := newAuthApp(t, withResets)
	check := "/admin/api/password/check?email=admin%40example.com&token="
	for i := range 10 {
		client.GetJSON(check+"forged"+string(rune('a'+i))).AssertOK().AssertJSONPath("valid", false)
	}
	client.GetJSON(check + "forged").AssertStatus(429)
	client.PostJSON("/admin/api/password/reset", map[string]any{"email": "admin@example.com", "token": "forged", "password": "new-password", "password_confirmation": "new-password"}).
		AssertStatus(429)
}

func TestPasswordResetIsOffByDefault(t *testing.T) {
	client := newAuthApp(t)
	client.Get("/admin/login").AssertOK().AssertDontSee("data-reset")
	// No route: the shell's catch-all answers GET only.
	if code := client.PostJSON("/admin/api/password/forgot", map[string]any{"email": "admin@example.com"}).Status; code < 400 {
		t.Errorf("forgot answered %d with resets off", code)
	}
}
