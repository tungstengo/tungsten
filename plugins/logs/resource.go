package logs

import (
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/lang"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"
)

// logEntry is one kept log record.
type logEntry struct {
	ID       int64     `json:"id"`
	Level    string    `json:"level"`
	Message  string    `json:"message"`
	Context  *string   `json:"context"`
	Host     *string   `json:"host"`
	LoggedAt time.Time `json:"logged_at"`
}

// TableName is the plugin's own table.
func (logEntry) TableName() string { return table }

// entryList lists the kept records, newest first. They can be read and
// deleted, never written from the panel.
type entryList struct {
	admin.Base[logEntry]
	can func(*web.Request) error
}

func (entryList) Meta() admin.Meta {
	return admin.Meta{Slug: "logs", Label: "Logs", Singular: "log entry", Group: "System", Icon: "file-text", DefaultSort: "-logged_at", Deletable: true}
}

var levelLabels = map[any]string{"ERROR": "Error", "WARN": "Warning", "INFO": "Info", "DEBUG": "Debug"}
var levelTones = map[any]string{"ERROR": "danger", "WARN": "warning", "INFO": "accent", "DEBUG": "neutral"}

func (entryList) Table() []column.Column {
	return []column.Column{
		column.Badge("level").Label("Level").Map(levelLabels).Tones(levelTones),
		column.Text("message").Label("Message").Searchable(),
		column.Text("context").Label("Context").Searchable().HiddenByDefault(),
		column.Text("host").Label("Host").HiddenByDefault(),
		column.Date("logged_at").Label("Logged").Since().Sortable(),
	}
}

func (entryList) Detail() []column.Column {
	return []column.Column{
		column.Badge("level").Label("Level").Map(levelLabels).Tones(levelTones),
		column.Date("logged_at").Label("Logged"),
		column.Text("host").Label("Host"),
		column.Text("message").Label("Message"),
		column.Text("context").Label("Context"),
	}
}

// Form is empty: records come from the app's logging.
func (entryList) Form() []field.Field { return nil }

func (entryList) Filters() []filter.Filter {
	return []filter.Filter{
		filter.Select("level").Label("Level").Options(map[string]string{"ERROR": "Error", "WARN": "Warning", "INFO": "Info", "DEBUG": "Debug"}),
		filter.DateRange("logged_at").Label("Logged"),
	}
}

// Tabs split the errors from the rest, the view most visits want.
func (entryList) Tabs() []admin.Tab {
	return []admin.Tab{admin.NewTab("errors", "Errors").Where("level", "ERROR")}
}

// Can allows reading and deleting; nothing is created or edited.
func (e entryList) Can(r *web.Request, op admin.Op, _ *logEntry) error {
	switch op {
	case admin.OpCreate, admin.OpUpdate, admin.OpImport, admin.OpAction:
		return auth.Deny(lang.Get(r, "Log entries come from the app's logging."))
	}
	if e.can != nil {
		return e.can(r)
	}
	return nil
}
