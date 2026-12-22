package admin_test

import (
	"fmt"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/mailtest"
	"go.laravel.com/webtest"
)

// One IPv6 connection has a whole /64 network of addresses: whoever is on it
// sends every request from a new one, so the limits count the network.
func fromNetwork(client *laraveltest.Client, i int) *laraveltest.Client {
	return client.WithIP(fmt.Sprintf("2001:db8:0:1::%x", i+1))
}

// The neighbour's network differs from it in one bit.
const nextNetwork = "2001:db8:0:2::1"

// Guesses at one account from one network stop at 5 a minute, whatever
// address each comes from.
func TestLoginThrottleCountsAnIPv6Network(t *testing.T) {
	client := newAuthApp(t).Freeze()
	right := map[string]any{"email": "admin@example.com", "password": "password"}
	for i := range 5 {
		fromNetwork(client, i).PostJSON("/admin/api/login", map[string]any{"email": "admin@example.com", "password": "nope"}).
			AssertJSONPath("errors.email.0.rule", "credentials")
	}
	fromNetwork(client, 5).PostJSON("/admin/api/login", right).
		AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "throttled")
	client.WithIP(nextNetwork).PostJSON("/admin/api/login", right).AssertOK()
}

// Guesses spread over many accounts, where the count of each account never
// fills, stop at 20 a minute for the network.
func TestLoginThrottlePerIPv6Network(t *testing.T) {
	client := newAuthApp(t).Freeze()
	for i := range 20 {
		fromNetwork(client, i).PostJSON("/admin/api/login", map[string]any{"email": fmt.Sprintf("guess%d@example.com", i), "password": "nope"}).
			AssertJSONPath("errors.email.0.rule", "credentials")
	}
	right := map[string]any{"email": "admin@example.com", "password": "password"}
	fromNetwork(client, 20).PostJSON("/admin/api/login", right).
		AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "throttled")
	client.WithIP(nextNetwork).PostJSON("/admin/api/login", right).AssertOK()
}

// Tries of any kind, right ones too, stop at 60 a minute for the network.
func TestLoginTriesPerIPv6Network(t *testing.T) {
	client := newAuthApp(t).Freeze()
	right := map[string]any{"email": "admin@example.com", "password": "password"}
	for i := range 60 {
		fromNetwork(client.NewBrowser(), i).PostJSON("/admin/api/login", right).AssertOK()
	}
	fromNetwork(client.NewBrowser(), 60).PostJSON("/admin/api/login", right).
		AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "throttled")
	client.NewBrowser().WithIP(nextNetwork).PostJSON("/admin/api/login", right).AssertOK()
}

func TestPasswordResetLimitsCountAnIPv6Network(t *testing.T) {
	client := newAuthApp(t, withResets).Freeze()
	mailtest.New(client)
	forgot := map[string]any{"email": "nobody@example.com"}
	for i := range 5 {
		fromNetwork(client, i).PostJSON("/admin/api/password/forgot", forgot).AssertOK()
	}
	fromNetwork(client, 5).PostJSON("/admin/api/password/forgot", forgot).
		AssertUnprocessable().AssertJSONPath("errors.email.0.rule", "throttled")
	client.WithIP(nextNetwork).PostJSON("/admin/api/password/forgot", forgot).AssertOK()

	check := "/admin/api/password/check?email=admin%40example.com&token=forged"
	for i := range 10 {
		fromNetwork(client, i).GetJSON(check).AssertOK().AssertJSONPath("valid", false)
	}
	fromNetwork(client, 10).GetJSON(check).AssertTooManyRequests()
	client.WithIP(nextNetwork).GetJSON(check).AssertOK()
}

// A public demo's visitors share one account, so the heavy reads count the
// address beside the user: on IPv6, its network.
func TestHeavyReadsCountAnIPv6Network(t *testing.T) {
	client := newApp(t, allow).Freeze()
	seed(t, client, 2)
	for i := range 10 {
		fromNetwork(client, i).Get("/admin/api/r/companies/export").AssertOK()
	}
	fromNetwork(client, 10).Get("/admin/api/r/companies/export").AssertTooManyRequests()
	client.WithIP(nextNetwork).Get("/admin/api/r/companies/export").AssertOK()
}

// A panel open to guests gives each address a quota of uploads: on IPv6, each
// network.
func TestUploadQuotaCountsAnIPv6Network(t *testing.T) {
	client := newApp(t, allow, laraveltest.Env(map[string]string{"ADMIN_UPLOAD_QUOTA_MB": "1"}))
	upload := func(c *laraveltest.Client) *webtest.Response {
		return c.Upload("/admin/api/upload?resource=companies&field=logo", nil, webtest.FakeImage("file", "l.png", 8, 8))
	}
	first := jsonField(t, upload(fromNetwork(client, 0)).AssertCreated(), "path")
	if _, err := db.Table("admin_uploads").WhereEq("path", first).Update(client.Context(), db.Values{"size": 1 << 20}); err != nil {
		t.Fatal(err)
	}
	upload(fromNetwork(client, 1)).AssertUnprocessable().AssertJSONPath("errors.file.0.rule", "upload_quota")
	upload(client.WithIP(nextNetwork)).AssertCreated()
}
