package admin

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// A resource's optional methods (Query, Can, Form, Filters, ...) are found
// by their signatures. One written with a slightly different signature (a
// Can taking a model value instead of a pointer, a Query on the wrong
// builder, a pointer receiver on a resource registered as a value) would
// silently not be called: a Can that is never asked allows everything. So
// at startup every known name is checked, and a method that has the name
// but not the shape stops the app with the shape it needs. So does one that
// was meant for another name (Scope for Query) while the resource has no
// method of the right one: the filter it writes would never be applied, and
// everyone would see every record.

type optionalMethod struct {
	name string
	// fits reports whether the resource has the method with the right
	// signature.
	fits func(Resource) bool
	want string
	// like tells whether a method of another name was meant to be this one;
	// nil for one whose shape a helper of the app's may well have too (a
	// list of columns that Table and Detail share, a question about the
	// request).
	like func(name string, method reflect.Type) bool
}

// returns is like for a method known by the list it returns.
func returns[List any](_ string, method reflect.Type) bool {
	return method.NumIn() == 1 && method.NumOut() == 1 && method.Out(0) == reflect.TypeFor[List]()
}

// queryLike and canLike take in more than the exact shape, as these two
// keep records from people: a method that narrows the model's query, one
// that is asked about an operation, and a CanEdit or CanView of the request.
func queryLike[T any](_ string, method reflect.Type) bool {
	query := reflect.TypeFor[*model.Builder[T]]()
	return takes(method, query) && method.NumOut() > 0 && method.Out(0) == query
}

func canLike(name string, method reflect.Type) bool {
	return takes(method, reflect.TypeFor[Op]()) || strings.HasPrefix(name, "Can") && takes(method, reflect.TypeFor[*web.Request]())
}

// takes tells whether the method has a parameter of the type; the first is
// its receiver.
func takes(method, param reflect.Type) bool {
	for i := 1; i < method.NumIn(); i++ {
		if method.In(i) == param {
			return true
		}
	}
	return false
}

var optionalMethods = []optionalMethod{
	{"Form", func(r Resource) bool { _, ok := r.(formResource); return ok }, "Form() []field.Field", returns[[]field.Field]},
	{"Detail", func(r Resource) bool { _, ok := r.(detailResource); return ok }, "Detail() []column.Column", nil},
	{"Filters", func(r Resource) bool { _, ok := r.(filterResource); return ok }, "Filters() []filter.Filter", returns[[]filter.Filter]},
	{"Actions", func(r Resource) bool { _, ok := r.(actionResource); return ok }, "Actions() []action.Action", returns[[]action.Action]},
	{"Tabs", func(r Resource) bool { _, ok := r.(tabResource); return ok }, "Tabs() []admin.Tab", returns[[]Tab]},
	{"Relations", func(r Resource) bool { _, ok := r.(relationResource); return ok }, "Relations() []admin.Relation", returns[[]Relation]},
	{"InMenu", func(r Resource) bool { _, ok := r.(menuResource); return ok }, "InMenu(r *web.Request) bool", nil},
}

// checkMethods finds optional methods whose signature does not fit, at
// startup.
func (p *Panel) checkMethods() error {
	for _, res := range p.cfg.Resources {
		t := reflect.TypeOf(res)
		name := t.Name()
		if name == "" {
			name = t.String()
		}
		for _, m := range res.typedMethods() {
			if err := methodFits(res, t, name, m); err != nil {
				return err
			}
		}
		for _, m := range optionalMethods {
			if err := methodFits(res, t, name, m); err != nil {
				return err
			}
		}
	}
	return nil
}

