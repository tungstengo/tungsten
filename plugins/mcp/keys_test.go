package mcp_test

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"

	"github.com/tungstengo/tungsten/plugins/mcp"
)

// The official client signs in with a key and sees what the key's user
// sees in the panel, and no resource the app did not name.
func TestAKeyOpensWhatItsUserSees(t *testing.T) {
	client := newApp(t, plugin())
	boss := connect(t, client, makeKey(t, signedIn(t, client, ada), "Laptop"))
	clerk := connect(t, client, makeKey(t, signedIn(t, client, bo), "Desk"))

	got := call(t, boss, "list_resources", nil)
	if !strings.Contains(got, `"visits"`) || !strings.Contains(got, `"phone"`) || strings.Contains(got, "users") {
		t.Errorf("the boss's resources = %s, want visits with its phone column, and no users", got)
	}
	if got := call(t, clerk, "list_resources", nil); !strings.Contains(got, `"guest"`) || strings.Contains(got, "phone") {
		t.Errorf("the clerk's resources = %s, want visits without the phone column", got)
	}
}

// Of the resources the app named, a user's assistant is not told of one
// they may not view: not even that it is there.
func TestAResourceOutOfSightIsNotNamed(t *testing.T) {
	client := newApp(t, mcp.New[User]().Resources("visits", "users"), roles)
	boss := connect(t, client, makeKey(t, signedIn(t, client, ada), "Laptop"))
	clerk := connect(t, client, makeKey(t, signedIn(t, client, bo), "Desk"))

	if got := call(t, boss, "list_resources", nil); !strings.Contains(got, `"users"`) {
		t.Errorf("the boss's resources = %s, want users among them", got)
	}
	if got := call(t, clerk, "list_resources", nil); !strings.Contains(got, `"visits"`) || strings.Contains(strings.ToLower(got), "users") {
		t.Errorf("the clerk's resources = %s, want visits and no word of users", got)
	}
}

// storedKey is what these tests read of a row of mcp_keys.
type storedKey struct {
	Name       string     `db:"name"`
	Digest     string     `db:"digest"`
	Ending     string     `db:"ending"`
	Proof      string     `db:"proof"`
	LastUsedAt *time.Time `db:"last_used_at"`
}

// The key is in the answer that made it and nowhere else.
func TestAKeyIsShownOnceAndStoredAsAHash(t *testing.T) {
	client := newApp(t, plugin())
	b := signedIn(t, client, ada)
	key := makeKey(t, b, "Laptop")

	stored, err := db.Table("mcp_keys").First[storedKey](client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored.Digest+stored.Proof+stored.Name, key[4:]) || len(stored.Digest) != 64 || stored.Ending != key[len(key)-4:] {
		t.Errorf("the stored key = %+v, want a digest and the last four letters of %s", stored, key)
	}
	list := b.GetJSON(keys).AssertOK().AssertJSONPath("data.0.name", "Laptop").AssertJSONPath("data.0.ending", stored.Ending).Body
	log := b.GetJSON("/admin/api/activity").AssertOK().AssertSee("new_key").Body
	for where, text := range map[string]string{"list": list, "activity log": log} {
		for _, secret := range []string{key, stored.Digest, stored.Proof, "password"} {
			if strings.Contains(text, secret) {
				t.Errorf("the %s holds %q: %s", where, secret, text)
			}
		}
	}
}

