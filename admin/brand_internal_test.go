package admin

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/tungstengo/tungsten/admin/widget"
)

func TestCheckBrand(t *testing.T) {
	tests := []struct {
		cfg  Config
		fine bool
	}{
		{Config{Locale: "nl"}, false},
		{Config{Locale: "de"}, true},
		{Config{Locale: "pt-BR"}, true},
		{Config{Locale: "auto"}, true},
		{Config{Locale: "de-AT"}, true},
		{Config{Locale: "pt_BR"}, true},
		{Config{Logo: "http://cdn.example.com/logo.svg"}, false},
		{Config{}, true},
		{Config{Color: "#0e7c66", Logo: "/brand/logo.svg", LogoDark: "https://cdn.example.com/l.svg", Favicon: "/favicon.png"}, true},
		{Config{Color: "teal"}, false},
		{Config{Color: "#0e7c6"}, false},
		{Config{Color: "#0e7c66;}body{display:none"}, false},
		{Config{Logo: "javascript:alert(1)"}, false},
		{Config{Logo: "//evil.example/logo.svg"}, false},
		{Config{Favicon: "logo.svg"}, false},
		{Config{Scripts: []string{"/admin/extensions.js", "https://cdn.example.com/x.js"}}, true},
		{Config{Scripts: []string{"http://cdn.example.com/x.js"}}, false},
		{Config{Scripts: []string{"//cdn.example.com/x.js"}}, false},
		{Config{Scripts: []string{"javascript:alert(1)"}}, false},
		{Config{Scripts: []string{"extensions.js"}}, false},
		{Config{ImageSources: []string{"https://cdn.example.com", "https://bucket.s3.amazonaws.com"}}, true},
		{Config{ImageSources: []string{"http://cdn.example.com"}}, false},
		{Config{ImageSources: []string{"https:"}}, false},
		{Config{ImageSources: []string{"https://cdn.example.com; script-src *"}}, false},
		{Config{ImageSources: []string{"https://a.example https://b.example"}}, false},
	}
	for _, tt := range tests {
		err := (&Panel{cfg: tt.cfg}).checkBrand()
		if (err == nil) != tt.fine {
			t.Errorf("checkBrand(%+v) = %v, want fine=%v", tt.cfg, err, tt.fine)
		}
	}
}

// ImageSources replace "https:" in img-src; without them any https image
// loads, as before.
func TestImageSources(t *testing.T) {
	open := (&Panel{}).contentSecurityPolicy("N")
	if !strings.Contains(open, "img-src 'self' data: blob: https:;") {
		t.Errorf("default policy: %s", open)
	}
	narrow := (&Panel{cfg: Config{ImageSources: []string{"https://cdn.example.com"}}}).contentSecurityPolicy("N")
	if !strings.Contains(narrow, "img-src 'self' data: blob: https://cdn.example.com;") {
		t.Errorf("narrowed policy: %s", narrow)
	}
}

// A resource widget must name a registered resource.
func TestCheckWidgets(t *testing.T) {
	p := &Panel{bySlug: map[string]Resource{}, cfg: Config{Widgets: []widget.Widget{widget.Count("Ghosts", "ghosts")}}}
	if err := p.checkWidgets(); err == nil || !strings.Contains(err.Error(), `"ghosts"`) {
		t.Errorf("checkWidgets = %v", err)
	}
	p.cfg.Widgets = []widget.Widget{widget.TableCount("Rows", "ghosts")}
	if err := p.checkWidgets(); err != nil {
		t.Errorf("a table widget needs no resource: %v", err)
	}
}

// The languages Config.Locale accepts are the ones the interface has.
func TestPanelLocalesMatchTheInterface(t *testing.T) {
	src, err := os.ReadFile("ui/src/i18n.ts")
	if err != nil {
		t.Fatal(err)
	}
	var ui []string
	for _, m := range regexp.MustCompile(`\{ code: '([^']+)'`).FindAllStringSubmatch(string(src), -1) {
		ui = append(ui, m[1])
	}
	want := slices.Sorted(slices.Values(ui))
	got := slices.Sorted(slices.Values(panelLocales))
	if len(ui) < 2 || !slices.Equal(got, want) {
		t.Errorf("panelLocales = %v, the interface has %v", panelLocales, ui)
	}
}
