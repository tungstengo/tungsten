package mcp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"

	"github.com/tungstengo/tungsten/plugins/mcp"
)

// An app with a hotel's visits: Ada runs it, Bo works there, Cem may not
// use its panel.

type User struct {
	ID       int64
	Name     string
	Email    string
	Password string
	// Role is "boss", "clerk" or "".
	Role      string
	Suspended bool
}

func (u User) AuthIdentifier() string  { return strconv.FormatInt(u.ID, 10) }
func (u User) AuthPassword() string    { return u.Password }
func (User) AuthRememberToken() string { return "" }

type Visit struct {
	ID      int64      `json:"id"`
	Guest   string     `json:"guest"`
	Phone   string     `json:"phone"`
	House   string     `json:"house"`
	State   string     `json:"state"`
	Arrives *time.Time `json:"arrives"`
	Owes    int64      `json:"owes"`
	Notes   string     `json:"notes"`
	HostID  *int64     `json:"host_id"`
	Private bool       `json:"private"`
}

type Visits struct{ admin.Base[Visit] }

func (Visits) Meta() admin.Meta { return admin.Meta{Slug: "visits", Label: "Visits"} }
func (Visits) Table() []column.Column {
	return []column.Column{
		column.Text("guest").Label("Guest").Searchable(),
		column.Text("phone").VisibleTo(isBoss),
		column.Badge("state").Map(map[any]string{"in": "Staying", "due": "Expected"}),
		column.Date("arrives"),
		column.Money("owes").Currency("EUR"),
		column.Text("notes"),
		column.BelongsTo("host_id", "users").Display("name"),
	}
}
func (Visits) Detail() []column.Column {
	return []column.Column{column.Section("Stay"), column.Text("guest"), column.Text("phone").VisibleTo(isBoss), column.Text("house"), column.Text("notes"), column.BelongsTo("host_id", "users").Display("name")}
}

// Query keeps the private visits to the boss.
func (Visits) Query(r *web.Request, q *model.Builder[Visit]) *model.Builder[Visit] {
	if isBoss(r) {
		return q
	}
	return q.WhereEq("private", false)
}

func isBoss(r *web.Request) bool { return auth.User[User](r).Role == "boss" }

type Users struct{ admin.Base[User] }

func (Users) Meta() admin.Meta       { return admin.Meta{Slug: "users", Label: "Users"} }
func (Users) Table() []column.Column { return []column.Column{column.Text("name")} }

const (
	ada = "ada@example.com"
	bo  = "bo@example.com"
	cem = "cem@example.com"

	server  = "/admin/plugins/mcp/server"
	keys    = "/admin/api/r/ai-access"
	newKey  = keys + "/actions/new_key"
	revoke  = keys + "/actions/revoke"
	message = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_resources","arguments":{}}}`
)

func plugin() *mcp.Plugin[User] { return mcp.New[User]().Resources("visits") }

// reported is what the last app's error log was told.
var reported []string

func options(p *mcp.Plugin[User], configure ...func(*admin.Config)) laravel.Options {
	return laravel.Options{
		Drivers: drivers,
		Errors:  web.Errors{Report: func(_ context.Context, err error) { reported = append(reported, err.Error()) }},
		Migrations: []db.Migration{{Name: "0001_create_tables", Run: func(ctx context.Context) error {
			if err := schema.Create(ctx, "users", func(t *schema.Blueprint) {
				t.ID()
				t.String("name")
				t.String("email").Unique()
				t.String("password")
				t.String("role")
				t.Boolean("suspended")
			}); err != nil {
				return err
			}
			return schema.Create(ctx, "visits", func(t *schema.Blueprint) {
				t.ID()
				for _, name := range []string{"guest", "phone", "house", "state"} {
					t.String(name)
				}
				t.Timestamp("arrives").Nullable()
				t.BigInteger("owes")
				t.Text("notes")
				t.BigInteger("host_id").Nullable()
				t.Boolean("private")
			})
		}}},
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[User]{}) },
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(r *web.Request) error {
				u := auth.User[User](r)
				return auth.Allow(u != nil && u.Role != "")
			}
			c.User = func(r *web.Request) admin.UserInfo {
				u := auth.User[User](r)
				return admin.UserInfo{Name: u.Name, Email: u.Email}
			}
			c.Resources = []admin.Resource{Visits{}, Users{}}
			c.Plugins = []admin.Plugin{p}
			c.ActivityLog = true
			for _, f := range configure {
				f(c)
			}
		})},
	}
}

