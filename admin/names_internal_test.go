package admin

import (
	"strings"
	"testing"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/admin/widget"
)

// metaItems is a resource whose Meta the test sets.
type metaItems struct {
	editableItems
	meta Meta
}

func (m metaItems) Meta() Meta { return m.meta }

// wantErr reports whether err is nil when want is "", or names want.
func wantErr(t *testing.T, name string, err error, want string) {
	t.Helper()
	if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
		t.Errorf("%s: err = %v, want %q", name, err, want)
	}
}

// A sort or search column that is not on the model would fail the list in
// SQL when someone opens or searches it; the startup names it instead.
func TestMetaMustNameModelColumns(t *testing.T) {
	text := editableItems{table: []column.Column{column.Text("name")}}
	for name, c := range map[string]struct {
		meta Meta
		want string
	}{
		"columns":     {meta: Meta{Slug: "items", DefaultSort: "-name", Search: []string{"name", "id"}}},
		"none":        {meta: Meta{Slug: "items"}},
		"sort typo":   {meta: Meta{Slug: "items", DefaultSort: "-nmae"}, want: `DefaultSort "-nmae" of "items" is not a column of item`},
		"ascending":   {meta: Meta{Slug: "items", DefaultSort: "created_at"}, want: `DefaultSort "created_at" of "items"`},
		"search typo": {meta: Meta{Slug: "items", Search: []string{"name", "emial"}}, want: `Search column "emial" of "items" is not a column of item`},
	} {
		err := (&Panel{cfg: Config{Resources: []Resource{metaItems{editableItems: text, meta: c.meta}}}}).checkColumns()
		wantErr(t, name, err, c.want)
	}
}

// A Slug fills itself from another field of its form as the user types; a
// source that is not there would leave it empty.
func TestSlugSourceMustBeAField(t *testing.T) {
	for name, c := range map[string]struct {
		form []field.Field
		want string
	}{
		"source":    {form: []field.Field{field.Text("name"), field.Slug("slug", "name")}},
		"no source": {form: []field.Field{field.Text("name"), field.Slug("slug", "")}},
		"typo":      {form: []field.Field{field.Text("name"), field.Slug("slug", "nmae")}, want: `Slug field slug of "items" is made from "nmae", which is not a field of its form`},
	} {
		err := (&Panel{cfg: Config{Resources: []Resource{editableItems{table: []column.Column{column.Text("name")}, form: c.form}}}}).checkForms()
		wantErr(t, name, err, c.want)
	}
}

// Fields that wait for each other would never be shown.
func TestConditionsDoNotGoInACircle(t *testing.T) {
	for name, c := range map[string]struct {
		form []field.Field
		want string
	}{
		"chain":  {form: []field.Field{field.Text("name").VisibleWhen("b", "x"), field.Text("b").VisibleWhen("c", "x"), field.Text("c")}},
		"circle": {form: []field.Field{field.Text("name").VisibleWhen("b", "x"), field.Text("b").VisibleWhen("name", "x")}, want: "waits for it in turn"},
		"itself": {form: []field.Field{field.Text("name").VisibleWhen("name", "x")}, want: "waits for it in turn"},
		"pairs":  {form: []field.Field{field.Text("name").VisibleWhen("hours", ""), field.KeyValue("hours")}, want: "without a value of its own"},
		"shared": {form: []field.Field{field.Text("name").VisibleWhen("topics", "x"), field.Tags("topics").Shared()}, want: "without a value of its own"},
		"list":   {form: []field.Field{field.Text("name").VisibleWhen("topics", "x"), field.Tags("topics")}},
	} {
		wantErr(t, name, checkConditions(`"items"`, c.form), c.want)
	}
}

