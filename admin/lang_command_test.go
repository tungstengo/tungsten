package admin_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/page"
)

func readLang(t *testing.T, base, name string) (string, map[string]any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(base, "lang", name))
	if err != nil {
		t.Fatal(err)
	}
	lines := map[string]any{}
	if err := json.Unmarshal(data, &lines); err != nil {
		t.Fatal(err)
	}
	return string(data), lines
}

// Every text the panel's answers carry is in the file after one command, and
// a file with them all translated leaves none in English.
func TestLangCommandFindsEveryLabel(t *testing.T) {
	base := t.TempDir()
	client := spokenAppIn(t, base)
	client.Command("admin:lang tr").AssertSuccessful().
		AssertErrorOutputContains("labels to lang/tr.json").
		AssertOutputContains("Still to translate: ").
		AssertOutputContains("Translations: lang.Files")

	_, lines := readLang(t, base, "tr.json")
	for _, path := range spokenPaths(t, client) {
		for _, text := range spoken(t, client, path) {
			if line, there := lines[text]; !there || line != "" {
				t.Errorf("%s says %q, which the file does not ask for", path, text)
			}
		}
	}
	// A column without a Label is named after its field, here on the profile.
	for _, text := range []string{"Email", "en your name", "en account"} {
		if _, there := lines[text]; !there {
			t.Errorf("the file lacks %q", text)
		}
	}
	// Names the panel goes by are not texts.
	for _, name := range []string{"default", "city", "send", "companies", "a", ""} {
		if _, there := lines[name]; there {
			t.Errorf("the file asks for %q, which nobody reads", name)
		}
	}
}

func TestLangCommandKeepsWhatIsTranslated(t *testing.T) {
	base := t.TempDir()
	client := spokenAppIn(t, base)
	if err := os.MkdirAll(filepath.Join(base, "lang"), 0o755); err != nil {
		t.Fatal(err)
	}
	own := `{"en name": "Ad <b>", ":count cars": {"one": ":count araba", "other": ":count araba"}, "Hello": "Merhaba"}`
	if err := os.WriteFile(filepath.Join(base, "lang", "pt_BR.json"), []byte(own), 0o644); err != nil {
		t.Fatal(err)
	}

	// The app embeds its files under a name of its own.
	if err := os.WriteFile(filepath.Join(base, "lang", "texts.go"), []byte("package lang\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	client.Command("admin:lang pt-br").AssertSuccessful().AssertErrorOutputContains("lang/pt_BR.json")
	first, lines := readLang(t, base, "pt_BR.json")
	if lines["en name"] != "Ad <b>" || lines["Hello"] != "Merhaba" || !strings.Contains(first, `"Ad <b>"`) {
		t.Errorf("a translation changed: %s", first)
	}
	if cars, ok := lines[":count cars"].(map[string]any); !ok || cars["one"] != ":count araba" {
		t.Errorf("a plural changed: %v", lines[":count cars"])
	}

	if _, err := os.Stat(filepath.Join(base, "lang", "lang.go")); err == nil {
		t.Error("a second Go file was made beside the app's own")
	}

	// A second run finds nothing to add, and neither does it after Laravel's
	// own command wrote to the file.
	client.Command("admin:lang pt_BR").AssertSuccessful().AssertErrorOutputContains("has all of the panel's")
	if again, _ := readLang(t, base, "pt_BR.json"); again != first {
		t.Errorf("the second run changed the file:\n%s", again)
	}
	client.Command("lang:publish pt_BR").AssertSuccessful()
	both, published := readLang(t, base, "pt_BR.json")
	if len(published) <= len(lines) {
		t.Fatal("lang:publish added nothing: the test compares nothing")
	}
	without := strings.Replace(both, "    \"en name\": \"Ad <b>\",\n", "", 1)
	if without == both {
		t.Fatalf("no line for \"en name\" in %s", both)
	}
	if err := os.WriteFile(filepath.Join(base, "lang", "pt_BR.json"), []byte(without), 0o644); err != nil {
		t.Fatal(err)
	}
	client.Command("admin:lang pt_BR").AssertSuccessful().AssertErrorOutputContains("Added 1 of")
	if ours, _ := readLang(t, base, "pt_BR.json"); ours != strings.Replace(both, `"Ad <b>"`, `""`, 1) {
		t.Errorf("the panel's command orders the file differently from Laravel's:\n%s\nwant\n%s", ours, both)
	}
}

// words is a package that brings translations, as the official plugins do.
type words map[string]string

func (words) Name() string { return "words" }

func (w words) Register(r *admin.Registry) error {
	files := fstest.MapFS{}
	for file, data := range w {
		files[file] = &fstest.MapFile{Data: []byte(data)}
	}
	r.App().Translations(files)
	return nil
}

// A label a plugin brings in the language is not for the app to translate;
// one it has only in the app's fallback language is.
func TestLangCommandLeavesOutWhatAPluginBrings(t *testing.T) {
	base := t.TempDir()
	client := laraveltest.New(t, laravel.Options{
		Drivers: testDrivers, Migrations: testMigrations,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = allow
			c.Resources = []admin.Resource{Companies{}, Categories{}}
			c.Pages = []page.Page{page.New("queue", "Queue"), page.New("shelf", "Shelf")}
			c.Plugins = []admin.Plugin{words{"tr.json": `{"Queue": "Kuyruk"}`, "de.json": `{"Shelf": "Regal"}`}}
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL(), "APP_BASE_PATH": base, "APP_FALLBACK_LOCALE": "de"}), resetIDs, laraveltest.RefreshDatabase)

	client.Command("admin:lang tr").AssertSuccessful()
	_, lines := readLang(t, base, "tr.json")
	if _, there := lines["Queue"]; there {
		t.Error("the file asks for a label the plugin has in Turkish")
	}
	if line, there := lines["Shelf"]; !there || line != "" {
		t.Error("the file lacks a label the plugin has in German alone")
	}
	client.Command("admin:lang de").AssertSuccessful()
	_, lines = readLang(t, base, "de.json")
	if _, there := lines["Shelf"]; there {
		t.Error("the file asks for a label the plugin has in German, the fallback")
	}
}

func TestLangCommandLeavesABrokenFileAlone(t *testing.T) {
	base := t.TempDir()
	client := spokenAppIn(t, base)
	client.Command("admin:lang ../tr").AssertFailed()
	client.Command("admin:lang tr").AssertSuccessful()

	path := filepath.Join(base, "lang", "tr.json")
	broken := `{"en name": "Ad",}`
	if err := os.WriteFile(path, []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	client.Command("admin:lang tr").AssertFailed()
	if data, _ := os.ReadFile(path); string(data) != broken {
		t.Errorf("a file that is not valid was written over: %s", data)
	}
}
