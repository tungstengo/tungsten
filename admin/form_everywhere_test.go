package admin_test

import (
	"cmp"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/routing"
	"go.laravel.com/schema"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/page"
)

// A field may stand in ten forms, and a rule put right in one of them used
// to be wrong in the next: a release later somebody met it there. Here every
// rule is asked in every form, and a form, a kind of field or a rule that is
// added has to be put in the list.

var fieldOf = def.Bridges.Field.(func(field.Field) def.Field)

// Person is the app's user and a record of its own, so that a profile writes
// the columns a record's form does.
type Person struct {
	ID       int64      `json:"id"`
	Password string     `json:"password"`
	Text     *string    `json:"text"`
	Other    *string    `json:"other"`
	Number   *float64   `json:"number"`
	Amount   *int64     `json:"amount"`
	Switch   bool       `json:"switch"`
	Day      *time.Time `json:"day"`
	Moment   *time.Time `json:"moment"`
	FriendID *int64     `json:"friend_id"`
}

func (p Person) AuthIdentifier() string  { return strconv.FormatInt(p.ID, 10) }
func (p Person) AuthPassword() string    { return p.Password }
func (Person) AuthRememberToken() string { return "" }

func createPeople(ctx context.Context) error {
	return schema.Create(ctx, "people", func(table *schema.Blueprint) {
		table.ID()
		table.String("password")
		table.Text("text").Nullable()
		table.Text("other").Nullable()
		table.Double("number").Nullable()
		table.BigInteger("amount").Nullable()
		table.Boolean("switch")
		table.Date("day").Nullable()
		table.DateTime("moment").Nullable()
		table.ForeignID("friend_id").Nullable()
	})
}

// The forms a field may stand in.
const (
	newRecord    = "a new record"
	storedRecord = "a record that is there"
	oneValue     = "one value, in the list or behind the pencil"
	importedFile = "an imported file"
	rowAction    = "an action on a record"
	headerAction = "an action on none"
	pageForm     = "a page's form"
	settingsPage = "the settings"
	profilePage  = "the profile"
	inRepeater   = "an item of a Repeater"
)

var records = []string{newRecord, storedRecord, oneValue, importedFile}

// taken is what came of a form that was sent: the rule broken at each name,
// or the values the app reads.
type taken struct {
	Broken map[string]string
	Values map[string]string
}

// formPanel is a panel with the same fields in every form of it.
type formPanel struct {
	t      *testing.T
	client *laraveltest.Client
	me     Person
	got    action.Values // what the last action or page's form was given
}

// formPlaces are the forms, and how each is sent.
var formPlaces = map[string]func(p *formPanel, rule formRule) taken{
	newRecord: func(p *formPanel, rule formRule) taken {
		res := p.client.PostJSON("/admin/api/r/people", rule.send)
		return p.stored(res, func() int64 { return jsonID(p.t, res) })
	},
	storedRecord: func(p *formPanel, rule formRule) taken {
		id := p.person()
		body := maps.Clone(rule.send)
		body["_changed"] = slices.Collect(maps.Keys(rule.send))
		return p.stored(p.client.PatchJSON(recordURL("people", id), body), func() int64 { return id })
	},
	oneValue: func(p *formPanel, rule formRule) taken {
		id := p.person()
		return p.stored(p.client.PatchJSON(recordURL("people", id), rule.send), func() int64 { return id })
	},
	importedFile: func(p *formPanel, rule formRule) taken {
		var head, cells []string
		for _, name := range slices.Sorted(maps.Keys(rule.send)) {
			head, cells = append(head, name), append(cells, cmp.Or(rule.cell, told(rule.send[name])))
		}
		var file strings.Builder
		w := csv.NewWriter(&file)
		// A row of one empty cell would be a blank line, which is no record.
		_ = w.WriteAll([][]string{append(head, "note"), append(cells, "x")})
		res := p.client.Upload("/admin/api/r/people/import", nil, webtest.File{Field: "file", Name: "people.csv", Content: []byte(file.String())})
		return p.stored(res, func() int64 {
			last, err := model.Query[Person]().OrderByDesc("id").First(p.client.Context())
			if err != nil {
				p.t.Fatal(err)
			}
			return last.ID
		})
	},
	rowAction: func(p *formPanel, rule formRule) taken {
		return p.given(p.client.PostJSON("/admin/api/r/people/actions/row", map[string]any{"ids": []any{p.person()}, "values": rule.send}))
	},
	headerAction: func(p *formPanel, rule formRule) taken {
		return p.given(p.client.PostJSON("/admin/api/r/people/actions/header", map[string]any{"values": rule.send}))
	},
	pageForm: func(p *formPanel, rule formRule) taken {
		return p.given(p.client.PostJSON("/admin/api/pages/desk/forms/plain", rule.send))
	},
	settingsPage: func(p *formPanel, rule formRule) taken {
		body := maps.Clone(rule.send)
		body["_changed"] = slices.Collect(maps.Keys(rule.send))
		res := p.client.PatchJSON("/admin/api/settings", body)
		return p.answer(res, func() map[string]any {
			out := map[string]any{}
			for _, f := range rule.fields {
				name := fieldOf(f).Name
				v, _, err := admin.Setting(p.client.Context(), name)
				if err != nil {
					p.t.Fatal(err)
				}
				out[name] = v
			}
			return out
		})
	},
	profilePage: func(p *formPanel, rule formRule) taken {
		body := maps.Clone(rule.send)
		body["_changed"] = slices.Collect(maps.Keys(rule.send))
		body["current_password"] = "password"
		return p.stored(p.client.PatchJSON("/admin/api/profile", body), func() int64 { return p.me.ID })
	},
	inRepeater: func(p *formPanel, rule formRule) taken {
		got := p.given(p.client.PostJSON("/admin/api/pages/desk/forms/list", map[string]any{"rows": []any{rule.send}}))
		out := taken{Broken: map[string]string{}, Values: map[string]string{}}
		for name, broken := range got.Broken {
			out.Broken[strings.TrimPrefix(name, "rows.0.")] = broken
		}
		if rows := got.Values["rows"]; rows != "" {
			var items []map[string]any
			if err := json.Unmarshal([]byte(rows), &items); err != nil || len(items) != 1 {
				p.t.Fatalf("rows: %v %s", err, rows)
			}
			for name, v := range items[0] {
				out.Values[name] = told(v)
			}
		}
		return out
	},
}