// The other forms are held to the same: an action's, a page's, the settings'
// and the profile's.
func TestEveryFormsNamesAreChecked(t *testing.T) {
	res := editableItems{table: []column.Column{column.Text("name")}, form: []field.Field{field.Text("name")}}
	// The profile's fields are its model's columns.
	type profiled struct {
		ID, ItemID               int64
		Name, Other, Slug, Lines string
	}
	run := func(*web.Request, action.Input) (action.Result, error) { return action.Result{}, nil }
	for form, start := range map[string]func(p *Panel, f ...field.Field){
		`action "ship" of "items"`: func(p *Panel, f ...field.Field) {
			p.cfg.Resources[0] = relatedItems{editableItems: res, actions: []action.Action{action.Row("ship", "Ship").Form(f...).Handle(run)}}
		},
		`form "ask" of page "help"`: func(p *Panel, f ...field.Field) {
			parts := make([]any, len(f))
			for i := range f {
				parts[i] = f[i]
			}
			p.cfg.Pages = []page.Page{page.New("help", "Help").Blocks(page.Form("ask", "Ask", run).With(parts...))}
		},
		"the settings": func(p *Panel, f ...field.Field) { p.cfg.Settings = f },
		"the profile":  func(p *Panel, f ...field.Field) { p.cfg.Profile = Profile[profiled](f...) },
	} {
		for want, f := range map[string][]field.Field{
			"": {field.Text("name"), field.Text("other").VisibleWhen("name", "x"), field.BelongsTo("item_id", "items").Display("name")},
			`other of ` + form + ` is VisibleWhen("nmae")`:                                   {field.Text("name"), field.Text("other").VisibleWhen("nmae", "x")},
			`item_id of ` + form + ` shows "nmae" of "items", which is not a column of item`: {field.BelongsTo("item_id", "items").Display("nmae")},
			`Slug field slug of ` + form + ` is made from "nmae"`:                            {field.Text("name"), field.Slug("slug", "nmae")},
			`Repeater lines of ` + form + ` has no Schema`:                                   {field.Repeater("lines")},
			`Repeater lines of ` + form + `: a file field cannot go in a Repeater`:           {field.Repeater("lines").Schema(field.File("scan"))},
		} {
			p := &Panel{cfg: Config{Resources: []Resource{res}}, bySlug: map[string]Resource{"items": res}}
			start(p, f...)
			wantErr(t, form, p.checkForms(), want)
		}
		// Without languages to write it in, a Translatable field keeps
		// nothing of what is typed into it.
		for want, locales := range map[string][]string{
			"": {"en", "tr"},
			`field name of ` + form + ` is Translatable; list the content languages in Config.ContentLocales`: nil,
		} {
			p := &Panel{cfg: Config{Resources: []Resource{res}, ContentLocales: locales}, bySlug: map[string]Resource{"items": res}}
			start(p, field.Text("name").Translatable())
			wantErr(t, form, p.checkForms(), want)
		}
	}
}

// Sorting and searching happen in the model's own table: links, uploads and
// shared tags are not in it.
func TestOnlyStoredColumnsSortAndSearch(t *testing.T) {
	for name, c := range map[string]struct {
		col  column.Column
		want string
	}{
		"text":         {col: column.Text("name").Sortable().Searchable()},
		"links":        {col: column.BelongsToMany("tags", "items").Searchable(), want: `column "tags" of "items" is Searchable, but its values are not in a column of item`},
		"links sorted": {col: column.BelongsToMany("tags", "items").Sortable(), want: `leave out .Sortable()`},
		"photos":       {col: column.Media("photos").Sortable(), want: `column "photos" of "items" is Sortable`},
		"shared tags":  {col: column.Tags("name").Shared().Searchable(), want: `column "name" of "items" is Searchable`},
	} {
		res := editableItems{table: []column.Column{c.col}}
		wantErr(t, name, (&Panel{cfg: Config{Resources: []Resource{res}}}).checkColumns(), c.want)
	}
}

// A Repeater titles each item with one of its sub-fields; any other name
// would leave every item untitled.
func TestItemLabelMustBeASubField(t *testing.T) {
	items := field.Repeater("branches").Schema(field.Text("city"), field.Text("phone"))
	wantErr(t, "sub-field", checkRepeater(`"items"`, items.ItemLabel("city")), "")
	wantErr(t, "none", checkRepeater(`"items"`, items), "")
	wantErr(t, "typo", checkRepeater(`"items"`, items.ItemLabel("ctiy")), `Repeater branches of "items" titles its items with "ctiy", which is not one of its sub-fields`)
}

// Count reads created_at for its trend and CountPerDay the column it names;
// a model without it would fail the widget on the dashboard.
func TestWidgetColumnsMustBeModelColumns(t *testing.T) {
	res := editableItems{table: []column.Column{column.Text("name")}}
	for name, c := range map[string]struct {
		w    widget.Widget
		want string
	}{
		"per day":         {w: widget.CountPerDay("Items", "items", "name", 7)},
		"per day typo":    {w: widget.CountPerDay("Items", "items", "craeted_at", 7), want: `widget "Items" reads craeted_at of "items", which is not a column of item`},
		"count, no dates": {w: widget.Count("Items", "items"), want: `widget "Items" reads created_at of "items", which is not a column of item`},
	} {
		p := &Panel{cfg: Config{Resources: []Resource{res}, Widgets: []widget.Widget{c.w}}, bySlug: map[string]Resource{"items": res}}
		wantErr(t, name, p.checkWidgets(), c.want)
	}
}
