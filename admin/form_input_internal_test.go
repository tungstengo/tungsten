package admin

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

var updateFormInput = flag.Bool("update-form-input", false, "write testdata/form_input.txt anew")

type (
	formThing struct {
		ID        int64
		Name      string
		Code      *string
		Count     *int64
		Ratio     *float64
		Price     *int64
		Kind      *string
		Title     *string
		CreatedAt time.Time
		UpdatedAt time.Time
	}
	formOther struct {
		ID   int64
		Name string
	}
	formThings struct{ Base[formThing] }
	formOthers struct{ Base[formOther] }
)

func (formThings) Meta() Meta             { return Meta{Slug: "things"} }
func (formThings) Table() []column.Column { return []column.Column{column.Text("name")} }
func (formThings) Form() []field.Field    { return []field.Field{field.Media("photos")} }
func (formOthers) Meta() Meta             { return Meta{Slug: "others"} }
func (formOthers) Table() []column.Column { return []column.Column{column.Text("name")} }

func createFormTables(ctx context.Context) error {
	if err := schema.Create(ctx, "form_things", func(t *schema.Blueprint) {
		t.ID()
		t.String("name")
		t.String("code").Nullable()
		t.BigInteger("count").Nullable()
		t.Double("ratio").Nullable()
		t.BigInteger("price").Nullable()
		t.String("kind").Nullable()
		t.Text("title").Nullable()
		t.Timestamps()
	}); err != nil {
		return err
	}
	if err := schema.Create(ctx, "form_others", func(t *schema.Blueprint) {
		t.ID()
		t.String("name")
	}); err != nil {
		return err
	}
	now := time.Now()
	if err := db.Table("form_others").Insert(ctx, db.Values{"name": "One"}, db.Values{"name": "Two"}); err != nil {
		return err
	}
	return db.Table("form_things").Insert(ctx,
		db.Values{"name": "Stored", "code": "taken", "count": 3, "kind": "a", "title": `{"en":"Tea","tr":"Çay"}`, "created_at": now, "updated_at": now},
		db.Values{"name": "Other", "code": "free", "count": 4, "kind": "b", "title": "Plain", "created_at": now, "updated_at": now})
}

// withForm runs do in a request to an app whose panel has the resources
// above. Their forms do not depend on the database's dialect, so this runs
// on SQLite whatever the suite runs on.
func withForm(t *testing.T, do func(p *Panel, r *web.Request)) {
	t.Helper()
	p := New(func(c *Config) {
		c.CanAccess = func(*web.Request) error { return nil }
		c.Resources = []Resource{formThings{}, formOthers{}}
		c.ContentLocales = []string{"en", "tr"}
	})
	client := laraveltest.New(t, laravel.Options{
		Drivers:    []db.Driver{sqlite.Driver},
		Migrations: []db.Migration{{Name: "create_form_tables", Run: createFormTables}},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/form-input", func(r *web.Request) *web.Response {
				do(p, r)
				return web.NoContent()
			})
		}},
		Packages: []laravel.Package{p},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "BCRYPT_ROUNDS": "4"}), laraveltest.FakeDisk("public"), laraveltest.RefreshDatabase)
	client.Get("/form-input").AssertSuccessful()
}

