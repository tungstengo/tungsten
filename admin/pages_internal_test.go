package admin

import (
	"strings"
	"testing"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/page"
)

func TestCheckPages(t *testing.T) {
	rows := func(*web.Request) ([]map[string]any, error) { return nil, nil }
	run := func(*web.Request, action.Input) (action.Result, error) { return action.Result{}, nil }
	ok := page.New("reports", "Reports").Blocks(
		page.Markdown("hi"),
		page.Table("t", rows).With(column.Text("a")),
		page.Form("f", "F", run).With(field.Section("S"), field.Text("a")),
	)
	cases := map[string]struct {
		pages []page.Page
		want  string
	}{
		"fine":          {[]page.Page{ok}, ""},
		"bad slug":      {[]page.Page{page.New("Reports", "R")}, "lowercase"},
		"repeated slug": {[]page.Page{ok, ok}, "two pages"},
		"no label":      {[]page.Page{page.New("r", "")}, "no label"},
		"no columns":    {[]page.Page{page.New("r", "R").Blocks(page.Table("t", rows))}, "no Columns"},
		"relation col":  {[]page.Page{page.New("r", "R").Blocks(page.Table("t", rows).With(column.BelongsTo("c", "cats")))}, "needs a resource"},
		"no widgets":    {[]page.Page{page.New("r", "R").Blocks(page.Widgets())}, "no widgets"},
		"form no name":  {[]page.Page{page.New("r", "R").Blocks(page.Form("", "F", run))}, "no name"},
		"form no func":  {[]page.Page{page.New("r", "R").Blocks(page.Form("f", "F", nil))}, "no function"},
		"two forms":     {[]page.Page{page.New("r", "R").Blocks(page.Form("f", "F", run), page.Form("f", "G", run))}, "two forms"},
		"file field":    {[]page.Page{page.New("r", "R").Blocks(page.Form("f", "F", run).With(field.File("doc")))}, "file field"},
		"tab field":     {[]page.Page{page.New("r", "R").Blocks(page.Form("f", "F", run).With(field.Tab("T"), field.Text("a")))}, "tab field"},
		"same field":    {[]page.Page{page.New("r", "R").Blocks(page.Form("f", "F", run).With(field.Text("a"), field.Text("a")))}, "own name"},
		"empty block":   {[]page.Page{page.New("r", "R").Blocks(page.Block{})}, "no type"},
	}
	for name, c := range cases {
		p := &Panel{cfg: Config{Pages: c.pages}}
		err := p.checkPages()
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: got %v, want an error with %q", name, err, c.want)
		}
	}
}