// person makes a record to change.
func (p *formPanel) person() int64 {
	them := Person{Password: "x"}
	if err := model.Create(p.client.Context(), &them); err != nil {
		p.t.Fatal(err)
	}
	return them.ID
}

// stored is an answer, with the record as the app reads it after a save.
func (p *formPanel) stored(res *webtest.Response, id func() int64) taken {
	return p.answer(res, func() map[string]any {
		them, err := model.Find[Person](p.client.Context(), id())
		if err != nil {
			p.t.Fatal(err)
		}
		return asJSON(p.t, them)
	})
}

// given is an answer, with what the app's function was given.
func (p *formPanel) given(res *webtest.Response) taken {
	return p.answer(res, func() map[string]any { return asJSON(p.t, p.got) })
}

func (p *formPanel) answer(res *webtest.Response, values func() map[string]any) taken {
	out := taken{Broken: map[string]string{}, Values: map[string]string{}}
	switch {
	case res.Status >= 200 && res.Status < 300:
		for name, v := range values() {
			out.Values[name] = told(v)
		}
	case res.Status == http.StatusUnprocessableEntity:
		type broken struct{ Field, Rule string }
		var body struct{ Errors json.RawMessage }
		if err := json.Unmarshal([]byte(res.Body), &body); err != nil {
			p.t.Fatal(err)
		}
		var byLine []broken
		var byName map[string][]broken
		if json.Unmarshal(body.Errors, &byLine) != nil {
			if err := json.Unmarshal(body.Errors, &byName); err != nil {
				p.t.Fatalf("%v: %s", err, res.Body)
			}
		}
		for _, e := range byLine {
			out.Broken[e.Field] = e.Rule
		}
		for name, list := range byName {
			out.Broken[name] = list[0].Rule
		}
	default:
		out.Broken["the answer"] = fmt.Sprint(res.Status, " ", res.Body)
	}
	return out
}

func asJSON(t *testing.T, v any) map[string]any {
	t.Helper()
	text, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]any{}
	if err := json.Unmarshal(text, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// told is a value as one text, whichever way the form keeps it. A hash is
// told as such.
func told(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		if strings.HasPrefix(v, "$2y$") {
			return "a hash"
		}
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []any, map[string]any:
		text, _ := json.Marshal(v)
		return string(text)
	}
	return fmt.Sprint(v)
}

// formRule is one rule, asked in every form.
type formRule struct {
	name   string
	fields []field.Field
	send   map[string]any
	// broken is what is wrong by name, and want the values taken; a name that
	// is not in want has none.
	broken, want map[string]string
	// cell is the value as a file writes it, where that is not its text.
	cell string
	// stops are the forms with which the app does not start; a field that is
	// no use somewhere says so there, and not to the user.
	stops []string
	// apart are the forms in which the rule means something else, with why.
	apart map[string]string
}