// formFields is a field of every type, plain and with the rules it has.
func formFields() map[string]field.Field {
	letters := []field.Option{{Value: "a", Label: "Letter A"}, {Value: "b", Label: "Letter B"}, {Value: 3, Label: "Three"}}
	return map[string]field.Field{
		"text":                  field.Text("name"),
		"text required 2-5":     field.Text("name").Required().Min(2).Max(5),
		"text regex":            field.Text("name").Regex(`^[a-z]+$`),
		"text unique":           field.Text("code").Unique("form_things", "code"),
		"text unique 6+":        field.Text("code").Unique("form_things", "code").Min(6),
		"textarea max":          field.Textarea("name").Max(5),
		"markdown":              field.Markdown("name"),
		"slug":                  field.Slug("name", "code"),
		"color":                 field.Color("name"),
		"hidden":                field.Hidden("name"),
		"email":                 field.Email("name"),
		"password min":          field.Password("name").Required().Min(3),
		"rich text max":         field.RichText("name").Max(30),
		"number":                field.Number("ratio"),
		"number whole 1-10":     field.Number("count").Required().Min(1).Max(10),
		"money":                 field.Money("price").Currency("EUR"),
		"money 1-10":            field.Money("price").Currency("EUR").Required().Min(1).Max(10),
		"toggle":                field.Toggle("name"),
		"toggle required":       field.Toggle("name").Required(),
		"date":                  field.Date("name"),
		"datetime required":     field.DateTime("name").Required(),
		"time":                  field.Time("name"),
		"select":                field.Select("kind").Options(letters),
		"select open":           field.Select("kind"),
		"radio required":        field.Radio("kind").Options(letters).Required(),
		"checkbox list max 2":   field.CheckboxList("kind").Options(letters).MaxItems(2),
		"key value max 2":       field.KeyValue("name").MaxItems(2),
		"tags max 6":            field.Tags("name").Max(6),
		"file":                  field.File("name"),
		"files max 2":           field.File("name").Multiple(2),
		"belongs to":            field.BelongsTo("count", "others"),
		"belongs to required":   field.BelongsTo("count", "others").Required(),
		"belongs to many":       field.BelongsToMany("others", "others").Through("form_links", "thing_id", "other_id"),
		"belongs to many req.":  field.BelongsToMany("others", "others").Through("form_links", "thing_id", "other_id").Required(),
		"media":                 field.Media("photos"),
		"translatable 2-5":      field.Text("title").Translatable().Required().Min(2).Max(5),
		"repeater":              field.Repeater("name").Schema(field.Text("a").Required(), field.Number("n").Default(7)),
		"repeater 1-2 required": field.Repeater("name").Schema(field.Toggle("on"), field.Text("why").Required().VisibleWhen("on", true)).MinItems(1).MaxItems(2).Required(),
		"default":               field.Text("name").Default("preset"),
		"default number":        field.Number("count").Default(5),
		"read-only":             field.Text("name").ReadOnly(),
		"read-only default":     field.Text("name").ReadOnly().Default("preset"),
		"only on create":        field.Text("name").OnlyOnCreate(),
		"only on edit":          field.Text("name").OnlyOnEdit(),
	}
}

// formValues are what a request may send, as JSON: right for some types,
// wrong for the others.
var formValues = []string{
	`null`, `""`, `"  "`, `"a"`, `" abc "`, `"abcdef"`, `"ABC"`, `"taken"`, `"free"`, `true`, `false`, `"on"`, `"off"`,
	`0`, `1`, `2`, `3`, `99`, `2.5`, `"2,5"`, `"2.50"`, `"1.234,50"`, `"1e999"`, `"NaN"`, `"-4"`,
	`"ada@example.com"`, `"ada@example"`, `"Ada <ada@example.com>"`, `"#0e7c66"`, `"<b>x</b><script>y</script>"`,
	`"2026-12-17"`, `"2026-12-17T09:30"`, `"17.12.2026"`, `"2026-13-01"`, `"9:30"`, `"25:00"`,
	`"a, b,,a"`, `"Letter A, 3"`, `"../secret"`, `"others/1.png"`, `"[]"`, `"{"`, `[]`, `{}`,
	`["a"]`, `["a","b","3"]`, `["a","z"]`, `[1,2]`, `[1,99]`, `[true]`, `[null]`, `[{}]`,
	`[{"key":"k","value":"v"}]`, `[{"key":"k","value":1},{"key":"k","value":"2"}]`, `[{"key":"","value":"v"}]`, `[{"key":"a"},{"key":"b"},{"key":"c"}]`,
	`[{"a":"x"}]`, `[{"a":""},{"a":"y","n":"z"}]`, `[{"on":true}]`, `[{"on":false},{"on":true,"why":"so"}]`, `[{"on":1},{},{}]`,
	`{"en":"Tea","tr":"Çay"}`, `{"tr":"Çay"}`, `{"en":"T"}`, `{"en":5}`, `{"en":"Coffee"}`, `{"en":["x"]}`,
	`[{"path":"others/1.png"}]`, `[{"id":9}]`,
}

