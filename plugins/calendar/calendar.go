// Package calendar is the Tungsten admin panel's calendar: records of any
// resource with a date, such as reservations, appointments or deliveries,
// by month, by week or as a list, each one a link to its record.
//
//	c.Plugins = []admin.Plugin{
//		calendar.New().
//			Show("reservations", "arrival").Until("departure").Title("guest_id").
//			Tone("status", map[string]string{"confirmed": "accent", "cancelled": "danger"}),
//	}
//
// It reads records with admin.Rows, so a user sees on the calendar only
// what the resource's list shows them: its roles, Can, Query, tenant and
// hidden columns all apply. A day with room for one more record links to
// the resource's new-record form with the date filled in, for a user who
// may create one.
package calendar

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"regexp"

	"go.laravel.com/auth"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/admin/widget"
)

// Name is the plugin's name, and the start of its addresses:
// {panel}/plugins/calendar/.
const Name = "calendar"

//go:embed assets
var assets embed.FS

// Plugin is the calendar. Build it with New and add sources with Show.
type Plugin struct {
	label   string
	sources []*source
	err     error
}

// source is one resource shown on the calendar.
type source struct {
	slug, start, end, title, toneColumn string
	tones                               map[string]string
}

// New returns a calendar page named "Calendar". Add what it shows with
// Show.
func New() *Plugin { return &Plugin{label: "Calendar"} }

// Label names the page in the menu, "Calendar" by default.
func (p *Plugin) Label(label string) *Plugin {
	p.label = label
	return p
}

// Show adds a resource's records, on the day of their start column: a
// list column of the resource, a date or a date-time. Until, Title and
// Tone after it apply to this one.
func (p *Plugin) Show(resource, start string) *Plugin {
	p.sources = append(p.sources, &source{slug: resource, start: start})
	return p
}

// Until gives the last one's end column: a record then spans the days from
// its start to its end. Without it a record takes one day.
func (p *Plugin) Until(end string) *Plugin {
	if s := p.last("Until"); s != nil {
		s.end = end
	}
	return p
}

// Title names the column whose text the calendar writes, a BelongsTo
// column's included (it writes what its list shows). Without it the
// resource's label and the record's id are written.
func (p *Plugin) Title(column string) *Plugin {
	if s := p.last("Title"); s != nil {
		s.title = column
	}
	return p
}

// Tone colours the last one's records by a column's value, with the
// panel's tones: "accent", "positive", "warning", "danger" or "neutral".
// A value not in tones is neutral.
func (p *Plugin) Tone(column string, tones map[string]string) *Plugin {
	if s := p.last("Tone"); s != nil {
		for v, t := range tones {
			if !knownTone(t) {
				p.err = errors.Join(p.err, fmt.Errorf("calendar: Tone %q for %q: use accent, positive, warning, danger or neutral", t, v))
			}
		}
		s.toneColumn, s.tones = column, tones
	}
	return p
}

func (p *Plugin) last(method string) *source {
	if len(p.sources) == 0 {
		p.err = errors.Join(p.err, fmt.Errorf("calendar: %s before any Show", method))
		return nil
	}
	return p.sources[len(p.sources)-1]
}

func knownTone(t string) bool {
	switch t {
	case "accent", "positive", "warning", "danger", "neutral":
		return true
	}
	return false
}

// Name is the plugin's name.
func (*Plugin) Name() string { return Name }

var aName = regexp.MustCompile(`^[a-z0-9_-]+$`)

// Register adds the page, the endpoint it reads its records from, and the
// script that draws it.
func (p *Plugin) Register(r *admin.Registry) error {
	if p.err != nil {
		return p.err
	}
	if len(p.sources) == 0 {
		return errors.New("calendar: nothing to show: add a resource with Show")
	}
	for _, s := range p.sources {
		for _, name := range []string{s.slug, s.start, s.end, s.title, s.toneColumn} {
			if name != "" && !aName.MatchString(name) {
				return fmt.Errorf("calendar: %q is not a resource or column name", name)
			}
		}
	}
	// Once the panel knows every resource: each one shown is there, and
	// each column named is on its list, which is all the calendar may read.
	r.Check(func() error {
		for _, s := range p.sources {
			cols, ok := r.ListColumns(s.slug)
			if !ok {
				return fmt.Errorf("calendar: Show(%q): the panel has no resource %q", s.slug, s.slug)
			}
			for _, c := range []struct{ option, name string }{{"Show", s.start}, {"Until", s.end}, {"Title", s.title}, {"Tone", s.toneColumn}} {
				if c.name != "" && !contains(cols, c.name) {
					return fmt.Errorf("calendar: %s(%q): %s's list has no column %q; the calendar reads only list columns", c.option, c.name, s.slug, c.name)
				}
			}
		}
		return nil
	})
	sub, err := fs.Sub(assets, "assets")
	if err != nil {
		return err
	}
	r.Assets(sub)
	r.Script("calendar.js")
	r.Routes(func(route *routing.Router) {
		route.Get("/events", p.events(r.Path()))
	})
	r.Pages(page.New(Name, p.label).Icon("calendar").Can(p.anySource).
		Blocks(page.Widgets(widget.Custom("", "tungsten-calendar", p.setup(r.Path())))))
	return nil
}

// anySource lets in a user who may view at least one of the resources.
func (p *Plugin) anySource(r *web.Request) error {
	for _, s := range p.sources {
		if admin.CanView(s.slug)(r) {
			return nil
		}
	}
	return auth.Deny("You may not view anything this calendar shows.")
}
