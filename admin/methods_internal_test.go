package admin

import (
	"reflect"
	"strings"
	"testing"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"
)

type item struct {
	ID   int64
	Name string
}

// canByValue's Can takes the record by value: never called before the
// check, so it allowed everything.
type canByValue struct{ Base[item] }

func (canByValue) Meta() Meta                                   { return Meta{Slug: "items"} }
func (canByValue) Table() []column.Column                       { return nil }
func (canByValue) Can(r *web.Request, op Op, record item) error { return nil }

// canOnPointer has the right Can on a pointer receiver, registered as a
// value.
type canOnPointer struct{ Base[item] }

func (canOnPointer) Meta() Meta                                     { return Meta{Slug: "items"} }
func (canOnPointer) Table() []column.Column                         { return nil }
func (*canOnPointer) Can(r *web.Request, op Op, record *item) error { return nil }

// formWrongType returns column specs from Form.
type formWrongType struct{ Base[item] }

func (formWrongType) Meta() Meta             { return Meta{Slug: "items"} }
func (formWrongType) Table() []column.Column { return nil }
func (formWrongType) Form() []column.Column  { return nil }

// fine has every optional method right.
type fine struct{ Base[item] }

func (fine) Meta() Meta                                    { return Meta{Slug: "items"} }
func (fine) Table() []column.Column                        { return nil }
func (fine) Form() []field.Field                           { return nil }
func (fine) Can(r *web.Request, op Op, record *item) error { return nil }

type inMenuOfNothing struct{ fine }

func (inMenuOfNothing) InMenu() bool { return false }

func TestOptionalMethodsMustFit(t *testing.T) {
	cases := map[string]struct {
		res  Resource
		want string
	}{
		"fine":              {fine{}, ""},
		"fine as pointer":   {&canOnPointer{}, ""},
		"Can by value":      {canByValue{}, "canByValue.Can is func(*web.Request, admin.Op, admin.item) error, but the panel calls Can(r *web.Request, op admin.Op, record *admin.item) error"},
		"wrong and pointer": {&canByValue{}, "canByValue.Can is func(*web.Request, admin.Op, admin.item) error"},
		"Can on a pointer":  {canOnPointer{}, "pointer receiver"},
		"Form of columns":   {formWrongType{}, "Form() []field.Field"},
		"InMenu of nothing": {inMenuOfNothing{}, "the panel calls InMenu(r *web.Request) bool"},
	}
	for name, c := range cases {
		err := (&Panel{cfg: Config{Resources: []Resource{c.res}}}).checkMethods()
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: got %v, want an error with %q", name, err, c.want)
		}
	}
}

type unhandledAction struct{ Base[item] }

func (unhandledAction) Meta() Meta             { return Meta{Slug: "items"} }
func (unhandledAction) Table() []column.Column { return nil }
func (unhandledAction) Actions() []action.Action {
	return []action.Action{action.Bulk("archive", "Archive")}
}

func TestActionsNeedHandle(t *testing.T) {
	err := (&Panel{cfg: Config{Resources: []Resource{unhandledAction{}}}}).checkActions()
	if err == nil || !strings.Contains(err.Error(), `action "archive" of items has no Handle`) {
		t.Fatalf("an action without Handle passed: %v", err)
	}
}

type uploadingAction struct{ Base[item] }

func (uploadingAction) Meta() Meta             { return Meta{Slug: "items"} }
func (uploadingAction) Table() []column.Column { return nil }
func (uploadingAction) Actions() []action.Action {
	return []action.Action{action.Row("attach", "Attach").Form(field.File("scan")).Handle(func(*web.Request, action.Input) (action.Result, error) {
		return action.Result{}, nil
	})}
}

// The upload endpoint knows only resource forms, so a file in an action's
// form could never be uploaded: it is refused at startup.
func TestActionFormsCannotUpload(t *testing.T) {
	err := (&Panel{cfg: Config{Resources: []Resource{uploadingAction{}}}}).checkActions()
	if err == nil || !strings.Contains(err.Error(), "uploads go in a resource's form") {
		t.Fatalf("an action with a file field passed: %v", err)
	}
}

