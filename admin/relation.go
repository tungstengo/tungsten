package admin

import (
	"cmp"
	"fmt"
	"net/http"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/column"
)

// Relation lists, on a record's detail page, the records of another
// resource that point at it. Build one with HasMany.
type Relation struct {
	spec RelationSpec
}

// RelationSpec is the relation as the frontend receives it in the schema.
type RelationSpec struct {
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
	return Relation{RelationSpec{Resource: resource, ForeignKey: foreignKey, Label: column.Humanize(resource)}}
}

// Label replaces the relation's heading, which defaults to the resource's.
func (rel Relation) Label(label string) Relation { rel.spec.Label = label; return rel }

// Spec returns the relation's description for the schema.
func (rel Relation) Spec() RelationSpec { return rel.spec }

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

func relationsOf(p *Panel, res Resource) []RelationSpec {
	out := []RelationSpec{}
	rr, ok := res.(relationResource)
	if !ok {
		return out
	}
	for _, rel := range rr.Relations() {
		spec := rel.spec
		if related, ok := p.bySlug[spec.Resource]; ok && spec.Label == column.Humanize(spec.Resource) {
			spec.Label = related.Meta().Label
		}
		out = append(out, spec)
	}
	return out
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

func detailOf(res Resource) []column.Spec {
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
	values, err := res.find(r, res, r.PathValue("id"), columnNames(cols))
	if err != nil {
		return failRecord(err)
	}

	rows := []map[string]any{values}
	labels, err := p.relationLabels(r, res, cols, rows)
	if err != nil {
		return web.Fail(err)
	}
	labels = imageURLs(r, cols, rows, labels)
	p.expandTranslations(res, cols, rows)

	// Rich text is cleaned after the translations are split, so each
	// language is cleaned as HTML rather than the JSON that holds them.
	for _, c := range cols {
		if c.Type == "rich_text" && values[c.Name] != nil {
			values[c.Name] = cleanRichText(values[c.Name])
		}
	}

	return web.JSON(map[string]any{"data": values, "labels": labels, "columns": cols})
}

// parentCondition reads ?parent=categories&parent_id=3 on a list request:
// the parent must declare a HasMany to this resource, and the parent record
// must be visible to the user, or the list answers 404.
func (p *Panel) parentCondition(r *web.Request, child Resource) (*condition, *web.Response) {
	slug := r.URL.Query().Get("parent")
	if slug == "" {
		return nil, nil
	}
	parent, ok := p.bySlug[slug]
	if !ok {
		return nil, web.Abort(http.StatusNotFound)
	}

	var fk string
	for _, rel := range relationsOf(p, parent) {
		if rel.Resource == child.Meta().Slug {
			fk = rel.ForeignKey
		}
	}
	if fk == "" {
		return nil, web.Abort(http.StatusNotFound)
	}

	id := r.URL.Query().Get("parent_id")
	if _, err := parent.find(r, parent, id, nil); err != nil {
		return nil, failRecord(err)
	}
	return &condition{Column: fk, Op: "=", Value: id}, nil
}
