package admin_test

import (
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// paperCompanies keep a scan, a contract and photos to themselves. A clerk
// sees İzmir's companies and may change none.
type paperCompanies struct{ admin.Base[Company] }

func (paperCompanies) Meta() admin.Meta { return admin.Meta{Slug: "companies", SoftDeletes: true} }

func (paperCompanies) Table() []column.Column {
	return []column.Column{column.Text("name").Searchable(), column.Image("logo"), column.Media("photos")}
}

func (paperCompanies) Form() []field.Field {
	return []field.Field{
		field.Text("name"), field.Text("city"), field.File("logo").Image().Private(),
		field.File("brochure").Private(), field.Media("photos").Image().Multiple(3).Private(),
	}
}

func (paperCompanies) Query(r *web.Request, q *model.Builder[Company]) *model.Builder[Company] {
	if manages(r) {
		return q
	}
	return q.WhereEq("city", "İzmir")
}

func (paperCompanies) Can(r *web.Request, op admin.Op, _ *Company) error {
	return auth.Allow(manages(r) || op == admin.OpView)
}

func newPaperApp(t *testing.T) (guest, manager, clerk *laraveltest.Client) {
	t.Helper()
	guest = newAuthApp(t, func(c *admin.Config) {
		c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
		c.Resources = []admin.Resource{paperCompanies{}}
	})
	users, err := model.Query[User]().OrderBy("id").Get(guest.Context())
	if err != nil {
		t.Fatal(err)
	}
	return guest, guest.ActingAs(&users[0]), guest.ActingAs(&users[1])
}

// sendTo uploads a file for a field and returns its path and address.
func sendTo(t *testing.T, c *laraveltest.Client, name string, file webtest.File) (path, address string) {
	t.Helper()
	res := c.Upload("/admin/api/upload?resource=companies&field="+name, nil, file).AssertCreated()
	return jsonField(t, res, "path"), jsonField(t, res, "url")
}

func TestAPrivateFileOpensForWhoMaySeeItsRecord(t *testing.T) {
	guest, manager, clerk := newPaperApp(t)
	logo, preview := sendTo(t, manager, "logo", webtest.FakeImage("file", "id.png", 40, 40))
	contract, _ := sendTo(t, manager, "brochure", webtest.File{Field: "file", Name: "contract.pdf", Content: []byte("%PDF-1.4 secret")})
	photo, _ := sendTo(t, manager, "photos", webtest.FakeImage("file", "leak.png", 1600, 900))

	// On the private disk only; the form's preview is its uploader's.
	guest.Disk("local").AssertExists(logo).AssertExists(contract)
	guest.Disk("public").AssertMissing(logo).AssertMissing(contract)
	manager.Get(preview).AssertOK().AssertHeader("Content-Type", "image/png").AssertHeader("Cache-Control", "no-store").
		AssertHeader("Content-Security-Policy", "sandbox; default-src 'none'").AssertHeader("X-Content-Type-Options", "nosniff")
	clerk.Get(preview).AssertNotFound()
	guest.GetJSON(preview).AssertUnauthorized()

	save := func(name, city string, more map[string]any) string {
		values := map[string]any{"name": name, "city": city}
		for k, v := range more {
			values[k] = v
		}
		return strconv.FormatInt(jsonID(t, manager.PostJSON("/admin/api/r/companies", values).AssertCreated()), 10)
	}
	ours := save("Ours", "İzmir", map[string]any{"logo": logo, "brochure": contract, "photos": []any{map[string]any{"path": photo, "name": "leak.png"}}})
	theirs := save("Theirs", "Ankara", nil)

	// Saved, a file is its record's: the preview's address is over.
	manager.Get(preview).AssertNotFound()

	// Every address the panel gives for the record's files opens for who
	// sees the record, in the list as on its page and in the search.
	addresses := func(c *laraveltest.Client, path string) []string {
		var out []string
		var walk func(v any)
		walk = func(v any) {
			switch v := v.(type) {
			case string:
				if strings.Contains(v, "/api/files/") {
					out = append(out, v)
				} else if strings.Contains(v, "/storage/") {
					t.Errorf("%s gives a public address: %s", path, v)
				}
			case []any:
				for _, x := range v {
					walk(x)
				}
			case map[string]any:
				for _, x := range v {
					walk(x)
				}
			}
		}
		var body any
		if err := json.Unmarshal([]byte(c.GetJSON(path).AssertOK().Body), &body); err != nil {
			t.Fatalf("%s: %v: %.300s", path, err, c.GetJSON(path).Body)
		}
		walk(body)
		return out
	}
	all := map[string]bool{}
	for path, want := range map[string]int{ // the photo has a thumb and a preview too
		"/admin/api/r/companies": 4, "/admin/api/view/companies/" + ours: 4, "/admin/api/search?q=Ours": 1, "/admin/api/dashboard": 4,
	} {
		for _, c := range []*laraveltest.Client{manager, clerk} {
			got := addresses(c, path)
			if len(got) != want {
				t.Errorf("%s gives %d addresses, want %d: %v", path, len(got), want, got)
			}
			for _, a := range got {
				all[a] = true
			}
		}
	}
	form := addresses(manager, "/admin/api/r/companies/"+ours) // the logo, the contract and the photo's three
	if len(form) != 5 {
		t.Errorf("the form gives %d addresses: %v", len(form), form)
	}
	for a := range all {
		manager.Get(a).AssertOK()
		clerk.Get(a).AssertOK().AssertHeader("Content-Type", "image/png")
		guest.GetJSON(a).AssertUnauthorized()
		// The same file through another record, and another file through this one.
		manager.Get(strings.Replace(a, "record="+ours, "record="+theirs, 1)).AssertNotFound()
	}

	// The contract is in the form alone, so it is for who may edit; it is
	// offered as a download.
	of := func(field, record, path string) string {
		return "/admin/api/files/companies/" + field + "?" + url.Values{"record": {record}, "path": {path}}.Encode()
	}
	manager.Get(of("brochure", ours, contract)).AssertOK().AssertSee("secret").AssertHeaderContains("Content-Disposition", "attachment")
	clerk.Get(of("brochure", ours, contract)).AssertForbidden()
	for _, bad := range []string{
		of("logo", ours, contract), of("name", ours, logo), of("logo", ours, "../.env"), of("logo", ours, "admin/companies/x.png"),
		of("logo", "99", logo), of("logo", "x", logo), of("photos", ours, logo), "/admin/api/files/nope/logo?record=1&path=" + logo,
	} {
		manager.Get(bad).AssertNotFound()
	}

	// In the trash it is still the record's; moved out of the clerk's reach,
	// the address they kept opens nothing.
	manager.DeleteJSON("/admin/api/r/companies/" + ours).AssertSuccessful()
	manager.Get(of("logo", ours, logo)).AssertOK()
	manager.PostJSON("/admin/api/r/companies/actions/restore", map[string]any{"ids": []any{ours}}).AssertOK()
	clerk.Get(of("logo", ours, logo)).AssertOK()
	manager.PatchJSON("/admin/api/r/companies/"+ours, map[string]any{"city": "Ankara"}).AssertOK()
	clerk.Get(of("logo", ours, logo)).AssertNotFound()
	manager.Get(of("logo", ours, logo)).AssertOK()

	// The app sends the file itself: it has the place, and no address.
	items, err := admin.MediaOf(guest.Context(), "companies", ours, "photos")
	if err != nil || len(items) != 1 || items[0].URL != "" || items[0].Thumb != "" || items[0].Disk != "local" || items[0].Path != photo {
		t.Errorf("MediaOf = %+v, %v", items, err)
	}
}

type privateWrong struct {
	admin.Base[Company]
	f field.Field
}

func (privateWrong) Meta() admin.Meta       { return admin.Meta{Slug: "companies"} }
func (privateWrong) Table() []column.Column { return []column.Column{column.Text("name")} }
func (w privateWrong) Form() []field.Field  { return []field.Field{w.f} }
func startWith(f field.Field) error {
	_, err := laravel.New(laravel.Options{Packages: []laravel.Package{admin.New(func(c *admin.Config) {
		c.Resources = []admin.Resource{privateWrong{f: f}}
	})}})
	return err
}

func TestPrivateThatWouldNotBeIsRefusedAtStartup(t *testing.T) {
	for want, f := range map[string]field.Field{
		"for File and Media fields": field.Text("name").Private(),
		"files anyone may open":     field.File("logo").Private().Disk("public"),
	} {
		if err := startWith(f); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("startup error = %v, want one that says %q", err, want)
		}
	}
	for _, f := range []field.Field{field.File("logo").Private(), field.File("logo").Disk("public").Private(), field.Media("x").Disk("s3").Private()} {
		if err := startWith(f); err != nil && strings.Contains(err.Error(), "Private") {
			t.Errorf("startup error = %v", err)
		}
	}
}

