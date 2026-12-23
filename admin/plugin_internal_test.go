package admin

import (
	"strings"
	"testing"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/page"
)

type namedPlugin struct {
	name     string
	settings []string
	pages    []string
	script   string
}

func (n namedPlugin) Name() string { return n.name }
func (n namedPlugin) Register(r *Registry) error {
	for _, s := range n.settings {
		r.Settings(field.Text(s))
	}
	for _, pg := range n.pages {
		r.Pages(page.New(pg, pg))
	}
	if n.script != "" {
		r.Script(n.script)
	}
	return nil
}

type pluginRes struct{ Base[struct{ ID int64 }] }

func (pluginRes) Meta() Meta             { return Meta{Slug: "companies"} }
func (pluginRes) Table() []column.Column { return nil }

func TestPluginNamesMustBeFree(t *testing.T) {
	cases := map[string]struct {
		plugins []Plugin
		want    string
	}{
		"fine":               {[]Plugin{namedPlugin{name: "blog", settings: []string{"blog_a"}, pages: []string{"blog"}}}, ""},
		"bad name":           {[]Plugin{namedPlugin{name: "Blog"}}, "lowercase"},
		"two of a name":      {[]Plugin{namedPlugin{name: "blog"}, namedPlugin{name: "blog"}}, "two plugins"},
		"page taken":         {[]Plugin{namedPlugin{name: "blog", pages: []string{"tools"}}}, "page tools is claimed by the app and blog"},
		"page twice":         {[]Plugin{namedPlugin{name: "blog", pages: []string{"x"}}, namedPlugin{name: "news", pages: []string{"x"}}}, "claimed by blog and news"},
		"setting unprefixed": {[]Plugin{namedPlugin{name: "blog", settings: []string{"per_page"}}}, `must start with "blog_"`},
		"dashed name prefix": {[]Plugin{namedPlugin{name: "my-blog", settings: []string{"my_blog_x"}}}, ""},
		"script, no assets":  {[]Plugin{namedPlugin{name: "blog", script: "a.js"}}, "registers no Assets"},
	}
	for name, c := range cases {
		p := &Panel{cfg: Config{
			Resources: []Resource{pluginRes{}},
			Pages:     []page.Page{page.New("tools", "Tools")},
			Settings:  []field.Field{field.Text("site_name")},
			Plugins:   c.plugins,
		}}
		err := p.registerPlugins(nil)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: got %v, want an error with %q", name, err, c.want)
		}
	}
}

type namelessRes struct{ Base[struct{ ID int64 }] }

func (namelessRes) Meta() Meta             { return Meta{Label: "Companies"} }
func (namelessRes) Table() []column.Column { return nil }

// Two resources without a slug have not claimed one name: Register, which
// runs after this check, says which resource has none.
func TestResourcesWithoutASlugClaimNoName(t *testing.T) {
	p := &Panel{cfg: Config{Resources: []Resource{namelessRes{}, namelessRes{}}}}
	if err := p.registerPlugins(nil); err != nil {
		t.Errorf("got %v, want no error about a name", err)
	}
	p = &Panel{cfg: Config{Resources: []Resource{pluginRes{}, pluginRes{}}}}
	if err := p.registerPlugins(nil); err == nil || !strings.Contains(err.Error(), "resource companies is claimed by") {
		t.Errorf("two of one slug: got %v", err)
	}
}

var _ = web.JSON