type (
	sent = map[string]any
	says = map[string]string
)

var (
	twoOptions = []field.Option{{Value: "a", Label: "First"}, {Value: "b", Label: "Second"}}
	// notInItems is why an item has no such field: what it holds is JSON.
	notInItems = []string{inRepeater}
)

func formRules() []formRule {
	never := func(*web.Request) bool { return false }
	one := func(name string, f field.Field, value any, broken, want string) formRule {
		r := formRule{name: name, fields: []field.Field{f}, send: sent{fieldOf(f).Name: value}, broken: says{}, want: says{}}
		if broken != "" {
			r.broken[fieldOf(f).Name] = broken
		}
		if want != "" {
			r.want[fieldOf(f).Name] = want
		}
		return r
	}
	with := func(r formRule, change func(*formRule)) formRule { change(&r); return r }
	stops := func(where ...string) func(*formRule) { return func(r *formRule) { r.stops = where } }
	cell := func(text string) func(*formRule) { return func(r *formRule) { r.cell = text } }

	return []formRule{
		one("text is trimmed", field.Text("text"), "  Ada ", "", "Ada"),
		with(one("text that is a list", field.Text("text"), []any{"a"}, "string", ""), func(r *formRule) { r.apart = says{importedFile: "a cell is text"} }),
		one("required and empty", field.Text("text").Required(), "", "required", ""),
		one("required and blank", field.Text("text").Required(), "   ", "required", ""),
		one("too short", field.Text("text").Min(3), "ab", "min_length", ""),
		one("too long, counted in letters", field.Textarea("text").Max(3), "ğüşi", "max_length", ""),
		one("as long as it may be", field.Textarea("text").Max(3), "ğüş", "", "ğüş"),
		one("not of its pattern", field.Text("text").Regex("^[A-Z]+$"), "abc", "regex", ""),
		one("no email", field.Email("text"), "ada@", "email", ""),
		one("an email", field.Email("text"), "ada@example.com", "", "ada@example.com"),
		one("markdown", field.Markdown("text"), "# Ada", "", "# Ada"),
		with(one("rich text with a script", field.RichText("text"), "<p>Ada</p><script>alert(1)</script>", "", "<p>Ada</p>"), stops(inRepeater)),
		one("a hidden value", field.Hidden("text"), "desk", "", "desk"),

		with(one("a part of a whole number", field.Number("amount"), "1.5", "integer", ""), func(r *formRule) {
			r.apart = says{}
			for _, place := range []string{rowAction, headerAction, pageForm, settingsPage, inRepeater} {
				r.apart[place] = "it has no column of whole numbers to fit in"
			}
		}),
		one("a number", field.Number("number"), "2.5", "", "2.5"),
		one("no number", field.Number("number"), "two", "number", ""),
		one("below the least", field.Number("number").Min(3), 2, "min", ""),
		one("above the most", field.Number("number").Max(3), 4, "max", ""),
		with(one("an amount", field.Money("amount").Currency("EUR"), "12.50", "", "1250"), stops(inRepeater)),
		with(one("no amount", field.Money("amount").Currency("EUR"), "much", "money", ""), stops(inRepeater)),
		with(one("an amount above the most", field.Money("amount").Currency("EUR").Max(10), "12.50", "max", ""), stops(inRepeater)),

		one("a switch", field.Toggle("switch"), true, "", "true"),
		one("neither on nor off", field.Toggle("switch"), "perhaps", "boolean", ""),
		one("an option", field.Select("text").Options(twoOptions), "b", "", "b"),
		one("no option of a Select", field.Select("text").Options(twoOptions), "c", "in", ""),
		one("no option of a Radio", field.Radio("text").Options(twoOptions), "c", "in", ""),
		with(one("ticked options", field.CheckboxList("text").Options(twoOptions), []any{"b", "a", "b"}, "", `["b","a"]`), stops(inRepeater)),
		with(one("a ticked option that is none", field.CheckboxList("text").Options(twoOptions), []any{"a", "c"}, "in", ""), stops(inRepeater)),
		with(one("too few ticked", field.CheckboxList("text").Options(twoOptions).MinItems(2), []any{"a"}, "min_items", ""), stops(inRepeater)),
		with(one("none ticked of a few", field.CheckboxList("text").Options(twoOptions).MinItems(2), []any{}, "min_items", ""), stops(inRepeater)),
		with(one("too many ticked", field.CheckboxList("text").Options(twoOptions).MaxItems(1), []any{"a", "b"}, "max_items", ""), stops(inRepeater)),

		one("a day", field.Date("day"), "2027-01-04", "", "2027-01-04T00:00:00Z"),
		one("a day that is none", field.Date("day"), "2027-02-30", "date", ""),
		one("a moment", field.DateTime("moment"), "2027-01-04T09:30:00Z", "", "2027-01-04T09:30:00Z"),
		one("no moment", field.DateTime("moment"), "soon", "date", ""),
		one("a time", field.Time("text"), "9:30", "", "09:30"),
		one("no time", field.Time("text"), "25:00", "time", ""),
		one("a colour", field.Color("text"), "#12ab34", "", "#12ab34"),
		one("no colour", field.Color("text"), "reddish", "regex", ""),

		with(one("tags", field.Tags("text"), []any{" a ", "b", "a"}, "", "a, b"), cell(" a ,b,a")),
		with(one("too few tags", field.Tags("text").MinItems(2), []any{"a"}, "min_items", ""), cell("a")),
		with(one("no tags of a few", field.Tags("text").MinItems(2), []any{}, "min_items", ""), cell(" ")),
		with(one("too many tags", field.Tags("text").MaxItems(1), []any{"a", "b"}, "max_items", ""), cell("a,b")),
		with(with(one("pairs", field.KeyValue("text"), []any{sent{"key": "Mon", "value": "9-18"}}, "", `[{"key":"Mon","value":"9-18"}]`), cell("Mon: 9-18")), stops(inRepeater)),
		with(with(one("a key that comes twice", field.KeyValue("text"), []any{sent{"key": "Mon", "value": "1"}, sent{"key": "Mon", "value": "2"}}, "key_value", ""), cell("Mon: 1; Mon: 2")), stops(inRepeater)),
		with(with(one("too many pairs", field.KeyValue("text").MaxItems(1), []any{sent{"key": "Mon", "value": "1"}, sent{"key": "Tue", "value": "2"}}, "max_items", ""), cell("Mon: 1; Tue: 2")), stops(inRepeater)),

		with(one("another record", field.BelongsTo("friend_id", "people"), 1, "", "1"), stops(inRepeater)),
		with(one("a record that is not there", field.BelongsTo("friend_id", "people"), 99, "exists", ""), stops(inRepeater)),
		with(one("taken already", field.Text("text").Unique("people", "password"), "taken", "unique", ""), stops(inRepeater, pageForm)),

		with(one("a slug", field.Slug("text", ""), "blue-mug", "", "blue-mug"), stops(inRepeater)),
		with(one("no slug", field.Slug("text", ""), "Blue mug!", "regex", ""), stops(inRepeater)),

		with(one("a new password that is short", field.Password("password").Min(8), "short", "min_length", ""), stops(inRepeater, settingsPage)),
		with(one("a new password", field.Password("password").Min(8), "long enough", "", "a hash"), stops(inRepeater, settingsPage)),
		with(one("one's own password, wrong", field.CurrentPassword("text"), "guess", "current_password", ""), stops(append([]string{inRepeater, settingsPage}, records...)...)),
		with(one("one's own password is given to nobody", field.CurrentPassword("text"), "password", "", ""), stops(append([]string{inRepeater, settingsPage}, records...)...)),

		with(one("a text in two languages", field.Text("text").Translatable(), sent{"en": " Mug ", "tr": "Kupa"}, "", `{"en":"Mug","tr":"Kupa"}`), twoLanguages),
		with(one("a text without the first language", field.Text("text").Required().Translatable(), sent{"tr": "Kupa"}, "required", ""), twoLanguages),

		with(one("a field that only shows", field.Text("text").Required().ReadOnly(), "typed by hand", "", ""), noColumn),
		with(one("a field hidden from the user", field.Text("text").Required().VisibleTo(never), "typed by hand", "", ""), func(r *formRule) { r.stops = notInItems; noColumn(r) }),
		{
			name:   "a field that waits for another, which does not open it",
			fields: []field.Field{field.Text("text").Required().VisibleWhen("other", "open"), field.Text("other")},
			send:   sent{"other": "shut", "text": "typed before"}, broken: says{}, want: says{"other": "shut"},
		},
		{
			name:   "a field that waits for another, which opens it",
			fields: []field.Field{field.Text("text").Required().VisibleWhen("other", "open"), field.Text("other")},
			send:   sent{"other": "open", "text": ""}, broken: says{"text": "required"}, want: says{},
		},

		{
			name:   "a field left out has its default",
			fields: []field.Field{field.Text("text").Default("usual"), field.Text("other")},
			send:   sent{"other": "x"}, broken: says{}, want: says{"text": "usual", "other": "x"}, apart: keepsWhatItHas,
		},
		{
			name:   "a default that only shows",
			fields: []field.Field{field.Text("text").Default("usual").ReadOnly(), field.Text("other")},
			send:   sent{"text": "typed by hand", "other": "x"}, broken: says{}, want: says{"text": "usual", "other": "x"}, apart: keepsWhatItHas,
		},
		{
			name:   "a field of the new form alone",
			fields: []field.Field{field.Text("text").Required().OnlyOnCreate(), field.Text("other")},
			send:   sent{"text": "typed", "other": "x"}, broken: says{}, want: says{"text": "typed", "other": "x"},
			stops: []string{profilePage}, apart: says{storedRecord: "asked below", oneValue: "asked below"},
		},
		{
			name:   "a field of the new form on a record that is there",
			fields: []field.Field{field.Text("text").Required().OnlyOnCreate(), field.Text("other")},
			send:   sent{"text": "typed", "other": "x"}, broken: says{}, want: says{"other": "x"},
			stops: []string{profilePage}, apart: startsAnew,
		},
		{
			name:   "a field of the edit form alone",
			fields: []field.Field{field.Text("text").Required().OnlyOnEdit(), field.Text("other")},
			send:   sent{"text": "typed", "other": "x"}, broken: says{}, want: says{"text": "typed", "other": "x"},
			stops: []string{rowAction, headerAction, pageForm, settingsPage, inRepeater}, apart: says{newRecord: "asked below", importedFile: "asked below"},
		},
		{
			name:   "a field of the edit form on a new record",
			fields: []field.Field{field.Text("text").Required().OnlyOnEdit(), field.Text("other")},
			send:   sent{"text": "typed", "other": "x"}, broken: says{}, want: says{"other": "x"},
			stops: []string{rowAction, headerAction, pageForm, settingsPage, inRepeater}, apart: says{storedRecord: "asked above", oneValue: "asked above", profilePage: "asked above"},
		},

		with(one("a list", field.Repeater("text").Schema(field.Text("code").Required()), []any{sent{"code": " A1 "}}, "", `[{"code":"A1"}]`), listOnly),
		with(one("a list that is missing", field.Repeater("text").Required().Schema(field.Text("code")), []any{}, "required", ""), listOnly),
		with(one("a list that is short", field.Repeater("text").MinItems(2).Schema(field.Text("code")), []any{sent{"code": "A1"}}, "min_items", ""), listOnly),
		with(one("a list that is long", field.Repeater("text").MaxItems(1).Schema(field.Text("code")), []any{sent{"code": "A1"}, sent{"code": "B2"}}, "max_items", ""), listOnly),
		with(formRule{
			name:   "an item with something wrong",
			fields: []field.Field{field.Repeater("text").Schema(field.Text("code").Required())},
			send:   sent{"text": []any{sent{"code": "A1"}, sent{"code": ""}}}, broken: says{"text.1.code": "required"}, want: says{},
		}, listOnly),
	}
}

