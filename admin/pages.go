package admin

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"sync"

	"go.laravel.com/auth"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/admin/widget"
)

var pageSlug = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// pageModel stands in for a model behind a page's form, as settingsModel
// does for settings.
type pageModel struct{}

// Column and field types a page cannot show or take: they need a
// resource's table or storage disk. A BelongsTo field picks a record of the
// resource it names, through the form's own options endpoint.
var (
	pageColumnRefused = []string{"relation", "belongs_to_many", "image", "section"}
	pageFieldRefused  = []string{manyType, "file", "media", "tab", "step"}
)

// checkPages finds broken pages at startup: a bad or repeated slug, an
// empty table, a form without a name, a function or allowed fields.
func (p *Panel) checkPages() error {
	seen := map[string]bool{}
	for _, pg := range p.cfg.Pages {
		slug := readPage(pg).Def.Slug
		if !pageSlug.MatchString(slug) {
			return fmt.Errorf("admin: page slug %q must be lowercase letters, digits and dashes", slug)
		}
		if seen[slug] {
			return fmt.Errorf("admin: two pages use the slug %q", slug)
		}
		seen[slug] = true
		if readPage(pg).Def.Label == "" {
			return fmt.Errorf("admin: page %q has no label", slug)
		}
		forms := map[string]bool{}
		for i, b := range readPage(pg).Blocks {
			if err := checkBlock(slug, i, b, forms); err != nil {
				return err
			}
			for _, f := range readBlock(b).Fields {
				if fs := fieldDef(f); fs.Type == "belongs_to" && p.bySlug[fs.Resource] == nil {
					return fmt.Errorf("admin: page %q, form %q: field %s picks from %q, which is not a registered resource", slug, readBlock(b).Def.Name, fs.Name, fs.Resource)
				}
			}
		}
	}
	return nil
}

func checkBlock(slug string, i int, b page.Block, forms map[string]bool) error {
	s := readBlock(b).Def
	switch s.Type {
	case "widgets":
		if len(readBlock(b).Widgets) == 0 {
			return fmt.Errorf("admin: page %q, block %d: Widgets has no widgets", slug, i+1)
		}
	case "table":
		if len(readBlock(b).Columns) == 0 {
			return fmt.Errorf("admin: page %q, table %q has no Columns", slug, s.Label)
		}
		for _, c := range readBlock(b).Columns {
			if t := columnDef(c).Type; slices.Contains(pageColumnRefused, t) {
				return fmt.Errorf("admin: page %q, table %q: a %s column needs a resource and cannot go on a page", slug, s.Label, t)
			}
		}
	case "form":
		if s.Name == "" {
			return fmt.Errorf("admin: page %q, form %q has no name", slug, s.Label)
		}
		if forms[s.Name] {
			return fmt.Errorf("admin: page %q has two forms named %q", slug, s.Name)
		}
		forms[s.Name] = true
		if readBlock(b).Handle == nil {
			return fmt.Errorf("admin: page %q, form %q has no function", slug, s.Name)
		}
		names := map[string]bool{}
		for _, f := range readBlock(b).Fields {
			fs := fieldDef(f)
			if slices.Contains(pageFieldRefused, fs.Type) {
				return fmt.Errorf("admin: page %q, form %q: a %s field cannot go on a page form", slug, s.Name, fs.Type)
			}
			if fs.Rules.Unique != "" {
				return fmt.Errorf("admin: page %q, form %q: field %s cannot be Unique", slug, s.Name, fs.Name)
			}
			if !fieldDef(f).IsInput() {
				continue
			}
			if fs.Name == "" || names[fs.Name] {
				return fmt.Errorf("admin: page %q, form %q: every field needs its own name (%q)", slug, s.Name, fs.Name)
			}
			names[fs.Name] = true
		}
	case "markdown":
	default:
		return fmt.Errorf("admin: page %q, block %d has no type; build it with page.Widgets, Markdown, Table or Form", slug, i+1)
	}
	return nil
}

// pagesFor lists the pages the request's user may open, in menu order.
func (p *Panel) pagesFor(r *web.Request) []def.Page {
	out := []def.Page{}
	for _, pg := range p.cfg.Pages {
		if p.pageAllowed(r, pg) == nil {
			out = append(out, readPage(pg).Def)
		}
	}
	return sayAll(r, out, sayPage)
}