// told is a value as the file shows it: a hash has another salt each time.
func told(v any) string {
	if s, ok := v.(string); ok && strings.HasPrefix(s, "$2") && len(s) == 60 {
		return "(hashed)"
	}
	var text strings.Builder
	enc := json.NewEncoder(&text)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err.Error()
	}
	return fmt.Sprintf("%T %s", v, strings.TrimSpace(text.String()))
}

func toldResult(values map[string]any, errs fieldErrors, err error) string {
	if err != nil {
		return "failed: " + err.Error()
	}
	var out []string
	for _, name := range sortedKeys(values) {
		out = append(out, name+" = "+told(values[name]))
	}
	for _, name := range sortedKeys(errs) {
		text, _ := json.Marshal(errs[name])
		out = append(out, name+" refused "+string(text))
	}
	if len(out) == 0 {
		return "nothing"
	}
	return strings.Join(out, "; ")
}

func sortedKeys[V any](m map[string]V) []string {
	keys := reflect.ValueOf(m).MapKeys()
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = k.String()
	}
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

// TestFormInputOfEveryType holds what a form takes and refuses, for every
// type of field, to testdata/form_input.txt. A change there is a change in
// what users may save: look at it before running with -update-form-input.
func TestFormInputOfEveryType(t *testing.T) {
	const file = "testdata/form_input.txt"
	var out strings.Builder
	withForm(t, func(p *Panel, r *web.Request) {
		fields := formFields()
		for _, label := range sortedKeys(fields) {
			f := fields[label]
			fmt.Fprintf(&out, "== %s\n", label)
			for _, key := range []string{"", "1"} {
				when := map[string]string{"": "create", "1": "edit"}[key]
				values, errs, err := p.formInput(r, formThings{}, []field.Field{f}, map[string]any{}, key)
				fmt.Fprintf(&out, "%s, left out: %s\n", when, toldResult(values, errs, err))
			}
			// Values that fare the same share a line, in the order they first do.
			var order []string
			sent := map[string][]string{}
			for _, raw := range formValues {
				var results [2]string
				for i, key := range []string{"", "1"} {
					var v any
					if err := json.Unmarshal([]byte(raw), &v); err != nil {
						t.Error(err)
					}
					values, errs, err := p.formInput(r, formThings{}, []field.Field{f}, map[string]any{fieldDef(f).Name: v, "not_a_field": "x"}, key)
					results[i] = toldResult(values, errs, err)
				}
				result := results[0]
				if results[0] != results[1] {
					result = "create: " + results[0] + "; edit: " + results[1]
				}
				// Most text is kept as it is: one line says so for all of it.
				if text, ok := strings.CutPrefix(result, fieldDef(f).Name+" = string "); ok && text == strings.TrimSpace(raw) {
					result = fieldDef(f).Name + " as it was sent"
				}
				if sent[result] == nil {
					order = append(order, result)
				}
				sent[result] = append(sent[result], raw)
			}
			for _, result := range order {
				fmt.Fprintf(&out, "%s\n    %s\n", result, strings.Join(sent[result], "   "))
			}
		}
	})
	if *updateFormInput {
		if err := os.WriteFile(file, []byte(out.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	got := strings.Split(out.String(), "\n")
	section, wrong := "", 0
	for i := range max(len(want), len(got)) {
		var w, g string
		if i < len(want) {
			w = want[i]
		}
		if i < len(got) {
			g = got[i]
		}
		if strings.HasPrefix(g, "== ") {
			section = g
		}
		if w != g {
			t.Errorf("%s, line %d\n  now:  %s\n  was:  %s", section, i+1, g, w)
			if wrong++; wrong == 20 {
				t.Fatal("and more")
			}
		}
	}
}