// startsAnew are the forms that are empty each time, as a new record's is.
var startsAnew = says{
	newRecord: "asked above", importedFile: "asked above", rowAction: "asked above", headerAction: "asked above",
	pageForm: "asked above", settingsPage: "asked above", inRepeater: "asked above",
}

// keepsWhatItHas are the forms of something that is there already.
var keepsWhatItHas = says{
	storedRecord: "what is left out stays as it is", oneValue: "what is left out stays as it is",
	settingsPage: "what is left out stays as it is", profilePage: "what is left out stays as it is",
}

func twoLanguages(r *formRule) {
	r.stops = notInItems
	r.apart = says{importedFile: "a cell holds the default language's text: TestExportAndImportInTheUsersLanguage"}
}

// noColumn: a file with that field alone has nothing to import, which it says.
func noColumn(r *formRule) { r.apart = says{importedFile: "its column is ignored: TestImportCSV"} }

func listOnly(r *formRule) {
	r.stops = notInItems
	r.apart = says{importedFile: "its column is ignored: TestImportCSV"}
}

// people is the resource whose form has the fields, and its actions'.
type people struct {
	admin.Base[Person]
	form, inActions []field.Field
	got             *action.Values
}

func (people) Meta() admin.Meta       { return admin.Meta{Slug: "people", Import: true} }
func (people) Table() []column.Column { return []column.Column{column.Number("id")} }
func (p people) Form() []field.Field  { return p.form }
func (p people) Actions() []action.Action {
	keep := func(_ *web.Request, in action.Input) (action.Result, error) {
		*p.got = in.Values
		return action.Message("done"), nil
	}
	return []action.Action{
		action.Row("row", "Row").Form(p.inActions...).Handle(keep),
		action.Header("header", "Header").Form(p.inActions...).Handle(keep),
	}
}