// ownPapers are each user's own, to see and to change.
type ownPapers struct{ paperCompanies }

func (ownPapers) Query(r *web.Request, q *model.Builder[Company]) *model.Builder[Company] {
	return q.WhereEq("city", "of "+auth.ID(r))
}
func (ownPapers) Can(*web.Request, admin.Op, *Company) error { return nil }

// A private file is one record's: who uploaded it cannot put it in a second
// one, and so go on opening it once the first is no longer theirs to see.
func TestAPrivateFileGoesInOneRecord(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) {
		c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
		c.Resources = []admin.Resource{ownPapers{}}
	})
	users, err := model.Query[User]().OrderBy("id").Get(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	clerk, mine := client.ActingAs(&users[1]), "of "+strconv.FormatInt(users[1].ID, 10)
	const list = "/admin/api/r/companies"
	contract, _ := sendTo(t, clerk, "brochure", webtest.File{Field: "file", Name: "contract.pdf", Content: []byte("%PDF-1.4 secret")})
	id := jsonID(t, clerk.PostJSON(list, map[string]any{"name": "First", "city": mine, "brochure": contract}).AssertCreated())
	// The record keeps it through its own edits.
	clerk.PatchJSON(recordURL("companies", id), map[string]any{"name": "Renamed", "brochure": contract}).AssertOK()

	clerk.PostJSON(list, map[string]any{"name": "Second", "city": mine, "brochure": contract}).
		AssertUnprocessable().AssertJSONPath("errors.brochure.0.rule", "file_path")
	other := jsonID(t, clerk.PostJSON(list, map[string]any{"name": "Third", "city": mine}).AssertCreated())
	clerk.PatchJSON(recordURL("companies", other), map[string]any{"brochure": contract}).AssertUnprocessable()

	// A save that is refused has not used it up.
	fresh, _ := sendTo(t, clerk, "brochure", webtest.File{Field: "file", Name: "b.pdf", Content: []byte("%PDF-1.4 b")})
	clerk.PatchJSON(recordURL("companies", other), map[string]any{"brochure": fresh, "logo": "../x"}).AssertUnprocessable()
	clerk.PatchJSON(recordURL("companies", other), map[string]any{"brochure": fresh}).AssertOK()
}

