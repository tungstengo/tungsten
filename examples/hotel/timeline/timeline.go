// Package timeline is a panel page with a chart of what is taken when: a
// row for each thing that can be taken (a room, a car, a chair), a column
// for each day, and a bar from the first day of a booking to its last.
//
//	timeline.New("chart", "Room chart").
//		Rows(rooms).Bars(stays).
//		Moves("reservations", "move", "room_id").
//		Adds("reservations", "book", timeline.Fields{From: "arrival", To: "departure"})
//
// The chart reads; what it changes goes through actions of the panel's own
// resources, with their rights, rules and entries in the activity log.
package timeline

import (
	"embed"
	"io/fs"
	"net/url"
	"strconv"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/page"
	"github.com/tungstengo/tungsten/admin/widget"
)

//go:embed dist
var dist embed.FS

// Row is something that can be taken.
type Row struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`           // "204"
	Group string `json:"group,omitempty"` // "Sea room": a heading above the first row of each
	Note  string `json:"note,omitempty"`  // "To clean", said beside the title
	Tone  string `json:"tone,omitempty"`  // neutral, accent, positive, warning or danger
	// Adds are values the form of Adds gets when a booking starts in this
	// row, such as the room's type.
	Adds map[string]string `json:"adds,omitempty"`
}

// Bar is a booking. With Overnight, To is the day the guest leaves.
type Bar struct {
	ID    int64     `json:"id"`
	Row   int64     `json:"row"`
	From  date.Date `json:"from"`
	To    date.Date `json:"to"`
	Label string    `json:"label"`
	Title string    `json:"title,omitempty"` // more, on hover
	Tone  string    `json:"tone,omitempty"`
	URL   string    `json:"url,omitempty"` // where a click leads
	Fixed bool      `json:"fixed,omitempty"`
}

// Key says what a bar's tone means, in the legend above the chart.
type Key struct {
	Tone  string `json:"tone"` // neutral, accent, positive, warning or danger
	Label string `json:"label"`
}

// Fields name the fields of the Adds action that take the chosen days.
type Fields struct{ From, To string }

// Plugin is the chart. Make it with New.
type Plugin struct {
	slug, label, group, icon string
	rows                     func(*web.Request) ([]Row, error)
	bars                     func(r *web.Request, from, to date.Date) ([]Bar, error)
	can                      func(*web.Request) error
	overnight                bool
	legend                   []Key
	days                     int
	move, add                *button
}

// button is an action of a resource that the chart presses.
type button struct {
	Resource string `json:"resource"`
	Action   string `json:"action"`
	Field    string `json:"field,omitempty"`
	From     string `json:"from,omitempty"`
	To       string `json:"to,omitempty"`
}

// New is a chart at {path}/p/{slug}, in the menu under label.
func New(slug, label string) *Plugin {
	return &Plugin{slug: slug, label: label, icon: "calendar-days", days: 21}
}

// Group and Icon place the page in the menu.
func (p *Plugin) Group(name string) *Plugin { p.group = name; return p }

func (p *Plugin) Icon(name string) *Plugin { p.icon = name; return p }

// Rows lists what can be taken, in order; rows of one Group together.
func (p *Plugin) Rows(fn func(*web.Request) ([]Row, error)) *Plugin { p.rows = fn; return p }

// Bars lists the bookings that touch the days from from to to, to not
// included. Under Tenancy it keeps to the current tenant itself, as every
// query of an app does.
func (p *Plugin) Bars(fn func(r *web.Request, from, to date.Date) ([]Bar, error)) *Plugin {
	p.bars = fn
	return p
}

// Overnight draws a booking from the middle of its first day to the middle
// of its last, so that one who leaves and one who comes share a day.
func (p *Plugin) Overnight() *Plugin { p.overnight = true; return p }

// Legend says above the chart what the bars' tones mean.
func (p *Plugin) Legend(keys ...Key) *Plugin { p.legend = keys; return p }

// Days is how many days show at first, 21 unless said.
func (p *Plugin) Days(n int) *Plugin { p.days = min(max(n, 7), maxDays); return p }

// Can decides who sees the chart.
func (p *Plugin) Can(fn func(*web.Request) error) *Plugin { p.can = fn; return p }

// Moves lets a bar be dragged to another row: it runs the row action of the
// resource on the booking, with the row's id in field.
func (p *Plugin) Moves(resource, action, field string) *Plugin {
	p.move = &button{Resource: resource, Action: action, Field: field}
	return p
}

// Adds starts a booking from empty days: it opens the form of the
// resource's header action with the days, and the row's Adds, filled in.
func (p *Plugin) Adds(resource, action string, f Fields) *Plugin {
	p.add = &button{Resource: resource, Action: action, From: f.From, To: f.To}
	return p
}

// Name is the plugin's name, from its slug.
func (p *Plugin) Name() string { return "timeline-" + p.slug }

// Register adds the page, its data and its script.
func (p *Plugin) Register(r *admin.Registry) error {
	files, err := fs.Sub(dist, "dist")
	if err != nil {
		return err
	}
	r.Assets(files)
	r.Script("timeline.js")
	base := r.Path()
	r.Routes(func(route *routing.Router) {
		route.Get("/data", func(req *web.Request) *web.Response {
			if p.can != nil {
				if err := p.can(req); err != nil {
					return web.Fail(err)
				}
			}
			data, err := p.data(req, base)
			if err != nil {
				return web.Fail(err)
			}
			return web.JSON(data).WithHeader("Cache-Control", "no-store")
		})
	})
	pg := page.New(p.slug, p.label).Icon(p.icon).Group(p.group)
	if p.can != nil {
		pg = pg.Can(p.can)
	}
	r.Pages(pg.Blocks(page.Widgets(widget.Custom("", "timeline", func(req *web.Request) (any, error) { return p.data(req, base) }))))
	return nil
}

const maxDays = 62

// Data is what the chart draws.
type Data struct {
	Source    string    `json:"source"` // where to ask for other days
	Path      string    `json:"path"`   // the panel's
	Today     date.Date `json:"today"`
	From      date.Date `json:"from"`
	Days      int       `json:"days"`
	Overnight bool      `json:"overnight"`
	Rows      []Row     `json:"rows"`
	Bars      []Bar     `json:"bars"`
	Move      *button   `json:"move,omitempty"`
	Add       *button   `json:"add,omitempty"`
	Legend    []Key     `json:"legend,omitempty"`
}

// data reads the days asked for with ?from=2027-01-02&days=28. Anything
// that is not a date or a number is left out, and the days have limits.
func (p *Plugin) data(r *web.Request, base string) (Data, error) {
	today := date.Today(r)
	q := r.URL.Query()
	d := Data{Source: base + "/plugins/" + url.PathEscape(p.Name()) + "/data", Path: base, Today: today, From: today.AddDays(-2), Days: p.days,
		Overnight: p.overnight, Rows: []Row{}, Bars: []Bar{}, Move: p.move, Add: p.add, Legend: p.legend}
	// A day further than ten years either way is left out: no hotel plans
	// that far, and a database may not hold the day before 0001-01-01.
	if from, err := date.Parse(strings.TrimSpace(q.Get("from"))); err == nil && !from.Before(today.AddYears(-10)) && !from.After(today.AddYears(10)) {
		d.From = from
	}
	if n, err := strconv.Atoi(q.Get("days")); err == nil {
		d.Days = min(max(n, 7), maxDays)
	}
	rows, err := p.rows(r)
	if err != nil {
		return d, err
	}
	bars, err := p.bars(r, d.From, d.From.AddDays(d.Days))
	if err != nil {
		return d, err
	}
	d.Rows, d.Bars = append(d.Rows, rows...), append(d.Bars, bars...)
	return d, nil
}
