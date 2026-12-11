package admin

import (
	"strings"
	"testing"

	"github.com/tungstengo/tungsten/admin/column"
)

func TestThemeConfigIsChecked(t *testing.T) {
	cases := map[string]struct {
		cfg  Config
		want string
	}{
		"defaults":          {Config{}, ""},
		"app theme":         {Config{Theme: "forest", Themes: []Theme{{Name: "forest", Label: "Forest", Stylesheet: "/css/forest.css"}}}, ""},
		"compact":           {Config{Density: "compact"}, ""},
		"unknown default":   {Config{Theme: "neon"}, `Theme "neon" is not a theme; the panel has classic, contrast, slate`},
		"bad density":       {Config{Density: "cosy"}, `Density "cosy" must be comfortable or compact`},
		"bad name":          {Config{Themes: []Theme{{Name: "Forest", Label: "Forest", Stylesheet: "/f.css"}}}, "lowercase letters"},
		"taken name":        {Config{Themes: []Theme{{Name: "slate", Label: "Mine", Stylesheet: "/s.css"}}}, `two themes are named "slate"`},
		"no label":          {Config{Themes: []Theme{{Name: "forest", Stylesheet: "/f.css"}}}, "has no Label"},
		"remote css":        {Config{Themes: []Theme{{Name: "forest", Label: "Forest", Stylesheet: "https://cdn.example.com/f.css"}}}, "absolute path the app serves"},
		"protocol-relative": {Config{Themes: []Theme{{Name: "forest", Label: "Forest", Stylesheet: "//cdn.example.com/f.css"}}}, "absolute path the app serves"},
	}
	for name, c := range cases {
		err := (&Panel{cfg: c.cfg}).checkThemes()
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s: got %v, want %q", name, err, c.want)
		}
	}
}

type badgeItems struct{ Base[item] }

func (badgeItems) Meta() Meta { return Meta{Slug: "items"} }
func (badgeItems) Table() []column.Column {
	return []column.Column{column.Badge("name").Tones(map[any]string{"a": "positive", "b": "green"})}
}

func TestBadgeTonesAreChecked(t *testing.T) {
	p := &Panel{cfg: Config{Resources: []Resource{badgeItems{}}}, bySlug: map[string]Resource{"items": badgeItems{}}}
	if err := p.checkBuilds(); err == nil || !strings.Contains(err.Error(), `gives "b" the tone "green"; tones are neutral, accent, positive, warning, danger`) {
		t.Fatalf("an unknown tone passed: %v", err)
	}
}
