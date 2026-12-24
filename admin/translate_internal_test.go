package admin

import (
	"context"
	"strings"
	"testing"

	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

type translatedItems struct {
	Base[item]
	form []field.Field
}

func (translatedItems) Meta() Meta             { return Meta{Slug: "items"} }
func (translatedItems) Table() []column.Column { return nil }
func (t translatedItems) Form() []field.Field  { return t.form }

func TestTranslatableIsChecked(t *testing.T) {
	cases := map[string]struct {
		locales []string
		form    []field.Field
		want    string
	}{
		"fine":       {[]string{"en", "tr"}, []field.Field{field.Text("name").Translatable()}, ""},
		"no locales": {nil, []field.Field{field.Text("name").Translatable()}, "Config.ContentLocales"},
		"one locale": {[]string{"en"}, []field.Field{field.Markdown("name").Translatable()}, "Config.ContentLocales"},
		"a select":   {[]string{"en", "tr"}, []field.Field{field.Select("name").Options([]string{"a"}).Translatable()}, "a select field cannot be"},
		"unique":     {[]string{"en", "tr"}, []field.Field{field.Text("name").Translatable().Unique("items", "name")}, "Translatable and Unique"},
		"not at all": {nil, []field.Field{field.Text("name")}, ""},
	}
	for name, c := range cases {
		p := &Panel{cfg: Config{ContentLocales: c.locales, Resources: []Resource{translatedItems{form: c.form}}}}
		err := p.checkForms()
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: got %v, want %q", name, err, c.want)
		}
	}
}

// The languages a record is named in come with the request, not from the
// package: two panels with different languages in one process never see
// each other's.
func TestDisplayTextReadsTheRequestsLanguages(t *testing.T) {
	value := `{"en":"Tea","tr":"Çay"}`
	if got := displayText(withContentLocales(context.Background(), []string{"tr", "en"}), value); got != "Çay" {
		t.Errorf("Turkish first: %q", got)
	}
	if got := displayText(withContentLocales(context.Background(), []string{"en", "tr"}), value); got != "Tea" {
		t.Errorf("English first: %q", got)
	}
	if got := displayText(context.Background(), value); got != "Tea" {
		t.Errorf("no panel at hand, name order: %q", got)
	}
}
