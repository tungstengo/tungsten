package admin

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// Saved views are a user's own named lists: the filters, tab, search and
// sort of a resource's list, saved under a name and shown beside its tabs.
// They hold only the list's query string; opening one runs the list as
// usual, so every filter is checked again.
const viewsTable = "admin_views"

// ViewsMigration names the saved views table's migration.
const ViewsMigration = "2026_12_06_000003_create_admin_views_table"

func createViewsTable(ctx context.Context) error {
	return schema.Create(ctx, viewsTable, func(table *schema.Blueprint) {
		table.ID()
		table.String("user_id")
		table.String("resource")
		table.String("name")
		table.Text("query")
		table.Timestamp("created_at")
		table.Unique("user_id", "resource", "name")
	})
}

type viewRow struct {
	ID        int64     `db:"id" json:"id"`
	Name      string    `db:"name" json:"name"`
	Query     string    `db:"query" json:"query"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

// views answers GET {path}/api/views?resource=companies: the user's views
// of that list, oldest first.
func (p *Panel) views(r *web.Request) *web.Response {
	id, res, resp := p.viewTarget(r, r.URL.Query().Get("resource"))
	if resp != nil {
		return resp
	}
	rows, err := db.Table(viewsTable).WhereEq("user_id", id).WhereEq("resource", res.Meta().Slug).
		OrderBy("id").Get[viewRow](r)
	if err != nil {
		return web.Fail(err)
	}
	if rows == nil {
		rows = []viewRow{}
	}
	return lg.JSON(map[string]any{"data": rows})
}

// maxViews is how many views a user may keep of one resource.
const maxViews = 50

// storeView answers POST {path}/api/views with {resource, name, query}. A
// view with the same name is replaced.
func (p *Panel) storeView(r *web.Request) *web.Response {
	var body struct {
		Resource string `json:"resource"`
		Name     string `json:"name"`
		Query    string `json:"query"`
	}
	if err := r.BindInto(&body); err != nil {
		return web.Fail(err)
	}
	id, res, resp := p.viewTarget(r, body.Resource)
	if resp != nil {
		return resp
	}

	errs := fieldErrors{}
	name := strings.TrimSpace(body.Name)
	switch {
	case name == "":
		errs.add("name", "required", nil)
	case utf8.RuneCountInString(name) > 40:
		errs.add("name", "max_length", 40)
	}
	query, ok := viewQuery(body.Query)
	if !ok {
		errs.add("query", "view_query", nil)
	}
	if len(errs) > 0 {
		return invalid(errs)
	}

	// Enough for anyone's list, and a script in a loop fills no table. A
	// view saved under a name it has already is replaced, and always fits.
	others, err := db.Table(viewsTable).WhereEq("user_id", id).WhereEq("resource", res.Meta().Slug).WhereNe("name", name).Count(r)
	if err != nil {
		return web.Fail(err)
	}
	if others >= maxViews {
		errs.add("name", "max_views", maxViews)
		return invalid(errs)
	}

	_, err = db.Table(viewsTable).Upsert(r,
		[]db.Values{{"user_id": id, "resource": res.Meta().Slug, "name": name, "query": query, "created_at": date.Now(r)}},
		[]string{"user_id", "resource", "name"}, []string{"query"})
	if err != nil {
		return web.Fail(err)
	}
	rows, err := db.Table(viewsTable).WhereEq("user_id", id).WhereEq("resource", res.Meta().Slug).WhereEq("name", name).
		Limit(1).Get[viewRow](r)
	if err != nil {
		return web.Fail(err)
	}
	if len(rows) == 0 {
		return web.Fail(fmt.Errorf("admin: saved view %q was not found after saving it", name))
	}
	return lg.JSON(rows[0]).WithStatus(http.StatusCreated)
}

// destroyView answers DELETE {path}/api/views/{id}; only the owner's.
func (p *Panel) destroyView(r *web.Request) *web.Response {
	user, resp := p.viewUser(r)
	if resp != nil {
		return resp
	}
	viewID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return web.Abort(http.StatusNotFound)
	}
	n, err := db.Table(viewsTable).WhereEq("id", viewID).WhereEq("user_id", user).Delete(r)
	if err != nil {
		return web.Fail(err)
	}
	if n == 0 {
		return web.Abort(http.StatusNotFound)
	}
	return web.NoContent()
}

// viewQuery keeps the list parameters of a saved view's query string, in a
// stable order, and drops the rest (the page, anything unknown). A view
// with nothing left is not worth saving.
func viewQuery(raw string) (string, bool) {
	in, err := url.ParseQuery(strings.TrimPrefix(raw, "?"))
	if err != nil || len(raw) > 2000 {
		return "", false
	}
	out := url.Values{}
	for key, values := range in {
		if key == "tab" || key == "sort" || key == "search" || strings.HasPrefix(key, "filter[") {
			if v := strings.TrimSpace(values[0]); v != "" {
				out.Set(key, v)
			}
		}
	}
	if len(out) == 0 {
		return "", false
	}
	return out.Encode(), true
}

func (p *Panel) viewTarget(r *web.Request, slug string) (string, Resource, *web.Response) {
	user, resp := p.viewUser(r)
	if resp != nil {
		return "", nil, resp
	}
	res, ok := p.bySlug[slug]
	if !ok || res.permits(r, res, OpView) != nil {
		return "", nil, web.Abort(http.StatusNotFound)
	}
	return user, res, nil
}

func (p *Panel) viewUser(r *web.Request) (string, *web.Response) {
	if !p.cfg.SavedViews {
		return "", web.Abort(http.StatusNotFound)
	}
	return p.notificationUserID(r)
}
