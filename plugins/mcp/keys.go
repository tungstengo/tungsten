package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/schema"
	"go.laravel.com/str"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
)

// storedKey is an assistant's key. The key itself is not in it: whoever
// reads the table cannot use what they find.
type storedKey struct {
	ID int64 `db:"id" json:"id"`
	// Name is what the user calls it: "Claude on my laptop".
	Name string `db:"name" json:"name"`
	// UserID is whose key it is, and Owner their name when they made it.
	UserID string `db:"user_id" json:"user_id"`
	Owner  string `db:"owner" json:"owner"`
	// Digest is the key's SHA-256. The key is long and random, so it needs
	// no slow hash, and can be looked up.
	Digest string `db:"digest" json:"-"`
	// Ending is the key's last four letters, to tell two apart.
	Ending string `db:"ending" json:"ending"`
	// Proof is a digest of the user's password hash as it was: another
	// password ends the key.
	Proof string `db:"proof" json:"-"`
	// MadeIn is the tenant the user worked in, the only one the key reads;
	// empty in a panel without Tenancy.
	MadeIn     string     `db:"made_in" json:"made_in"`
	ExpiresAt  time.Time  `db:"expires_at" json:"expires_at"`
	LastUsedAt *time.Time `db:"last_used_at" json:"last_used_at"`
	CreatedAt  time.Time  `db:"created_at" json:"created_at"`
}

// TableName is the plugin's own table.
func (storedKey) TableName() string { return "mcp_keys" }

var keysTable = db.Migration{Name: "2027_01_01_000400_create_mcp_keys_table", Run: func(ctx context.Context) error {
	return schema.Create(ctx, storedKey{}.TableName(), func(t *schema.Blueprint) {
		t.ID()
		t.String("name")
		t.String("user_id")
		t.String("owner")
		t.String("digest").Unique()
		t.String("ending")
		t.String("proof")
		t.String("made_in")
		t.Timestamp("expires_at")
		t.Timestamp("last_used_at").Nullable()
		t.Timestamp("created_at")
		t.Index("user_id")
	})
}}

// keyPrefix tells a key from other secrets, for people and for the scanners
// that look for leaked ones.
const keyPrefix = "tgk_"

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func proof[U auth.Authenticatable](u *U) string { return digest((*u).AuthPassword()) }

// tenantOf is the tenant r works in, "" without Tenancy.
func tenantOf(r *web.Request) string {
	if t, ok := admin.CurrentTenant(r); ok {
		return fmt.Sprint(t.ID)
	}
	return ""
}

// make stores a new key of the signed-in user and returns it, this once.
// Those of theirs that no longer work go.
func (p *Plugin[U]) make(r *web.Request, name string, life time.Duration) (string, error) {
	u := auth.User[U](r)
	if u == nil {
		return "", auth.ErrUnauthenticated
	}
	id, now := (*u).AuthIdentifier(), date.Now(r)
	_, err := model.Query[storedKey]().WhereEq("user_id", id).WhereGroup(func(q *model.Builder[storedKey]) *model.Builder[storedKey] {
		return q.Where("expires_at", "<=", now).OrWhereNe("proof", proof(u))
	}).Delete(r)
	if err != nil {
		return "", err
	}
	key := keyPrefix + str.Random(40)
	return key, model.Create(r, &storedKey{
		Name: name, UserID: id, Owner: nameOf(u), Digest: digest(key), Ending: key[len(key)-4:],
		Proof: proof(u), MadeIn: tenantOf(r), ExpiresAt: now.Add(life), CreatedAt: now,
	})
}

