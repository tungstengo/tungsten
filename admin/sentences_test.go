package admin_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// Badges are users by their name alone: their form has no email, whose column
// is unique.
type Badges struct{ admin.Base[User] }

func (Badges) Meta() admin.Meta { return admin.Meta{Slug: "badges"} }

func (Badges) Table() []column.Column { return []column.Column{column.Text("name")} }

func (Badges) Form() []field.Field { return []field.Field{field.Text("name")} }

func newSentencesApp(t *testing.T, env map[string]string, options laravel.Options) *laraveltest.Client {
	t.Helper()
	settings := map[string]string{"DATABASE_URL": testDatabaseURL()}
	for k, v := range env {
		settings[k] = v
	}
	options.Drivers, options.Migrations = testDrivers, testMigrations
	options.Packages = []laravel.Package{admin.New(func(c *admin.Config) {
		c.CanAccess = allow
		c.Resources = []admin.Resource{Racks{}, Publishers{}, Categories{}, Badges{}}
	})}
	return laraveltest.New(t, options, laraveltest.Env(settings), resetIDs, laraveltest.RefreshDatabase)
}

// A refusal is in the language of the user it answers: the panel brings the
// translations, and the app may word one its own way.
func TestTheServersSentencesAreInTheUsersLanguage(t *testing.T) {
	const inUse = "Other records still use this one, so it cannot be deleted. Delete or move those first."
	for name, tt := range map[string]struct {
		env    map[string]string
		app    string
		picked string
		want   string
	}{
		"English":                       {picked: "en", want: inUse},
		"Turkish":                       {picked: "tr", want: "Başka kayıtlar bunu hâlâ kullanıyor, bu yüzden silinemez. Önce onları silin ya da taşıyın."},
		"a language with a region":      {picked: "pt-BR", want: "Outros registros ainda usam este, por isso ele não pode ser excluído. Exclua ou mova esses primeiro."},
		"the app's own words":           {picked: "tr", app: `{"` + inUse + `": "Önce kitapları kaldırın."}`, want: "Önce kitapları kaldırın."},
		"English where Turkish is next": {env: map[string]string{"APP_FALLBACK_LOCALE": "tr"}, picked: "en", want: inUse},
		"one the panel does not speak":  {env: map[string]string{"APP_LOCALE": "nl"}, want: inUse},
	} {
		t.Run(name, func(t *testing.T) {
			options := laravel.Options{}
			if tt.app != "" {
				options.Translations = fstest.MapFS{"tr.json": {Data: []byte(tt.app)}}
			}
			client := newSentencesApp(t, tt.env, options)
			rack := Rack{Name: "Used"}
			if err := model.Create(client.Context(), &rack); err != nil {
				t.Fatal(err)
			}
			if err := db.Table("books").Insert(client.Context(), db.Values{"rack_id": rack.ID}); err != nil {
				t.Fatal(err)
			}
			if tt.picked != "" {
				client = picking(client, tt.picked)
			}
			client.DeleteJSON(recordURL("racks", rack.ID)).AssertUnprocessable().AssertJSONPath("message", tt.want)
		})
	}
}

// A unique index on a column the form does not have names no field, so the
// message is all there is to show.
func TestAUniqueIndexOutsideTheForm(t *testing.T) {
	client := newSentencesApp(t, nil, laravel.Options{})
	client.PostJSON("/admin/api/r/badges", map[string]any{"name": "Ada"}).AssertSuccessful()
	picking(client, "tr").PostJSON("/admin/api/r/badges", map[string]any{"name": "Grace"}).AssertUnprocessable().
		AssertJSONPath("message", "Bu değerlerle bir kayıt zaten var.").AssertJSONMissingPath("errors")
}

// The refusal of a mixed selection names the action as the user's screen
// does, and at most three records.
func TestAMixedSelectionIsRefusedInTheUsersLanguage(t *testing.T) {
	client := newSentencesApp(t, nil, laravel.Options{Translations: fstest.MapFS{"tr.json": {Data: []byte(`{"Take down": "Yayından kaldır"}`)}}})
	var ids []any
	for _, name := range []string{`The "Old" Mill`, "Two", "Three", "Four", "Five"} {
		c := Company{Name: name, City: "Bursa", Published: name == "Five"}
		if err := model.Create(client.Context(), &c); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, c.ID)
	}
	const run = "/admin/api/r/companies/actions/take_down"
	client.PostJSON(run, map[string]any{"ids": ids}).AssertForbidden().
		AssertJSONPath("message", `"Take down" does not apply to 4 of the 5 selected records now: "The "Old" Mill", "Two", "Three" and 1 more. Leave them out and run it again.`)
	client = picking(client, "tr")
	client.PostJSON(run, map[string]any{"ids": ids}).AssertForbidden().
		AssertJSONPath("message", `"Yayından kaldır" şu an seçili 5 kaydın 4 tanesi için geçerli değil: "The "Old" Mill", "Two", "Three" ve 1 tane daha. Onları seçimden çıkarıp yeniden çalıştırın.`)
	client.PostJSON(run, map[string]any{"ids": ids[1:2]}).AssertForbidden().
		AssertJSONPath("message", `"Yayından kaldır" şu an "Two" için geçerli değil.`)
}

// A cut export says so in the user's language.
func TestACutExportSaysSoInTheUsersLanguage(t *testing.T) {
	defer admin.SetExportLimit(1)()
	client := newSentencesApp(t, nil, laravel.Options{})
	for _, name := range []string{"One", "Two"} {
		if err := model.Create(client.Context(), &Rack{Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	for locale, want := range map[string]string{"en": "… more than 1 rows; narrow the list", "tr": "… 1 satırdan fazla"} {
		if body := picking(client, locale).Get("/admin/api/r/racks/export").AssertOK().Body; !strings.Contains(body, want) {
			t.Errorf("the export in %s has no %q: %s", locale, want, body)
		}
	}
}

// While an app is developed an edit of its lang files shows on the next
// request, though the panel looks through the folder once for each.
func TestAnEditedTranslationShowsAtOnce(t *testing.T) {
	base := t.TempDir()
	file := filepath.Join(base, "lang", "tr.json")
	write := func(text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"Racks": "Raflar"}`)
	client := picking(newSentencesApp(t, map[string]string{"APP_DEBUG": "true", "APP_BASE_PATH": base},
		laravel.Options{Translations: os.DirFS(filepath.Dir(file))}), "tr")
	label := func(want string) {
		t.Helper()
		client.GetJSON("/admin/api/schema").AssertOK().AssertJSONPath("resources.0.label", want)
	}
	label("Raflar")
	label("Raflar")
	write(`{"Racks": "Kitap rafları"}`)
	label("Kitap rafları")
	picking(client, "en").GetJSON("/admin/api/schema").AssertOK().AssertJSONPath("resources.0.label", "Racks")
}