func newApp(t *testing.T, p *mcp.Plugin[User], configure ...func(*admin.Config)) *laraveltest.Client {
	t.Helper()
	return start(t, options(p, configure...))
}

// start is newApp for options a test has changed.
func start(t *testing.T, o laravel.Options) *laraveltest.Client {
	t.Helper()
	reported = nil
	client := laraveltest.New(t, o, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabase(t), "SESSION_DRIVER": "memory", "BCRYPT_ROUNDS": "4"}), laraveltest.RefreshDatabase)
	hashed, err := hash.Make(client.Context(), "password")
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range []User{
		{Name: "Ada", Email: ada, Role: "boss"},
		{Name: "Bo", Email: bo, Role: "clerk"},
		{Name: "Cem", Email: cem},
	} {
		u.Password = hashed
		if err := model.Create(client.Context(), &u); err != nil {
			t.Fatal(err)
		}
	}
	return client
}

// signedIn is a browser of its own in which email has signed in.
func signedIn(t *testing.T, client *laraveltest.Client, email string) *laraveltest.Client {
	t.Helper()
	b := client.NewBrowser()
	b.PostJSON("/admin/api/login", map[string]any{"email": email, "password": "password"}).AssertOK()
	return b
}

func form(name string) map[string]any {
	return map[string]any{"values": map[string]any{"name": name, "days": "30", "password": "password"}}
}

// makeKey makes a key in b and gives it.
func makeKey(t *testing.T, b *laraveltest.Client, name string) string {
	t.Helper()
	var out struct{ Reveal, Note string }
	decode(t, b.PostJSON(newKey, form(name)).AssertOK().Body, &out)
	if !strings.HasPrefix(out.Reveal, "tgk_") || len(out.Reveal) < 40 {
		t.Fatalf("the key = %q, want a long one that starts with tgk_", out.Reveal)
	}
	if !strings.HasSuffix(out.Note, " http://example.com"+server) {
		t.Fatalf("under the key: %q, want the server's address", out.Note)
	}
	return out.Reveal
}

func decode(t *testing.T, body string, into any) {
	t.Helper()
	if err := json.Unmarshal([]byte(body), into); err != nil {
		t.Fatalf("%v in %s", err, body)
	}
}

// send sends the server a message as an assistant does: with a key, and
// without a cookie.
func send(client *laraveltest.Client, key string, change ...func(*http.Request)) *webtest.Response {
	r := httptest.NewRequest(http.MethodPost, "http://localhost"+server, strings.NewReader(message))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	if key != "" {
		r.Header.Set("Authorization", "Bearer "+key)
	}
	for _, c := range change {
		c(r)
	}
	return client.NewBrowser().Do(r)
}

func with(header, value string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set(header, value) }
}

// status is how the server answers a message sent with key.
func status(t *testing.T, client *laraveltest.Client, key string) int {
	t.Helper()
	return send(client, key).Status
}

func wantStatus(t *testing.T, client *laraveltest.Client, key string, want int, when string) {
	t.Helper()
	if got := status(t, client, key); got != want {
		t.Errorf("%s: the server answered %d, want %d", when, got, want)
	}
}

func update(t *testing.T, client *laraveltest.Client, email string, values db.Values) {
	t.Helper()
	if _, err := model.Query[User]().WhereEq("email", email).Update(client.Context(), values); err != nil {
		t.Fatal(err)
	}
}

// through sends an MCP client's requests to the test's app.
type through struct {
	client *laraveltest.Client
	key    string
}

func (th through) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+th.key)
	res := th.client.Do(r)
	w := httptest.NewRecorder()
	for k, v := range res.Header {
		w.Header()[k] = v
	}
	w.WriteHeader(res.Status)
	_, _ = w.Write([]byte(res.Body))
	return w.Result(), nil
}

// connect is the official MCP client, signed in with key.
func connect(t *testing.T, client *laraveltest.Client, key string) *sdk.ClientSession {
	t.Helper()
	c := sdk.NewClient(&sdk.Implementation{Name: "probe", Version: "1"}, nil)
	s, err := c.Connect(client.Context(), &sdk.StreamableClientTransport{
		Endpoint: "http://localhost" + server, MaxRetries: -1,
		HTTPClient: &http.Client{Transport: through{client.NewBrowser(), key}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// call runs a tool and gives its answer.
func call(t *testing.T, s *sdk.ClientSession, tool string, args any) string {
	t.Helper()
	res, err := s.CallTool(t.Context(), &sdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, c := range res.Content {
		if text, ok := c.(*sdk.TextContent); ok {
			out.WriteString(text.Text)
		}
	}
	return out.String()
}
