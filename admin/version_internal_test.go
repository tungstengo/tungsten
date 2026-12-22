package admin

import (
	"runtime/debug"
	"testing"
)

// Only a public demo tells its version: a guest of any other panel would
// learn from it which fixes it lacks.
func TestOnlyADemoShowsItsVersion(t *testing.T) {
	demoVersion = "v0.9.0"
	t.Cleanup(func() { demoVersion = "" })

	if v := (&Panel{}).shownVersion(); v != "" {
		t.Errorf("a panel without demo accounts tells its version, %q", v)
	}
	demo := &Panel{cfg: Config{DemoAccounts: []DemoAccount{{Label: "Admin"}}}}
	if v := demo.shownVersion(); v != "v0.9.0" {
		t.Errorf("a demo shows %q, want v0.9.0", v)
	}
}

func TestModuleVersion(t *testing.T) {
	const panel = "github.com/tungstengo/tungsten/admin"
	build := func(d *debug.Module) *debug.BuildInfo {
		return &debug.BuildInfo{Deps: []*debug.Module{{Path: "go.laravel.com", Version: "v0.4.0"}, d}}
	}
	for name, c := range map[string]struct {
		dep  *debug.Module
		want string
	}{
		"a release":     {&debug.Module{Path: panel, Version: "v0.1.0-alpha.36"}, "v0.1.0-alpha.36"},
		"from a folder": {&debug.Module{Path: panel, Version: "v0.1.0-alpha.33", Replace: &debug.Module{Path: "../admin"}}, ""},
		"a workspace":   {&debug.Module{Path: panel, Version: "(devel)"}, ""},
		"without it":    {&debug.Module{Path: "example.com/other", Version: "v1.0.0"}, ""},
	} {
		if got := moduleVersion(build(c.dep)); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
