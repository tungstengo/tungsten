package admin

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// A resource's optional methods (Query, Can, Form, Filters, ...) are found
// by their signatures. One written with a slightly different signature (a
// Can taking a model value instead of a pointer, a Query on the wrong
// builder, a pointer receiver on a resource registered as a value) would
// silently not be called: a Can that is never asked allows everything. So
// at startup every known name is checked, and a method that has the name
// but not the shape stops the app with the shape it needs.

type optionalMethod struct {
	name string
	// fits reports whether the resource has the method with the right
	// signature.
	fits func(Resource) bool
	want string
}

var optionalMethods = []optionalMethod{
	{"Form", func(r Resource) bool { _, ok := r.(formResource); return ok }, "Form() []field.Field"},
	{"Detail", func(r Resource) bool { _, ok := r.(detailResource); return ok }, "Detail() []column.Column"},
	{"Filters", func(r Resource) bool { _, ok := r.(filterResource); return ok }, "Filters() []filter.Filter"},
	{"Actions", func(r Resource) bool { _, ok := r.(actionResource); return ok }, "Actions() []action.Action"},
	{"Tabs", func(r Resource) bool { _, ok := r.(tabResource); return ok }, "Tabs() []admin.Tab"},
	{"Relations", func(r Resource) bool { _, ok := r.(relationResource); return ok }, "Relations() []admin.Relation"},
	{"InMenu", func(r Resource) bool { _, ok := r.(menuResource); return ok }, "InMenu(r *web.Request) bool"},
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

// checkDisplays finds a BelongsTo column, field or filter whose Display is
// not a column of the resource it points to, which would fail every page
// that labels it. Without Display the panel picks one (displayColumn).
func (p *Panel) checkDisplays(res Resource) error {
	type link struct{ name, resource, display string }
	var links []link
	for _, c := range res.Table() {
		links = append(links, link{columnDef(c).Name, columnDef(c).Resource, columnDef(c).Display})
	}
	for _, c := range detailOf(res) {
		links = append(links, link{c.Name, c.Resource, c.Display})
	}
	for _, f := range formOf(res) {
		links = append(links, link{fieldDef(f).Name, fieldDef(f).Resource, fieldDef(f).Display})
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
		related, ok := p.bySlug[l.resource]
		if l.display == "" || !ok {
			continue
		}
		if !lg.HasColumn(related.modelType(), l.display) {
			return fmt.Errorf("admin: %s of %q shows %q of %q, which is not a column of %s", l.name, res.Meta().Slug, l.display, l.resource, related.modelType().Name())
		}
	}
	return nil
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