// sameForm are the forms that are another's: the same fields, sent in
// another way.
var sameForm = map[string]string{storedRecord: newRecord, oneValue: newRecord, importedFile: newRecord, headerAction: rowAction}

func theForm(place string) string { return cmp.Or(sameForm[place], place) }

// languages are the content languages of the panel asked.
var languages = []string{"en", "tr"}

// formOptions is an app whose panel has the fields in the forms that in says.
func formOptions(fields []field.Field, in func(place string) bool, got *action.Values, router **routing.Router) laravel.Options {
	at := func(place string) []field.Field {
		if in(place) {
			return fields
		}
		return []field.Field{field.Text("other")}
	}
	keep := func(_ *web.Request, in action.Input) (action.Result, error) {
		*got = in.Values
		return action.Message("done"), nil
	}
	var onPage []any
	for _, f := range at(pageForm) {
		onPage = append(onPage, f)
	}
	return laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[Person]{}) },
		Routes:     laravel.Routes{Web: func(route *routing.Router, _ *config.Config) { *router = route }},
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(r *web.Request) error { return auth.Allow(auth.User[Person](r) != nil) }
			c.ContentLocales = languages
			c.Resources = []admin.Resource{people{form: at(newRecord), inActions: at(rowAction), got: got}}
			c.Settings = at(settingsPage)
			c.Profile = admin.Profile[Person](at(profilePage)...)
			c.Pages = []page.Page{page.New("desk", "Desk").Blocks(
				page.Form("plain", "Plain", keep).With(onPage...),
				page.Form("list", "List", keep).With(field.Repeater("rows").Schema(at(inRepeater)...)),
			)}
		})},
	}
}