// find is the key r brings and its user, or nil when it does not work:
// it is unknown or over, its user is gone, or their password is another.
func (p *Plugin[U]) find(r *web.Request) (*storedKey, *U, error) {
	given := r.BearerToken()
	if !strings.HasPrefix(given, keyPrefix) {
		return nil, nil, nil
	}
	key, err := model.Query[storedKey]().WhereEq("digest", digest(given)).First(r)
	if db.IsNotFound(err) || (err == nil && date.IsPast(r, key.ExpiresAt)) {
		return nil, nil, nil
	} else if err != nil {
		return nil, nil, err
	}
	// A finder may say "no such user" with an error of its own (since Laravel
	// for Go v0.7.0): that is a key that does not work, not a failure.
	u, err := auth.Found(p.users.Find(r, key.UserID))
	if err != nil || u == nil || proof(u) != key.Proof {
		return nil, nil, err
	}
	return &key, u, nil
}

// Limits of the server's address, per minute. The first is a user's, with
// all of their keys: a key more is no larger share. A key is too long to
// guess; the limit on wrong ones tells who tries to stop.
var (
	perUser   = rate.PerMinute(120)
	wrongKeys = rate.PerMinute(30)
)

type keyInUse struct{}

// signIn says whose request an assistant's is, from its key alone: a
// browser's cookie means nothing here.
type signIn[U auth.Authenticatable] struct{ p *Plugin[U] }

func (s signIn[U]) Handle(r *web.Request, next web.Next) *web.Response {
	// A page of another site must not talk to the server through its
	// visitor's browser, whatever key it has.
	if foreign(r) {
		return web.Fail(&web.Error{Status: http.StatusForbidden, Message: "This address is not open to pages of other sites."})
	}
	key, user, err := s.p.find(r)
	if err != nil {
		return web.Fail(err)
	}
	if key == nil {
		// Only wrong keys are held: behind a proxy the app does not trust
		// everyone has one address, and nobody may shut the others out.
		if _, err := rate.Attempt(r, "mcp-wrong-key:"+r.IPNetwork(), wrongKeys); err != nil {
			return web.Fail(err)
		}
		return web.Fail(auth.ErrUnauthenticated).WithHeader("WWW-Authenticate", "Bearer")
	}
	if _, err := rate.Attempt(r, "mcp-user:"+key.UserID, perUser); err != nil {
		return web.Fail(err)
	}
	if key.MadeIn != "" {
		r = admin.InTenant(r, key.MadeIn)
	}
	return auth.Via(func(*web.Request) (*U, error) { return user, nil }).
		Handle(r.WithContext(context.WithValue(r.Context(), keyInUse{}, key)), next)
}

// foreign reports whether a browser sent r from another site's page.
// Programs send no Origin.
func foreign(r *web.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	u, err := url.Parse(origin)
	return err != nil || !strings.EqualFold(u.Host, r.Host)
}

// admit runs behind the panel's own checks, which put the tenant and the
// roles into r. The user must still be one who may connect an assistant,
// and the key must be of the tenant r works in: a key made before the panel
// had tenants, or while it had, would otherwise read more than its user saw
// when they made it.
func (p *Plugin[U]) admit(r *web.Request, next web.Next) *web.Response {
	key, ok := r.Context().Value(keyInUse{}).(*storedKey)
	if !ok {
		return web.Fail(errors.New("mcp: a request without a key passed the sign-in"))
	}
	if _, ok := admin.AboutResource(r, accessSlug); !ok {
		return web.Fail(auth.Deny("Your account may not connect an assistant."))
	}
	if key.MadeIn != tenantOf(r) {
		return web.Fail(auth.Deny("This key was made in another workspace. Make a new one."))
	}
	p.touch(r, key)
	return next(r)
}

// touch notes the key's use, once a minute at most. The answer does not
// wait on it to succeed.
func (p *Plugin[U]) touch(r *web.Request, key *storedKey) {
	now := date.Now(r)
	if key.LastUsedAt != nil && now.Sub(*key.LastUsedAt) < time.Minute {
		return
	}
	if _, err := model.Query[storedKey]().WhereEq("id", key.ID).Update(r, db.Values{"last_used_at": now}); err != nil {
		slog.ErrorContext(r, "mcp: noting a key's use", "key", key.ID, "error", err)
	}
}
