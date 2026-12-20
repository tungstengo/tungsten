package impersonate_test

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // TOTP is HMAC-SHA1 by its standard
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/db"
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
