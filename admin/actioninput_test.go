package admin_test

import (
	"fmt"
	"html"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/page"
)

// Askers has actions whose handlers read and refuse what the form gave.
type Askers struct{ Categories }

func (Askers) Meta() admin.Meta {
	return admin.Meta{Slug: "categories", Label: "Categories", Icon: "bed-double"}
}

func readBack(_ *web.Request, in action.Input) (action.Result, error) {
	day, ok := in.Values.Time("day")
	if !ok {
		return action.Result{}, action.Invalid("day", "Pick a day, please.")
	}
	if day.Year() < 2000 {
		return action.Result{}, action.Invalid("elsewhere", "Not that long ago.")
	}
	at, hasTime := in.Values.Time("at")
	return action.Message("%s %v %v %v", day.Format(time.RFC3339), at.IsZero(), hasTime, in.Values["fee"]), nil
}

func (Askers) Actions() []action.Action {
	fields := []field.Field{field.Date("day"), field.DateTime("at"), field.Money("fee").Currency("EUR")}
	return []action.Action{
		action.Header("ask", "Ask").Form(fields...).Handle(readBack),
		action.Row("ask_row", "Ask").Form(fields...).Handle(readBack),
	}
}

func askApp(t *testing.T, resources ...admin.Resource) *laraveltest.Client {
	t.Helper()
	return laraveltest.New(t, laravel.Options{
		Drivers: testDrivers, Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.Brand, c.Color = "the Harbour & Co", "#0e7c66"
			c.CanAccess = allow
			c.Resources = resources
			c.Pages = []page.Page{page.New("ask", "Ask").Icon("no-such-icon").Blocks(page.Form("ask", "Ask", readBack).With(field.Date("day")))}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), laraveltest.FakeDisk("public"), resetIDs, laraveltest.RefreshDatabase)
}

// A Date and a DateTime reach the handler as times and Money as cents, and
// what it refuses with Invalid is an error of that field: in the list's
// action, on a row and in a page's form alike.
func TestAnActionReadsAndRefusesItsForm(t *testing.T) {
	client := askApp(t, Askers{}, Companies{})
	cat := Category{Name: "One"}
	if err := model.Create(client.Context(), &cat); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		path string
		body func(map[string]any) map[string]any
	}{
		"header": {"/admin/api/r/categories/actions/ask", func(v map[string]any) map[string]any { return map[string]any{"values": v} }},
		"row":    {"/admin/api/r/categories/actions/ask_row", func(v map[string]any) map[string]any { return map[string]any{"ids": []any{cat.ID}, "values": v} }},
		"page":   {"/admin/api/pages/ask/forms/ask", func(v map[string]any) map[string]any { return v }},
	} {
		client.PostJSON(c.path, c.body(map[string]any{})).AssertStatus(422).
			AssertJSONPath("errors.day.0.rule", "message").AssertJSONPath("errors.day.0.value", "Pick a day, please.")
		// A field the form does not have: the words are not lost.
		client.PostJSON(c.path, c.body(map[string]any{"day": "1999-12-31"})).AssertForbidden().AssertSee("Not that long ago.")
		got := client.PostJSON(c.path, c.body(map[string]any{"day": "2027-03-09"})).AssertOK()
		if name != "page" {
			got.AssertJSONPath("message", "2027-03-09T00:00:00Z true false <nil>")
			client.PostJSON(c.path, c.body(map[string]any{"day": "2027-03-09", "at": "2027-03-09T10:30:00Z", "fee": "12.50"})).AssertOK().
				AssertJSONPath("message", "2027-03-09T00:00:00Z false true 1250")
		}
	}
}

// The tab has an icon without the app giving one.
func TestTheTabHasAnIcon(t *testing.T) {
	client := askApp(t, Askers{}, Companies{})
	body := html.UnescapeString(client.Get("/admin").AssertOK().Body)
	icon := regexp.MustCompile(`<link rel="icon" href="(data:image/svg\+xml,[^"]+)">`).FindStringSubmatch(body)
	if icon == nil || !strings.Contains(icon[1], "%230e7c66") || !strings.Contains(icon[1], "%3ET%3C%2Ftext") {
		t.Errorf("no letter tile in the brand's colour: %v", icon)
	}
}

// admin:doctor names an icon the interface does not carry, and does not
// fail for it.
func TestDoctorNamesAnIconThatIsNotThere(t *testing.T) {
	askApp(t, Askers{}, Companies{}).Command("admin:doctor").AssertSuccessful().
		AssertErrorOutputContains(`The page "ask" has the icon "no-such-icon", which the panel does not carry`).
		AssertErrorOutputContains("match their tables")
}

// The names in Go, in the interface and in the docs are the same.
func TestTheIconNamesAgree(t *testing.T) {
	ui, err := os.ReadFile("ui/src/icons.ts")
	if err != nil {
		t.Fatal(err)
	}
	list := string(ui)[strings.Index(string(ui), "const icons"):]
	var names []string
	for _, m := range regexp.MustCompile(`(?m)^    '?([\w-]+)'?: \w+,\r?$`).FindAllStringSubmatch(list, -1) {
		names = append(names, m[1])
	}
	slices.Sort(names)
	if len(names) < 80 || !slices.Equal(names, admin.IconNames()) {
		t.Errorf("admin/icons.go and ui/src/icons.ts differ:\n%v\n%v", admin.IconNames(), names)
	}
	docs, err := os.ReadFile("../site/docs/resources.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if !strings.Contains(string(docs), fmt.Sprintf("`%s`", n)) {
			t.Errorf("site/docs/resources.md does not list %s", n)
		}
	}
}

// IconActions has one action with an icon the panel carries and one
// with an icon it does not.
type IconActions struct{ Companies }

func (IconActions) Actions() []action.Action {
	run := func(*web.Request, action.Input) (action.Result, error) { return action.Message("Done."), nil }
	return []action.Action{
		action.Row("tag", "Tag it").Icon("tag").Handle(run),
		action.Row("odd", "Odd").Icon("no-such-icon").Handle(run),
	}
}

// An action's icon reaches the menu, and admin:doctor names one the panel
// does not carry.
func TestAnActionHasAnIcon(t *testing.T) {
	client := askApp(t, Askers{}, IconActions{})
	client.GetJSON("/admin/api/schema").AssertOK().
		AssertJSONFragment(map[string]any{"name": "tag", "label": "Tag it", "icon": "tag"})
	client.Command("admin:doctor").AssertSuccessful().
		AssertErrorOutputContains(`The action "companies/odd" has the icon "no-such-icon", which the panel does not carry`)
}