type panickyFilters struct{ Base[item] }

func (panickyFilters) Meta() Meta             { return Meta{Slug: "items"} }
func (panickyFilters) Table() []column.Column { return nil }
func (panickyFilters) Filters() []filter.Filter {
	return []filter.Filter{filter.Select("kind").Options(42)}
}

func TestBuilderPanicsStopStartup(t *testing.T) {
	err := (&Panel{cfg: Config{Resources: []Resource{panickyFilters{}}}}).checkBuilds()
	if err == nil || !strings.Contains(err.Error(), `Filters of "items": filter: Options takes`) {
		t.Fatalf("a panicking filter passed startup: %v", err)
	}
	// One list of options serves a form and a filter.
	opts := []field.Option{{Value: "a", Label: "A"}}
	if got := filterDef(filter.Select("kind").Options(opts)).Options; len(got) != 1 || got[0].Label != "A" {
		t.Fatalf("field options in a filter: %v", got)
	}
}

type order struct {
	ID     int64
	Number string
}

type orders struct{ Base[order] }

func (orders) Meta() Meta             { return Meta{Slug: "orders"} }
func (orders) Table() []column.Column { return []column.Column{column.Text("number")} }

type orderLines struct {
	Base[item]
	display string
}

func (orderLines) Meta() Meta { return Meta{Slug: "lines"} }
func (l orderLines) Table() []column.Column {
	return []column.Column{column.BelongsTo("order_id", "orders").Display(l.display)}
}

func TestDisplayColumns(t *testing.T) {
	p := &Panel{cfg: Config{Resources: []Resource{orders{}, orderLines{display: "name"}}}}
	p.bySlug = map[string]Resource{"orders": orders{}, "lines": orderLines{display: "name"}}
	if err := p.checkBuilds(); err == nil || !strings.Contains(err.Error(), `order_id of "lines" shows "name" of "orders", which is not a column of order`) {
		t.Fatalf("a Display that is not a column passed: %v", err)
	}
	p.cfg.Resources[1], p.bySlug["lines"] = orderLines{}, orderLines{}
	if err := p.checkBuilds(); err != nil {
		t.Fatalf("without Display: %v", err)
	}
	// Without Display the panel picks the column that names the row.
	for typ, want := range map[reflect.Type]string{
		reflect.TypeFor[order]():              "number",
		reflect.TypeFor[item]():               "name",
		reflect.TypeFor[struct{ ID int64 }](): "id",
	} {
		if got := displayColumn(typ, ""); got != want {
			t.Errorf("displayColumn(%v) = %q, want %q", typ, got, want)
		}
	}
	if got := displayColumn(reflect.TypeFor[order](), "id"); got != "id" {
		t.Errorf("an explicit Display is kept, got %q", got)
	}
}

type whenAction struct {
	Base[item]
	when   string
	header bool
}

func (whenAction) Meta() Meta             { return Meta{Slug: "items"} }
func (whenAction) Table() []column.Column { return nil }
func (w whenAction) Actions() []action.Action {
	none := func(*web.Request, action.Input) (action.Result, error) { return action.Result{}, nil }
	a := action.Row("close", "Close")
	if w.header {
		a = action.Header("close", "Close")
	}
	return []action.Action{a.When(w.when, "open").Handle(none)}
}

// A When rule on a column the model lacks, or on an action that runs on no
// record, stops the app at startup.
func TestActionWhenIsCheckedAtStartup(t *testing.T) {
	for _, c := range []struct {
		res  whenAction
		want string
	}{
		{whenAction{when: "state"}, `shown When "state", which is not a column`},
		{whenAction{when: "id", header: true}, `header action "close" of items has a When rule`},
		{whenAction{when: "id"}, ""},
	} {
		err := (&Panel{cfg: Config{Resources: []Resource{c.res}}}).checkActions()
		if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
			t.Errorf("%+v: got %v, want %q", c.res, err, c.want)
		}
	}
}