// newFormPanel starts that app, with someone signed in.
func newFormPanel(t *testing.T, rule formRule) (*formPanel, *routing.Router) {
	t.Helper()
	p := &formPanel{t: t}
	var router *routing.Router
	client := laraveltest.New(t, formOptions(rule.fields, func(place string) bool { return !slices.Contains(rule.stops, place) }, &p.got, &router),
		laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL(), "BCRYPT_ROUNDS": "4"}), resetIDs, laraveltest.RefreshDatabase)
	hashed, err := hash.Make(client.Context(), "password")
	if err != nil {
		t.Fatal(err)
	}
	p.me = Person{Password: hashed}
	if err := model.Create(client.Context(), &p.me); err != nil {
		t.Fatal(err)
	}
	p.client = client.ActingAs(&p.me)
	return p, router
}

func TestARuleHoldsInEveryForm(t *testing.T) {
	for _, rule := range formRules() {
		t.Run(rule.name, func(t *testing.T) {
			p, _ := newFormPanel(t, rule)
			if slices.Contains(slices.Collect(maps.Values(rule.broken)), "unique") {
				if err := model.Create(p.client.Context(), &Person{Password: "taken"}); err != nil {
					t.Fatal(err)
				}
			}
			for _, place := range slices.Sorted(maps.Keys(formPlaces)) {
				if rule.apart[place] != "" {
					continue
				}
				for _, wrong := range askForm(p, rule, place) {
					t.Errorf("%s: %s", place, wrong)
				}
			}
		})
	}
}

// askForm is what is wrong with a rule in one form.
func askForm(p *formPanel, rule formRule, place string) (wrong []string) {
	if slices.Contains(rule.stops, place) {
		var router *routing.Router
		_, err := laravel.New(formOptions(rule.fields, func(at string) bool { return at == theForm(place) }, &p.got, &router))
		if err == nil || !strings.HasPrefix(err.Error(), "laravel: the package *admin.Panel: admin: ") {
			return []string{fmt.Sprintf("the app starts with such a field there, and should say that it cannot: %v", err)}
		}
		return nil
	}
	p.got = nil
	got := formPlaces[place](p, rule)
	if !maps.Equal(got.Broken, rule.broken) {
		return []string{fmt.Sprintf("what is wrong is %v, want %v", got.Broken, rule.broken)}
	}
	if len(got.Broken) > 0 {
		return nil
	}
	for _, f := range rule.fields {
		if name := fieldOf(f).Name; got.Values[name] != rule.want[name] {
			wrong = append(wrong, fmt.Sprintf("%s is %q, want %q", name, got.Values[name], rule.want[name]))
		}
	}
	return wrong
}