func (p *Panel) pageOf(r *web.Request) (page.Page, *web.Response) {
	i := slices.IndexFunc(p.cfg.Pages, func(pg page.Page) bool { return readPage(pg).Def.Slug == r.PathValue("page") })
	if i < 0 {
		return page.Page{}, web.Abort(http.StatusNotFound)
	}
	pg := p.cfg.Pages[i]
	if err := p.pageAllowed(r, pg); err != nil {
		return page.Page{}, web.Fail(err)
	}
	return pg, nil
}

// pageAllowed runs the page's Can; with a role matrix, a page without one is
// the super role's, as nothing outside the matrix is given to other roles.
func (p *Panel) pageAllowed(r *web.Request, pg page.Page) error {
	if readPage(pg).Can == nil && p.cfg.Roles != nil {
		return superOnly(r)
	}
	return readPage(pg).Allowed(r)
}

type blockData struct {
	def.Block
	Widgets []*widgetData    `json:"widgets,omitempty"`
	Text    string           `json:"text,omitempty"`
	Columns []def.Column     `json:"columns,omitempty"`
	Rows    []map[string]any `json:"rows,omitempty"`
	Form    []def.Field      `json:"form,omitempty"`
	Values  map[string]any   `json:"values,omitempty"`
	// Failed hides one broken block instead of failing the page.
	Failed bool `json:"failed,omitempty"`
}

// showPage answers GET {path}/api/pages/{page}: the page and each block
// with its data. A block whose function fails is logged and shown as
// failed; the rest of the page still loads.
func (p *Panel) showPage(r *web.Request) *web.Response {
	pg, resp := p.pageOf(r)
	if resp != nil {
		return resp
	}
	blocks := make([]blockData, 0, len(readPage(pg).Blocks))
	for _, b := range readPage(pg).Blocks {
		d, err := blockOf(r, b)
		if err != nil {
			slog.ErrorContext(r, "admin: page block failed", "page", readPage(pg).Def.Slug, "block", readBlock(b).Def.Label, "error", err)
			d = blockData{Block: readBlock(b).Def, Failed: true}
		}
		sayBlock(r, &d.Block)
		if d.Block.Text != "" {
			d.Text = d.Block.Text
		}
		blocks = append(blocks, d)
	}
	about := readPage(pg).Def
	sayPage(r, &about)
	return lg.JSON(map[string]any{"page": about, "blocks": blocks})
}

func blockOf(r *web.Request, b page.Block) (blockData, error) {
	d := blockData{Block: readBlock(b).Def}
	switch d.Type {
	case "widgets":
		d.Widgets = widgetsData(r, readBlock(b).Widgets)
	case "markdown":
		text, err := readBlock(b).Text(r)
		if err != nil {
			return d, err
		}
		d.Text = text
	case "table":
		rows, err := readBlock(b).Rows(r)
		if err != nil {
			return d, err
		}
		for _, c := range readBlock(b).Columns {
			if s := columnDef(c); columnVisible(r, s) {
				sayColumn(r, &s)
				d.Columns = append(d.Columns, s)
			}
		}
		// Only the visible columns' values reach the browser.
		d.Rows = make([]map[string]any, len(rows))
		for i, row := range rows {
			kept := make(map[string]any, len(d.Columns))
			for _, c := range d.Columns {
				kept[c.Name] = row[c.Name]
			}
			d.Rows[i] = kept
		}
		cleanRichColumns(d.Columns, d.Rows)
	case "form":
		fields := visibleFields(r, readBlock(b).Fields)
		d.Form = fieldSpecs(r, fields)
		d.Values = map[string]any{}
		for _, f := range fields {
			if s := fieldDef(f); fieldDef(f).IsInput() && s.Default != nil {
				d.Values[s.Name] = s.Default
			}
		}
	}
	return d, nil
}

// runPageForm answers POST {path}/api/pages/{page}/forms/{form}: the
// values go through the fields' rules, then the form's function runs.
func (p *Panel) runPageForm(r *web.Request) *web.Response {
	pg, resp := p.pageOf(r)
	if resp != nil {
		return resp
	}
	i := slices.IndexFunc(readPage(pg).Blocks, func(b page.Block) bool {
		return readBlock(b).Def.Type == "form" && readBlock(b).Def.Name == r.PathValue("form")
	})
	if i < 0 {
		return web.Abort(http.StatusNotFound)
	}
	b := readPage(pg).Blocks[i]
	body, resp := readBody(r)
	if resp != nil {
		return resp
	}
	res := formOnly[pageModel]{slug: "page " + readPage(pg).Def.Slug}
	fields := visibleFields(r, readBlock(b).Fields)
	values, errs, err := p.formInput(r, res, fields, body, "")
	if err != nil {
		return web.Fail(err)
	}
	if len(errs) > 0 {
		return invalid(errs)
	}
	result, err := readBlock(b).Handle(r, action.Input{Values: values})
	if resp := refusedValue(r, err, fields); resp != nil {
		return resp
	}
	if err != nil {
		return failRecord(err, fields...)
	}
	return answerResult(result, 0)
}

