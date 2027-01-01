package admin

import (
	"cmp"
	"fmt"
	"net/http"
	"slices"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// Relation lists, on a record's detail page, the records of another
// resource that point at it. Build one with HasMany.
type Relation struct {
	spec relationSpec
}

// relationSpec is the relation as the frontend receives it in the schema.
type relationSpec struct {
	// Resource is the related resource's slug, e.g. "companies".
	Resource string `json:"resource"`
	// ForeignKey is its column holding this record's id, e.g. "category_id".
	ForeignKey string `json:"foreign_key"`
	Label      string `json:"label"`
}

// HasMany shows the records of resource whose foreignKey column holds the
// viewed record's id, e.g. a category's companies:
//
//	func (Categories) Relations() []admin.Relation {
//		return []admin.Relation{admin.HasMany("companies", "category_id")}
//	}
func HasMany(resource, foreignKey string) Relation {
	return Relation{relationSpec{Resource: resource, ForeignKey: foreignKey, Label: def.Humanize(resource)}}
}

// Label replaces the relation's heading, which defaults to the resource's.
func (rel Relation) Label(label string) Relation { rel.spec.Label = label; return rel }

type relationResource interface {
	Resource
	Relations() []Relation
}

// detailResource is a Resource with its own detail layout; without it the
// detail page shows the Table columns.
type detailResource interface {
	Resource
	Detail() []column.Column
}

func relationsOf(p *Panel, res Resource) []relationSpec {
	out := []relationSpec{}
	rr, ok := res.(relationResource)
	if !ok {
		return out
	}
	for _, rel := range rr.Relations() {
		spec := rel.spec
		if related, ok := p.bySlug[spec.Resource]; ok && spec.Label == def.Humanize(spec.Resource) {
			spec.Label = related.Meta().Label
		}
		out = append(out, spec)
	}
	return out
}

// relationsFor drops the relations to a resource this user may not view, whose
// name alone says something, and those by a column that the related resource
// hides from them: the list of one record's rows tells its value.
func relationsFor(r *web.Request, p *Panel, res Resource) []relationSpec {
	return slices.DeleteFunc(relationsOf(p, res), func(rel relationSpec) bool {
		child, ok := p.bySlug[rel.Resource]
		return ok && (child.permits(r, child, OpView) != nil || slices.Contains(hiddenValues(r, child), rel.ForeignKey))
	})
}

// checkDetails rejects layouts the UI could not draw: a Section in a table,
// or a detail grid outside 1–4 columns.
func (p *Panel) checkDetails() error {
	for _, res := range p.cfg.Resources {
		slug := res.Meta().Slug
		for _, c := range specs(res.Table()) {
			if c.Type == "section" {
				return fmt.Errorf("admin: Table() of %q has a Section %q; sections belong in Detail()", slug, c.Label)
			}
		}
		for _, c := range detailOf(res) {
			if c.Columns < 0 || c.Columns > 4 || c.Span < 0 || c.Span > 4 {
				return fmt.Errorf("admin: Detail() of %q: %q has Columns or Span outside 1 to 4", slug, cmp.Or(c.Name, c.Label))
			}
		}
	}
	return nil
}

// checkRelated stops the app when a field, column, filter, action form or
// relation names a resource that is not registered, at startup rather than
// when someone first opens the screen.
func (p *Panel) checkRelated() error {
	check := func(slug, part, name, related string) error {
		if related == "" {
			return nil
		}
		if _, ok := p.bySlug[related]; ok {
			return nil
		}
		return fmt.Errorf("admin: %s %s of %q names resource %q, which is not registered; add it to Config.Resources (or a plugin's), or fix the slug", part, name, slug, related)
	}
	for _, res := range p.cfg.Resources {
		slug := res.Meta().Slug
		for _, f := range formOf(res) {
			if err := check(slug, "field", fieldDef(f).Name, fieldDef(f).Resource); err != nil {
				return err
			}
		}
		for _, c := range append(specs(res.Table()), detailOf(res)...) {
			if err := check(slug, "column", c.Name, c.Resource); err != nil {
				return err
			}
		}
		for _, f := range filtersOf(res) {
			if err := check(slug, "filter", f.Name, f.Resource); err != nil {
				return err
			}
		}
		for _, a := range actionsOf(res) {
			for _, f := range readAction(a).Fields {
				if err := check(slug, "action "+readAction(a).Def.Name+"'s field", fieldDef(f).Name, fieldDef(f).Resource); err != nil {
					return err
				}
			}
		}
		if rr, ok := res.(relationResource); ok {
			for _, rel := range rr.Relations() {
				if err := check(slug, "relation", rel.spec.ForeignKey, rel.spec.Resource); err != nil {
					return err
				}
				if model := p.bySlug[rel.spec.Resource].modelType(); !lg.HasColumn(model, rel.spec.ForeignKey) {
					return fmt.Errorf("admin: HasMany(%q, %q) of %q names a column that %s does not have; it takes the column of %q that holds this record's id", rel.spec.Resource, rel.spec.ForeignKey, slug, model.Name(), rel.spec.Resource)
				}
			}
		}
	}
	for _, f := range p.cfg.Settings {
		if err := check("settings", "field", fieldDef(f).Name, fieldDef(f).Resource); err != nil {
			return err
		}
	}
	if p.cfg.Profile != nil {
		for _, f := range p.cfg.Profile.fields {
			if err := check("profile", "field", fieldDef(f).Name, fieldDef(f).Resource); err != nil {
				return err
			}
		}
	}
	return nil
}

func detailOf(res Resource) []def.Column {
	if d, ok := res.(detailResource); ok {
		return specs(d.Detail())
	}
	return specs(res.Table())
}

// view answers GET {path}/api/view/{resource}/{id}: the record's detail
// columns with relation labels and file URLs. Read-only resources have one too.
func (p *Panel) view(r *web.Request) *web.Response {
	res, ok := p.bySlug[r.PathValue("resource")]
	if !ok {
		return web.Abort(http.StatusNotFound)
	}
	cols := detailFor(r, res)
	values, err := res.find(r, res, r.PathValue("id"), withConditions(res, columnNames(cols)))
	if err != nil {
		return failRecord(err)
	}
	markUnavailable(r, res, []map[string]any{values}, append(columnNames(cols), "id"))

	rows := []map[string]any{values}
	labels, err := p.relationLabels(r, res, cols, rows)
	if err != nil {
		return web.Fail(err)
	}
	labels = p.imageURLs(r, res, cols, rows, labels)
	p.expandTranslations(res, cols, rows)

	// Rich text is cleaned after the translations are split, so each
	// language is cleaned as HTML rather than the JSON that holds them.
	for _, c := range cols {
		if c.Type == "rich_text" && values[c.Name] != nil {
			values[c.Name] = cleanRichText(values[c.Name])
		}
	}

	answer := map[string]any{"data": values, "labels": labels, "columns": sayAll(r, cols, sayColumn)}
	waiting, err := p.waitingFields(r, res, r.PathValue("id"), cols)
	if err != nil {
		return failRecord(err)
	}
	if len(waiting) > 0 {
		answer["waiting"] = waiting
	}
	return lg.JSON(answer)
}

// waitingFields names the columns whose form field this record does not show,
// as its VisibleWhen condition does not hold. The page offers no pencil for
// them: a save leaves such a field out.
func (p *Panel) waitingFields(r *web.Request, res Resource, key string, cols []def.Column) ([]string, error) {
	fields := formFor(r, res)
	asked := slices.DeleteFunc(slices.Clone(fields), func(f field.Field) bool {
		return fieldDef(f).When == nil || !slices.Contains(columnNames(cols), fieldDef(f).Name)
	})
	if len(asked) == 0 {
		return nil, nil
	}
	shown, err := (&formTaker{p: p, r: r, res: res, key: key}).visibility(fields, nil)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range asked {
		if !shown(fieldDef(f)) {
			out = append(out, fieldDef(f).Name)
		}
	}
	return out, nil
}

// parentCondition reads ?parent=categories&parent_id=3&parent_by=category_id
// on a list request, or on a create from the parent's page: the parent must
// declare a HasMany to this resource by that column (the first one it has,
// when the request names none), and the parent record must be visible to the
// user, or the answer is a 404.
func (p *Panel) parentCondition(r *web.Request, child Resource) (*condition, *web.Response) {
	slug := r.URL.Query().Get("parent")
	if slug == "" {
		return nil, nil
	}
	parent, ok := p.bySlug[slug]
	if !ok {
		return nil, web.Abort(http.StatusNotFound)
	}

	by := r.URL.Query().Get("parent_by")
	relations := relationsFor(r, p, parent)
	at := slices.IndexFunc(relations, func(rel relationSpec) bool {
		return rel.Resource == child.Meta().Slug && (by == "" || rel.ForeignKey == by)
	})
	if at < 0 {
		return nil, web.Abort(http.StatusNotFound)
	}

	id := r.URL.Query().Get("parent_id")
	if _, err := parent.find(r, parent, id, nil); err != nil {
		return nil, failRecord(err)
	}
	return &condition{Column: relations[at].ForeignKey, Op: "=", Value: id}, nil
}