// formRoutes are the forms behind the panel's addresses that are written to,
// and elsewhere what the others take instead of a form of fields.
var (
	formRoutes = map[string][]string{
		"admin.store":           {newRecord},
		"admin.update":          {storedRecord, oneValue},
		"admin.import":          {importedFile},
		"admin.action":          {rowAction, headerAction},
		"admin.page.form":       {pageForm, inRepeater},
		"admin.settings.update": {settingsPage},
		"admin.profile.update":  {profilePage},
	}
	elsewhere = map[string]string{
		"admin.login.store":        "an email and a password",
		"admin.login.two_factor":   "a code",
		"admin.logout":             "nothing",
		"admin.two_factor.":        "a code or a password",
		"admin.password.":          "an email or a new password: reset_test.go",
		"admin.notifications.read": "nothing",
		"admin.views.store":        "a name and an address",
		"admin.tenant":             "an id",
		"admin.roles.update":       "ticks",
		"admin.upload":             "a file",
		"admin.dashboards":         "widgets",
	}
)

// A form added to the panel is asked every rule too.
func TestEveryFormIsAsked(t *testing.T) {
	_, router := newFormPanel(t, formRule{fields: []field.Field{field.Text("text")}})
	known, asked := 0, map[string]bool{}
	for _, r := range router.Routes() {
		if !strings.HasPrefix(r.URI, "/admin/api/") || !slices.ContainsFunc(r.Methods, func(m string) bool {
			return m == http.MethodPost || m == http.MethodPut || m == http.MethodPatch
		}) {
			continue
		}
		known++
		for _, place := range formRoutes[r.Name] {
			asked[place] = true
		}
		other := slices.ContainsFunc(slices.Collect(maps.Keys(elsewhere)), func(name string) bool { return strings.HasPrefix(r.Name, name) })
		if (formRoutes[r.Name] == nil) != other {
			t.Errorf("%s %s: if it takes a form's fields, add it to formPlaces and formRoutes; if not, say in elsewhere what it takes", r.Name, r.URI)
		}
	}
	if known < 15 {
		t.Fatalf("found %d addresses that are written to", known)
	}
	for place := range formPlaces {
		if !asked[place] {
			t.Errorf("no address of this panel takes %s", place)
		}
	}
}

// notRules are the kinds of field and the methods that are not asked above,
// with why.
var notRules = map[string]string{
	"Section": "a heading", "Tab": "a heading", "Step": "a heading",
	"File": "a resource's form alone takes one: upload_test.go and gallery_test.go", "Media": "as File: media_test.go",
	"BelongsToMany": "links beside the record: pivot_test.go",
	"Image":         "of a File", "Multiple": "of a File", "MaxKB": "of a File", "Disk": "of a File", "Private": "of a File",
	"Shared":  "tags beside the record: tags_test.go",
	"Through": "of a BelongsToMany", "Display": "how a picker names a record", "Searchable": "how a picker looks",
	"Label": "how it looks", "Help": "how it looks", "Placeholder": "how it looks", "Half": "how it looks", "Span": "how it looks",
	"Columns": "how it looks", "Component": "how it looks", "AddLabel": "how it looks", "ItemLabel": "how it looks", "Labels": "how it looks", "Keys": "how it starts",
}

// A kind of field or a rule added to the package is asked in every form too.
func TestEveryRuleIsAsked(t *testing.T) {
	asked, err := os.ReadFile("form_everywhere_test.go")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, file := range []string{"field/field.go", "field/more.go"} {
		code, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`(?m)^func (\(f Field\) )?([A-Z]\w*)\(.*\) Field \{`).FindAllStringSubmatch(string(code), -1) {
			found++
			call := "field." + m[2] + "("
			if m[1] != "" {
				call = ")." + m[2] + "("
			}
			if in := strings.Contains(string(asked), call); in == (notRules[m[2]] != "") {
				t.Errorf("%s of %s: ask it in formRules, or say in notRules why not", m[2], file)
			}
		}
	}
	if found < 60 {
		t.Fatalf("found %d kinds of field and rules", found)
	}
}

// pickers are where the panel's pages ask for the records that a BelongsTo in
// each form offers.
var pickers = map[string]string{
	newRecord:    "/admin/api/r/people/options/friend_id",
	rowAction:    "/admin/api/r/people/options/friend_id",
	pageForm:     "/admin/api/pages/desk/forms/plain/options/friend_id",
	settingsPage: "/admin/api/settings/options/friend_id",
	profilePage:  "/admin/api/profile/options/friend_id",
}