// widgetsData runs each widget; a failing one is logged and marked failed.
// One whose function refuses the user (auth.Deny) is not theirs to know of.
func widgetsData(r *web.Request, widgets []widget.Widget) []*widgetData {
	// The widgets run side by side: the dashboard waits for the slowest,
	// not for all of them in turn.
	var shown []widget.Widget
	for _, w := range widgets {
		if v := widgetDef(w).Visible; v != nil && !v(r) {
			continue
		}
		// A resource widget is for those who may see the resource.
		if slug := widgetDef(w).Resource; slug != "" && !CanView(slug)(r) {
			continue
		}
		shown = append(shown, w)
	}
	out := make([]*widgetData, len(shown))
	var wg sync.WaitGroup
	for i, w := range shown {
		wg.Go(func() {
			about := widgetDef(w)
			var data any
			err := sheltered(func() (err error) {
				sayWidget(r, &about)
				data, err = widgetValue(r, i, w)
				return err
			})
			if _, refused := errors.AsType[*auth.Denial](err); refused {
				return
			}
			if err != nil {
				slog.ErrorContext(r, "admin: widget failed", append([]any{"widget", widgetDef(w).Label, "error", err}, stackOf(err)...)...)
				out[i] = &widgetData{Widget: about, Failed: true}
				return
			}
			out[i] = &widgetData{Widget: about, Data: data}
		})
	}
	wg.Wait()
	return slices.DeleteFunc(out, func(w *widgetData) bool { return w == nil })
}

// widgetValue runs a widget, or takes its kept value when it has CacheFor:
// per page, user, tenant and language, since two pages may each have a
// widget of one label, and a widget may count only what its user sees, and
// name it with lang.Get.
func widgetValue(r *web.Request, i int, w widget.Widget) (any, error) {
	ttl := widgetDef(w).Cache
	if ttl <= 0 {
		return w.Data(r)
	}
	tenant := ""
	if t, ok := CurrentTenant(r); ok {
		tenant = fmt.Sprint(t.ID)
	}
	return rememberedFor(r, ttl, false, "widget", widgetDef(w).Label, fmt.Sprint(i), []any{r.URL.Path, auth.ID(r), tenant, lang.Locale(r)}, func() (any, error) { return w.Data(r) })
}

// pageFieldOptions answers GET {path}/api/pages/{page}/forms/{form}/options/{field}:
// the records a page form's BelongsTo field offers, from the resource it
// names. Who may open the page and view that resource gets them, as its
// list shows them: its Query and tenant apply.
func (p *Panel) pageFieldOptions(r *web.Request) *web.Response {
	pg, resp := p.pageOf(r)
	if resp != nil {
		return resp
	}
	var fields []field.Field
	for _, b := range readPage(pg).Blocks {
		if readBlock(b).Def.Type == "form" && readBlock(b).Def.Name == r.PathValue("form") {
			fields = readBlock(b).Fields
		}
	}
	return p.pickerOptions(r, fields)
}

// pickerOptions answers a BelongsTo of a form that is no resource's, a
// page's, the settings' or the profile's, with the records it offers.
func (p *Panel) pickerOptions(r *web.Request, fields []field.Field) *web.Response {
	var spec *def.Field
	for _, f := range visibleFields(r, fields) {
		if s := fieldDef(f); s.Name == r.PathValue("field") && s.Type == "belongs_to" {
			spec = &s
		}
	}
	if spec == nil {
		return web.Abort(http.StatusNotFound)
	}
	// Such a form has no resource of its own whose view right would cover
	// the records it offers: the user must be allowed to see them.
	if related := p.bySlug[spec.Resource]; related != nil {
		if err := related.permits(r, related, OpView); err != nil {
			return web.Fail(err)
		}
	}
	return p.optionsOf(r, spec.Resource, spec.Display)
}
