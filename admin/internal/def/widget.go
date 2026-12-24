package def

import (
	"time"

	"go.laravel.com/web"
)

// Widget is a widget as the browser receives it, before its data.
type Widget struct {
	Type string `json:"type"` // stat, line, bar or custom
	// Resource is the slug of the resource a Count or CountPerDay widget
	// counts; the panel shows it only to users who may see that resource.
	Resource string `json:"resource,omitempty"`
	// Column is the timestamp column of that resource's model the widget
	// reads: created_at for Count, the one CountPerDay names. The panel
	// checks it at startup.
	Column string `json:"-"`
	// Table is the table a TableCount or TableCountPerDay reads, no
	// resource's: only the database knows its columns, so admin:doctor
	// checks it, with Column.
	Table string `json:"-"`
	// Component is a custom widget's React component.
	Component   string `json:"component,omitempty"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	// Half makes a chart take half the row on wide screens.
	Half bool `json:"half,omitempty"`
	// DownIsGood colours a falling Stat green, e.g. for open complaints.
	DownIsGood bool `json:"down_is_good,omitempty"`
	// Currency shows the widget's values as amounts of it; the values are
	// minor units (cents), as a Money field stores them.
	Currency string `json:"currency,omitempty"`
	// Past30 is set on a Count and a TableCount, whose change is the last 30
	// days against the 30 before: the panel says so beside it. What an
	// app's own Stat compares, only its Hint can say.
	Past30 bool `json:"past_30,omitempty"`
	// Visible, when set, decides per request whether the user sees the
	// widget at all; the browser never needs it.
	Visible func(r *web.Request) bool `json:"-"`
	// Cache keeps the widget's data this long (CacheFor); zero computes it
	// on every load.
	Cache time.Duration `json:"-"`
}