func TestAKeyEnds(t *testing.T) {
	rehash := func(t *testing.T, client *laraveltest.Client) string {
		t.Helper()
		h, err := hash.Make(client.Context(), "another password")
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	for name, c := range map[string]struct {
		end  func(t *testing.T, client, browser *laraveltest.Client)
		want int
	}{
		"on its day": {func(_ *testing.T, client, _ *laraveltest.Client) { client.Travel(30*24*time.Hour + time.Second) }, 401},
		"when it is revoked": {func(t *testing.T, client, browser *laraveltest.Client) {
			browser.PostJSON(revoke, map[string]any{"ids": []any{1}}).AssertOK()
			client.AssertDatabaseHas("admin_activity", db.Values{"action": "revoke", "title": "Laptop"})
		}, 401},
		"when the password changes": {func(t *testing.T, client, _ *laraveltest.Client) {
			update(t, client, bo, db.Values{"password": rehash(t, client)})
		}, 401},
		"with the account": {func(t *testing.T, client, _ *laraveltest.Client) {
			if _, err := model.Query[User]().WhereEq("email", bo).Delete(client.Context()); err != nil {
				t.Fatal(err)
			}
		}, 401},
		"when the user may not use the panel": {func(t *testing.T, client, _ *laraveltest.Client) {
			update(t, client, bo, db.Values{"role": ""})
		}, 403},
	} {
		t.Run(name, func(t *testing.T) {
			client := newApp(t, plugin())
			browser := signedIn(t, client, bo)
			key := makeKey(t, browser, "Laptop")
			client.Travel(29 * 24 * time.Hour)
			client.TravelBack()
			wantStatus(t, client, key, http.StatusOK, "before")
			c.end(t, client, browser)
			wantStatus(t, client, key, c.want, "after")
		})
	}
}

// A changed password takes the old keys off the page as well, and a new
// key clears them away.
func TestDeadKeysLeaveThePage(t *testing.T) {
	client := newApp(t, plugin())
	b := signedIn(t, client, bo)
	makeKey(t, b, "Old")
	h, err := hash.Make(client.Context(), "password")
	if err != nil {
		t.Fatal(err)
	}
	update(t, client, bo, db.Values{"password": h})
	b = signedIn(t, client, bo)
	b.GetJSON(keys).AssertOK().AssertJSONPath("total", 0)
	makeKey(t, b, "New")
	client.AssertDatabaseCount("mcp_keys", 1)
}

// An app's own user finder, in the three ways Laravel's docs have written
// one: with auth.Found, with the query's error as it is, and turning away a
// user the query did find.
type (
	suspending struct{ auth.ModelUsers[User] }
	noRow      struct{ auth.ModelUsers[User] }
	refusing   struct{ auth.ModelUsers[User] }
)

func (suspending) Find(ctx context.Context, id string) (*User, error) {
	u, err := model.Query[User]().WhereEq("suspended", false).Find(ctx, id)
	return auth.Found(&u, err)
}

func (noRow) Find(ctx context.Context, id string) (*User, error) {
	u, err := model.Query[User]().WhereEq("suspended", false).Find(ctx, id)
	return &u, err
}

func (refusing) Find(ctx context.Context, id string) (*User, error) {
	u, err := model.Query[User]().Find(ctx, id)
	if err == nil && u.Suspended {
		return nil, auth.ErrUserNotFound
	}
	return &u, err
}

func TestTheAppsOwnFinderKeepsAnAccountOut(t *testing.T) {
	for name, finder := range map[string]auth.Users[User]{"auth.Found": suspending{}, "no row": noRow{}, "auth.ErrUserNotFound": refusing{}} {
		t.Run(name, func(t *testing.T) {
			client := newApp(t, plugin().Users(finder))
			key := makeKey(t, signedIn(t, client, bo), "Laptop")
			wantStatus(t, client, key, http.StatusOK, "before")
			update(t, client, bo, db.Values{"suspended": true})
			wantStatus(t, client, key, http.StatusUnauthorized, "suspended")
		})
	}
}

// A page that would refuse the user refuses their keys: those of a role
// that lost AI access, and those Can no longer allows.
func TestLosingThePageEndsTheKeys(t *testing.T) {
	allowed := true
	client := newApp(t, plugin().Can(func(*web.Request) error { return auth.Allow(allowed) }))
	b := signedIn(t, client, bo)
	key := makeKey(t, b, "Laptop")
	wantStatus(t, client, key, http.StatusOK, "while Can allows")
	allowed = false
	wantStatus(t, client, key, http.StatusForbidden, "when Can refuses")
	b.GetJSON(keys).AssertForbidden()
	b.PostJSON(newKey, form("Another")).AssertForbidden()

	client = newApp(t, plugin(), roles)
	grant := func(ops ...string) {
		t.Helper()
		signedIn(t, client, ada).PutJSON("/admin/api/roles", map[string]any{"clerk": map[string]any{"ai-access": ops, "visits": []string{"view"}}}).AssertOK()
	}
	grant()
	b = signedIn(t, client, bo)
	b.PostJSON(newKey, form("Laptop")).AssertForbidden()
	grant("view", "action")
	key = makeKey(t, b, "Laptop")
	wantStatus(t, client, key, http.StatusOK, "while the role has it")
	grant()
	wantStatus(t, client, key, http.StatusForbidden, "when the role lost it")
}

func roles(c *admin.Config) {
	c.Roles = &admin.Roles{
		Of:    func(r *web.Request) []string { return []string{auth.User[User](r).Role} },
		Super: "boss",
		List:  []admin.Role{{Name: "clerk", Label: "Clerk", Grant: []string{"visits:view", "ai-access:view", "ai-access:action"}}},
	}
}

// Everyone sees and revokes their own keys; with roles on the super role
// sees everyone's, to revoke them.
func TestKeysAreTheirOwners(t *testing.T) {
	client := newApp(t, plugin(), roles)
	boss, clerk := signedIn(t, client, ada), signedIn(t, client, bo)
	bosses, clerks := makeKey(t, boss, "Boss laptop"), makeKey(t, clerk, "Clerk laptop")

	clerk.GetJSON(keys).AssertOK().AssertJSONPath("total", 1).AssertSee("Clerk laptop").AssertDontSee("owner")
	clerk.PostJSON(revoke, map[string]any{"ids": []any{1}}).AssertStatus(http.StatusNotFound)
	wantStatus(t, client, bosses, http.StatusOK, "after another tried to revoke it")

	boss.GetJSON(keys).AssertOK().AssertJSONPath("total", 2).AssertSee(`"owner":"Bo"`)
	boss.PostJSON(revoke, map[string]any{"ids": []any{2}}).AssertOK()
	wantStatus(t, client, clerks, http.StatusUnauthorized, "revoked by the super role")

	// Without roles nobody is told apart, so nobody sees another's.
	client = newApp(t, plugin())
	makeKey(t, signedIn(t, client, bo), "Clerk laptop")
	signedIn(t, client, ada).GetJSON(keys).AssertOK().AssertJSONPath("total", 0)
	// Nor is a key written or deleted another way.
	b := signedIn(t, client, bo)
	b.PostJSON(keys, map[string]any{"name": "Mine"}).AssertForbidden()
	b.PatchJSON(keys+"/1", map[string]any{"name": "Mine"}).AssertForbidden()
	b.DeleteJSON(keys+"/1", nil).AssertForbidden()
}

// standin is an impersonation plugin with "Ada" behind everyone who sends
// the header.
type standin struct{}

func (standin) Name() string                   { return "standin" }
func (standin) Register(*admin.Registry) error { return nil }
func (standin) Behind(r *web.Request) string   { return r.Header.Get("X-Behind") }

func TestWhoMayNotMakeAKey(t *testing.T) {
	client := newApp(t, plugin(), func(c *admin.Config) {
		c.Plugins = append(c.Plugins, standin{})
		c.DemoAccounts = []admin.DemoAccount{{Label: "Clerk", Email: bo, Password: "password"}}
	})
	boss := signedIn(t, client, ada)
	boss.WithHeader("X-Behind", "Dee").PostJSON(newKey, form("Laptop")).AssertForbidden().AssertSee("only they may make a key")
	signedIn(t, client, bo).PostJSON(newKey, form("Laptop")).AssertForbidden().AssertSee("demo account")

	// Someone at a session left open does not know the password.
	wrong := form("Laptop")
	wrong["values"].(map[string]any)["password"] = "guess"
	for range 5 {
		boss.PostJSON(newKey, wrong).AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("errors.password.0.rule", "current_password")
	}
	boss.PostJSON(newKey, form("Laptop")).AssertStatus(http.StatusUnprocessableEntity).AssertJSONPath("errors.password.0.rule", "throttled")

	// Every key ends: a time that is not offered is refused.
	client.Travel(2 * time.Minute)
	for _, days := range []any{"", "0", "-1", "3650", nil} {
		forever := form("Laptop")
		forever["values"].(map[string]any)["days"] = days
		boss.PostJSON(newKey, forever).AssertStatus(http.StatusUnprocessableEntity).AssertSee("days")
	}
	client.AssertDatabaseEmpty("mcp_keys")
}

// The page of keys is behind the two-factor code, as the rest of the panel
// is: a password alone makes no key.
func TestTheKeyPageIsBehindTwoFactor(t *testing.T) {
	client := newApp(t, plugin(), func(c *admin.Config) { c.TwoFactor = admin.TwoFactor[User]() })
	b := signedIn(t, client, ada)
	if err := db.Table("admin_two_factor").Insert(client.Context(), map[string]any{"user_id": "1", "secret": "unused", "last_step": 0, "confirmed_at": time.Now()}); err != nil {
		t.Fatal(err)
	}
	b.PostJSON(newKey, form("Laptop")).AssertStatus(http.StatusUnauthorized).AssertJSONPath("two_factor", true)
	client.AssertDatabaseEmpty("mcp_keys")
}

func houses(c *admin.Config) {
	c.Tenancy = &admin.Tenancy{Column: "house", Of: func(r *web.Request) []admin.Tenant {
		if auth.User[User](r).Role == "boss" {
			return []admin.Tenant{{ID: "north", Name: "North"}, {ID: "south", Name: "South"}}
		}
		return []admin.Tenant{{ID: "south", Name: "South"}}
	}}
}

// A key reads the workspace it was made in and no other, whoever's it is.
func TestAKeyStaysInItsTenant(t *testing.T) {
	client := newApp(t, plugin(), houses, roles)
	boss := signedIn(t, client, ada)
	boss.PostJSON("/admin/api/tenant", map[string]any{"id": "south"}).AssertOK()
	key := makeKey(t, boss, "South")
	wantStatus(t, client, key, http.StatusOK, "in its workspace")
	client.AssertDatabaseHas("mcp_keys", db.Values{"made_in": "south"})
	boss.PostJSON("/admin/api/tenant", map[string]any{"id": "north"}).AssertOK()
	boss.GetJSON(keys).AssertOK().AssertJSONPath("total", 0)

	// The user left the workspace.
	update(t, client, ada, db.Values{"role": "clerk"})
	wantStatus(t, client, key, http.StatusOK, "still in the workspace")
	setMadeIn := func(id string) {
		t.Helper()
		if _, err := db.Table("mcp_keys").Update(client.Context(), db.Values{"made_in": id}); err != nil {
			t.Fatal(err)
		}
	}
	setMadeIn("north")
	wantStatus(t, client, key, http.StatusForbidden, "in a workspace that is not theirs")
	// Made before the panel had workspaces: it would read the user's first.
	setMadeIn("")
	wantStatus(t, client, key, http.StatusForbidden, "of no workspace")

	// And the other way round, in a panel that has none any more.
	client = newApp(t, plugin())
	key = makeKey(t, signedIn(t, client, ada), "Laptop")
	setMadeIn("south")
	wantStatus(t, client, key, http.StatusForbidden, "of a workspace in a panel without")
}

// Only a key opens the server: not a browser signed in to the panel, nor a
// page of another site that has a key.
func TestTheServerTakesAKeyAndNothingElse(t *testing.T) {
	client := newApp(t, plugin())
	b := signedIn(t, client, ada)
	key := makeKey(t, b, "Laptop")
	b.PostJSON(server, map[string]any{}).AssertStatus(http.StatusUnauthorized).
		AssertHeader("WWW-Authenticate", "Bearer").AssertHeader("Cache-Control", "no-store").AssertHeaderContains("Content-Type", "application/json")
	for name, given := range map[string]string{"wrong": "tgk_" + strings.Repeat("a", 40), "empty": "", "the prefix": "tgk_", "cut": key[:len(key)-1], "without its prefix": key[4:]} {
		wantStatus(t, client, given, http.StatusUnauthorized, name)
	}
	for _, origin := range []string{"https://elsewhere.example", "null", "https://localhost.elsewhere.example", "://"} {
		send(client, key, with("Origin", origin)).AssertStatus(http.StatusForbidden)
	}
	send(client, key, with("Origin", "http://localhost")).AssertOK()
	send(client, key, func(r *http.Request) { r.Method = http.MethodGet }).AssertStatus(http.StatusMethodNotAllowed)
	send(client, "", func(r *http.Request) { r.Method = http.MethodGet }).AssertStatus(http.StatusUnauthorized)
	// Never in the address, where a proxy's log would keep it.
	send(client, "", func(r *http.Request) { r.URL.RawQuery = "key=" + key + "&access_token=" + key }).AssertStatus(http.StatusUnauthorized)
}

// Wrong keys are counted by address, right ones by their user: a second key
// is no second share.
func TestLimits(t *testing.T) {
	client := newApp(t, plugin()).Freeze()
	b := signedIn(t, client, ada)
	first, second := makeKey(t, b, "First"), makeKey(t, b, "Second")
	others := makeKey(t, signedIn(t, client, bo), "Bo's")

	there := func(r *http.Request) { r.RemoteAddr = "203.0.113.7:4000" }
	for i := range 30 {
		if got := send(client, "tgk_wrong"+strconv.Itoa(i), there).Status; got != http.StatusUnauthorized {
			t.Fatalf("wrong key %d: %d, want 401", i, got)
		}
	}
	send(client, "tgk_wrong", there).AssertStatus(http.StatusTooManyRequests).AssertHeader("Retry-After", "2")
	wantStatus(t, client, "tgk_wrong", http.StatusUnauthorized, "a wrong key from another address")
	send(client, first, there).AssertOK()

	for range 119 {
		status(t, client, first)
	}
	wantStatus(t, client, first, http.StatusTooManyRequests, "past the user's limit")
	wantStatus(t, client, second, http.StatusTooManyRequests, "another key of theirs")
	wantStatus(t, client, others, http.StatusOK, "a key of another user")
}

func TestLastUsedIsNotedOnceAMinute(t *testing.T) {
	client := newApp(t, plugin()).Freeze()
	key := makeKey(t, signedIn(t, client, ada), "Laptop")
	used := func() *time.Time {
		t.Helper()
		k, err := db.Table("mcp_keys").First[storedKey](client.Context())
		if err != nil {
			t.Fatal(err)
		}
		return k.LastUsedAt
	}
	if used() != nil {
		t.Error("a new key was used already")
	}
	status(t, client, key)
	first := used()
	if first == nil {
		t.Fatal("the use was not noted")
	}
	client.Travel(30 * time.Second)
	status(t, client, key)
	if got := used(); !got.Equal(*first) {
		t.Errorf("noted again after 30 seconds: %v, then %v", first, got)
	}
	client.Travel(time.Minute)
	status(t, client, key)
	if got := used(); !got.After(*first) {
		t.Errorf("not noted after a minute: %v", got)
	}
}

func TestWhatTheAppDoesNotStartWith(t *testing.T) {
	for want, p := range map[string]*mcp.Plugin[User]{
		"name what assistants may read":        mcp.New[User](),
		`the panel has no resource "visitors"`: mcp.New[User]().Resources("visits", "visitors"),
		"holds the keys themselves":            mcp.New[User]().Resources("ai-access"),
		"Users needs a finder":                 plugin().Users(nil),
	} {
		_, err := laravel.New(options(p))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("the app's start = %v, want an error with %q", err, want)
		}
	}
}