// A BelongsTo offers its records in every form that takes one.
func TestAPickerOffersItsRecordsInEveryForm(t *testing.T) {
	picker := field.BelongsTo("friend_id", "people")
	for place := range formPlaces {
		if place = theForm(place); pickers[place] == "" && place != inRepeater { // which takes none: formRules
			t.Errorf("%s: say in pickers where its page asks for the records", place)
		}
	}
	for _, place := range slices.Sorted(maps.Keys(pickers)) {
		rule := formRule{fields: []field.Field{picker}}
		for form := range pickers {
			if form != place {
				rule.stops = append(rule.stops, form)
			}
		}
		rule.stops = append(rule.stops, inRepeater)
		p, _ := newFormPanel(t, rule)
		res := p.client.GetJSON(pickers[place])
		if res.Status != http.StatusOK || !strings.Contains(res.Body, fmt.Sprint(p.me.ID)) {
			t.Errorf("%s: its records are not offered: %d %s", place, res.Status, res.Body)
		}
		if other := p.client.GetJSON(strings.Replace(pickers[place], "friend_id", "text", 1)); other.Status != http.StatusNotFound {
			t.Errorf("%s: a field that picks nothing answers %d %s", place, other.Status, other.Body)
		}
	}
}

// A Translatable field without languages to hold would drop what is typed:
// the app does not start with one, in whichever form it stands.
func TestATranslatableFieldNeedsLanguagesInEveryForm(t *testing.T) {
	for place := range formPlaces {
		if place != theForm(place) {
			continue
		}
		var got action.Values
		var router *routing.Router
		options := formOptions([]field.Field{field.Text("text").Translatable()}, func(at string) bool { return at == place }, &got, &router)
		if _, err := laravel.New(options); err != nil && place != inRepeater {
			t.Errorf("%s: with two languages: %v", place, err)
		}
		languages = nil
		_, err := laravel.New(options)
		languages = []string{"en", "tr"}
		refused := err != nil && strings.Contains(err.Error(), "Config.ContentLocales")
		if place == inRepeater {
			refused = err != nil // with languages too: formRules
		}
		if !refused {
			t.Errorf("%s: it starts without languages: %v", place, err)
		}
	}
}

// unseenPeople are kept from who may see "settings" alone.
type unseenPeople struct{ admin.Base[Person] }

func (unseenPeople) Meta() admin.Meta       { return admin.Meta{Slug: "people"} }
func (unseenPeople) Table() []column.Column { return []column.Column{column.Text("id")} }
func (unseenPeople) Can(r *web.Request, _ admin.Op, _ *Person) error {
	return auth.Allow(r.Header.Get("May") != "settings" && r.Header.Get("May") != "nothing")
}

// The records of a picker on the settings and in the profile are only for who
// may open that form, sees the field and may see the records.
func TestAPickerOfThePanelsOwnFormsAsksWhoMaySee(t *testing.T) {
	may := func(what ...string) func(r *web.Request) bool {
		return func(r *web.Request) bool { return slices.Contains(what, r.Header.Get("May")) }
	}
	picker := field.BelongsTo("friend_id", "people").VisibleTo(may("everything", "settings"))
	client := laraveltest.New(t, laravel.Options{
		Drivers:    testDrivers,
		Migrations: testMigrations,
		Middleware: func(m *laravel.Middleware, _ *config.Config) { m.Web.Append(auth.Session[Person]{}) },
		Packages: []laravel.Package{admin.New(func(c *admin.Config) {
			c.CanAccess = func(r *web.Request) error { return auth.Allow(r.Header.Get("May") != "") }
			c.CanSettings = func(r *web.Request) error { return auth.Allow(r.Header.Get("May") != "nothing") }
			c.Resources = []admin.Resource{unseenPeople{}}
			c.Settings = []field.Field{picker}
			c.Profile = admin.Profile[Person](picker)
		})},
	}, laraveltest.Env(map[string]string{"DATABASE_URL": testDatabaseURL()}), resetIDs, laraveltest.RefreshDatabase)
	me := Person{Password: "x"}
	if err := model.Create(client.Context(), &me); err != nil {
		t.Fatal(err)
	}
	for who, want := range map[string]map[string]int{
		"everything": {settingsPage: http.StatusOK, profilePage: http.StatusOK},
		"settings":   {settingsPage: http.StatusForbidden, profilePage: http.StatusForbidden}, // not the people
		"the people": {settingsPage: http.StatusNotFound, profilePage: http.StatusNotFound},   // not the field
		"nothing":    {settingsPage: http.StatusForbidden, profilePage: http.StatusNotFound},
		"":           {settingsPage: http.StatusForbidden, profilePage: http.StatusForbidden}, // not the panel
	} {
		for place, status := range want {
			if res := client.ActingAs(&me).WithHeader("May", who).GetJSON(pickers[place]); res.Status != status {
				t.Errorf("%s, for who may see %q: %d, want %d: %s", place, who, res.Status, status, res.Body)
			}
		}
	}
}
