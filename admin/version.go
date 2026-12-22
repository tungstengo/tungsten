package admin

import "runtime/debug"

// demoVersion is the panel's version in a demo built from this repository,
// where the build knows the panel by its folder only. The demo images set
// it with the linker (scripts/demo-version.sh).
var demoVersion string

// shownVersion is the panel's version for a public demo's visitors
// (Config.DemoAccounts), or "" when it is not known. Any other panel keeps
// its version to itself: guests see the sign-in page too.
func (p *Panel) shownVersion() string {
	if len(p.cfg.DemoAccounts) == 0 {
		return ""
	}
	if demoVersion != "" {
		return demoVersion
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return moduleVersion(info)
}

// moduleVersion is the panel's release in an app's build, or "" when the
// app builds it from a folder.
func moduleVersion(info *debug.BuildInfo) string {
	for _, d := range info.Deps {
		if d.Path == "github.com/tungstengo/tungsten/admin" && d.Replace == nil && d.Version != "(devel)" {
			return d.Version
		}
	}
	return ""
}