// slowPapers and slowCategories hold a save between the check of its file and
// its transaction: the category is looked up after the file.
type slowPapers struct{ ownPapers }

func (slowPapers) Form() []field.Field {
	return append(ownPapers{}.Form(), field.BelongsTo("category_id", "categories"))
}

type slowCategories struct {
	Categories
	hold             *atomic.Bool
	arrived, release chan struct{}
}

func (s slowCategories) Query(r *web.Request, q *model.Builder[Category]) *model.Builder[Category] {
	if r.Method == "POST" && s.hold.CompareAndSwap(true, false) {
		close(s.arrived)
		<-s.release
	}
	return q
}

// Two saves at once both find the file free when their forms are checked: one
// of them has it, and the other hears so. Its thumbnails are the first one's.
func TestAnUploadGoesInOneRecordWhenTwoAreSavedAtOnce(t *testing.T) {
	const list = "/admin/api/r/companies"
	for _, name := range []string{"brochure", "photos"} {
		t.Run(name, func(t *testing.T) {
			slow := slowCategories{hold: &atomic.Bool{}, arrived: make(chan struct{}), release: make(chan struct{})}
			client := newAuthApp(t, func(c *admin.Config) {
				c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[User](r) != nil) }
				c.Resources = []admin.Resource{slowPapers{}, slow}
			})
			cafe := category(t, client, "Cafe")
			users, err := model.Query[User]().OrderBy("id").Get(client.Context())
			if err != nil {
				t.Fatal(err)
			}
			clerk, mine := client.ActingAs(&users[1]), "of "+strconv.FormatInt(users[1].ID, 10)

			file, _ := sendTo(t, clerk, name, webtest.FakeImage("file", "a.png", 1600, 900))
			body := map[string]any{"name": "A", "city": mine, "category_id": cafe, name: file}
			table, column := "companies", "brochure"
			if name == "photos" {
				body[name] = []any{map[string]any{"path": file}}
				table, column = "admin_media", "path"
			}
			slow.hold.Store(true)
			var held *webtest.Response
			var wg sync.WaitGroup
			wg.Go(func() { held = clerk.PostJSON(list, body) })
			<-slow.arrived
			id := jsonID(t, clerk.PostJSON(list, body).AssertCreated())
			close(slow.release)
			wg.Wait()

			held.AssertUnprocessable().AssertJSONPath("errors."+name+".0.rule", "file_path")
			if n, err := db.Table(table).WhereEq(column, file).Count(client.Context()); err != nil || n != 1 {
				t.Errorf("%d records hold the file, want 1 (%v)", n, err)
			}
			client.AssertDatabaseCount("companies", 1)
			if name == "photos" {
				items, err := admin.MediaOf(client.Context(), "companies", id, "photos")
				if err != nil || len(items) != 1 {
					t.Fatalf("media = %v, %v", items, err)
				}
				conversions, err := db.Table("admin_media").Value[string](client.Context(), "conversions")
				if err != nil {
					t.Fatal(err)
				}
				var copies map[string]string
				if err := json.Unmarshal([]byte(conversions), &copies); err != nil || len(copies) == 0 {
					t.Fatalf("thumbnails = %s, %v", conversions, err)
				}
				for _, path := range copies {
					client.Disk("local").AssertExists(path)
				}
			}
			// The one that has it goes on being saved with it.
			kept := map[string]any{"name": "B", name: file}
			if name == "photos" {
				rows, err := db.Table("admin_media").Pluck[int64](client.Context(), "id")
				if err != nil {
					t.Fatal(err)
				}
				kept[name] = []any{map[string]any{"id": rows[0]}}
			}
			clerk.PatchJSON(recordURL("companies", id), kept).AssertOK()
		})
	}
}