// One request is one message. A batch, which the protocol dropped in 2025,
// would run any number of calls and be counted once.
func TestABatchIsRefused(t *testing.T) {
	client := newApp(t, plugin())
	key := makeKey(t, signedIn(t, client, ada), "Batch")
	body := func(s string) func(*http.Request) {
		return func(r *http.Request) { r.Body, r.ContentLength = io.NopCloser(strings.NewReader(s)), int64(len(s)) }
	}
	for _, s := range []string{"[" + message + "," + message + "]", " \r\n\t[" + message + "]", "[]"} {
		if got := send(client, key, body(s)).Status; got != http.StatusBadRequest {
			t.Errorf("%.40q: %d, want 400", s, got)
		}
	}
	for _, s := range []string{message, "\n  " + message} {
		if got := send(client, key, body(s)).Status; got != http.StatusOK {
			t.Errorf("one message, %.40q: %d", s, got)
		}
	}
}

// The activity log says that a key was made, and what it was called to its
// owner and the super role only.
func TestTheLogKeepsAKeysNameToItsOwner(t *testing.T) {
	client := newApp(t, plugin(), roles)
	boss, clerk := signedIn(t, client, ada), signedIn(t, client, bo)
	makeKey(t, boss, "Laptop of the boss")
	makeKey(t, clerk, "Phone of the clerk")
	boss.GetJSON("/admin/api/activity").AssertOK().AssertSee("Laptop of the boss").AssertSee("Phone of the clerk")
	clerk.GetJSON("/admin/api/activity").AssertOK().AssertSee("new_key").AssertSee("Phone of the clerk").AssertDontSee("Laptop of the boss")
}