func methodFits(res Resource, t reflect.Type, name string, m optionalMethod) error {
	if m.fits(res) {
		return nil
	}
	if found, ok := t.MethodByName(m.name); ok {
		return fmt.Errorf("admin: %s.%s is %s, but the panel calls %s; with any other signature it is never called", name, m.name, signature(found.Type), m.want)
	}
	if t.Kind() != reflect.Pointer {
		if _, ok := reflect.PointerTo(t).MethodByName(m.name); ok {
			return fmt.Errorf("admin: %s.%s has a pointer receiver, but the resource is registered as a value (%s{}); give the method a value receiver, or register &%s{}", name, m.name, name, name)
		}
	}
	if m.like == nil {
		return nil
	}
	if t.Kind() != reflect.Pointer {
		t = reflect.PointerTo(t)
	}
	for i := range t.NumMethod() {
		if other := t.Method(i); m.like(other.Name, other.Type) {
			return fmt.Errorf("admin: %s.%s looks like %s, which %s does not have, and the panel never calls it; name it %s, or if it is a helper of your own, start its name with a small letter", name, other.Name, m.want, name, m.name)
		}
	}
	return nil
}

// signature prints a method's type without its receiver.
func signature(t reflect.Type) string {
	s := "func("
	for i := 1; i < t.NumIn(); i++ {
		if i > 1 {
			s += ", "
		}
		s += t.In(i).String()
	}
	s += ")"
	switch t.NumOut() {
	case 0:
	case 1:
		s += " " + t.Out(0).String()
	default:
		s += " ("
		for i := 0; i < t.NumOut(); i++ {
			if i > 0 {
				s += ", "
			}
			s += t.Out(i).String()
		}
		s += ")"
	}
	return s
}

// checkBuilds runs each resource's table, form, filters, actions, tabs and
// detail once at startup. A builder that panics, such as Options given a
// type it does not take, then stops the app with the resource's name
// instead of failing a page later.
func (p *Panel) checkBuilds() error {
	for _, res := range p.cfg.Resources {
		for _, part := range []struct {
			name  string
			build func()
		}{
			{"Table", func() { res.Table() }},
			{"Form", func() { formOf(res) }},
			{"Filters", func() { filtersOf(res) }},
			{"Actions", func() { actionsOf(res) }},
			{"Tabs", func() { tabsOf(res) }},
			{"Detail", func() { detailOf(res) }},
		} {
			if err := built(part.build); err != nil {
				return fmt.Errorf("admin: %s of %q: %v", part.name, res.Meta().Slug, err)
			}
		}
		if err := p.checkDisplays(res); err != nil {
			return err
		}
	}
	return nil
}

// checkDisplays finds a BelongsTo column or filter whose Display is not a
// column of the resource it points to, which would fail every page that
// labels it. Without Display the panel picks one (displayColumn). A field's
// is checked with its form (checkDisplay).
func (p *Panel) checkDisplays(res Resource) error {
	type link struct{ name, resource, display string }
	var links []link
	for _, c := range res.Table() {
		links = append(links, link{columnDef(c).Name, columnDef(c).Resource, columnDef(c).Display})
	}
	for _, c := range detailOf(res) {
		links = append(links, link{c.Name, c.Resource, c.Display})
	}
	for _, f := range filtersOf(res) {
		links = append(links, link{f.Name, f.Resource, f.Display})
	}
	specs := detailOf(res)
	for _, c := range res.Table() {
		specs = append(specs, columnDef(c))
	}
	for _, c := range specs {
		for v, tone := range c.Tones {
			if !slices.Contains(column.BadgeTones(), tone) {
				return fmt.Errorf("admin: column %s of %q gives %q the tone %q; tones are %s", c.Name, res.Meta().Slug, v, tone, strings.Join(column.BadgeTones(), ", "))
			}
		}
	}
	for _, l := range links {
		if err := p.displays(l.name, strconv.Quote(res.Meta().Slug), l.resource, l.display); err != nil {
			return err
		}
	}
	return nil
}

// displays checks that display, the name shown for a linked record, is a
// column of the resource linked to.
func (p *Panel) displays(name, of, resource, display string) error {
	related, ok := p.bySlug[resource]
	if display == "" || !ok || lg.HasColumn(related.modelType(), display) {
		return nil
	}
	return fmt.Errorf("admin: %s of %s shows %q of %q, which is not a column of %s", name, of, display, resource, related.modelType().Name())
}

// built runs build, turning a panic into an error.
func built(build func()) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("%v", v)
		}
	}()
	build()
	return nil
}
