package admin

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.laravel.com/console"

	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// doctorCommand is admin:doctor: it checks the panel's configuration
// against the database the app runs on, which the startup checks cannot
// see: that the panel's and its plugins' migrations have run, and that
// every resource's table has a column for each field of its model. It
// prints what is wrong and how to fix it, or JSON with --json, and exits
// with status 1 when it found something.
type doctorCommand struct {
	p    *Panel
	json bool
}

func (*doctorCommand) Name() string { return "admin:doctor" }

func (*doctorCommand) Description() string {
	return "Check that the admin panel's migrations have run and its resources match their tables"
}

func (c *doctorCommand) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&c.json, "json", false, "Print the result as JSON")
}

// doctorProblem is one thing admin:doctor found wrong.
type doctorProblem struct {
	Check   string `json:"check"`   // "migration", "table", "column", "tenant", "private", "trash", "unique", "widget", "pivot" or "icon"
	Subject string `json:"subject"` // the migration, resource or column
	Message string `json:"message"`
	Fix     string `json:"fix"`
}

type doctorReport struct {
	OK         bool            `json:"ok"`
	Migrations int             `json:"migrations"`
	Resources  int             `json:"resources"`
	Problems   []doctorProblem `json:"problems"`
	// Warnings do not fail the command: what they name works, but not as
	// it was meant.
	Warnings []doctorProblem `json:"warnings"`
}

func (c *doctorCommand) Run(ctx context.Context, con *console.Console) error {
	report, err := c.p.diagnose(ctx)
	if err != nil {
		return err
	}
	if c.json {
		out, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return err
		}
		con.Line(string(out))
	} else {
		for _, problem := range report.Problems {
			con.Errorf("%s\n  %s", problem.Message, problem.Fix)
		}
		for _, warning := range report.Warnings {
			con.Warnf("%s\n  %s", warning.Message, warning.Fix)
		}
		if report.OK {
			con.Success(doctorSummary(report.Migrations, report.Resources))
		} else {
			if n := len(report.Problems); n == 1 {
				con.Error("1 problem found.")
			} else {
				con.Errorf("%d problems found.", n)
			}
		}
	}
	if !report.OK {
		return console.Exit(1)
	}
	return nil
}

// diagnose checks the panel against ctx's database.
func (p *Panel) diagnose(ctx context.Context) (doctorReport, error) {
	report := doctorReport{Problems: []doctorProblem{}, Warnings: append([]doctorProblem{}, p.strangeIcons()...)}

	migrations := p.migrations()
	report.Migrations = len(migrations)
	pending, err := lg.PendingMigrations(ctx, migrations)
	if err != nil {
		return report, err
	}
	for _, name := range pending {
		message := fmt.Sprintf("The migration %s has not run.", name)
		// The panel's own migrations are owned by "the panel"; a plugin's
		// by the plugin, which is named so the reader knows where it came
		// from.
		plugins := slices.DeleteFunc(slices.Clone(p.owners["migration "+name]), func(o string) bool { return o == "the panel" })
		if len(plugins) > 0 {
			message = fmt.Sprintf("The migration %s of the plugin %s has not run.", name, strings.Join(plugins, ", "))
		}
		report.Problems = append(report.Problems, doctorProblem{
			Check: "migration", Subject: name, Message: message,
			Fix: "Run `go run . migrate` (or `laravel migrate`).",
		})
	}

	slugs := slices.Sorted(maps.Keys(p.bySlug))
	report.Resources = len(slugs)
	for _, slug := range slugs {
		res := p.bySlug[slug]
		table := res.tableName(ctx)
		columns, exists, err := lg.TableColumns(ctx, table)
		if err != nil {
			return report, err
		}
		model := res.modelType()
		if !exists {
			report.Problems = append(report.Problems, doctorProblem{
				Check: "table", Subject: slug,
				Message: fmt.Sprintf("The resource %q reads the table %s, which does not exist.", slug, table),
				Fix:     fmt.Sprintf("Create it in a migration, or check the table name of %s.", model.Name()),
			})
			continue
		}
		if t := p.cfg.Tenancy; t != nil && columns[t.Column] && !lg.HasColumn(model, t.Column) {
			report.Warnings = append(report.Warnings, doctorProblem{
				Check: "tenant", Subject: slug,
				Message: fmt.Sprintf("The table %s has the tenant's column %s, but %s has no field for it: the resource %q shows every tenant's records to all.", table, t.Column, model.Name(), slug),
				Fix:     fmt.Sprintf("Add a field for %s to %s, unless every tenant may see these records.", t.Column, model.Name()),
			})
		}
		if columns[deletedAt] && lg.HasColumn(model, deletedAt) && !res.Meta().SoftDeletes {
			report.Warnings = append(report.Warnings, doctorProblem{
				Check: "trash", Subject: slug,
				Message: fmt.Sprintf("%s keeps what it deletes (deleted_at), but the resource %q has no trash: Delete removes a record for good, and the records the app has deleted are in the list.", model.Name(), slug),
				Fix:     "Set SoftDeletes: true in its Meta, unless you mean it so.",
			})
		}
		for _, column := range lg.Columns(model) {
			if columns[column] {
				continue
			}
			report.Problems = append(report.Problems, doctorProblem{
				Check: "column", Subject: slug + "." + column,
				Message: fmt.Sprintf("%s has a field for the column %s, which the table %s lacks: the resource %q fails to save.", model.Name(), column, table, slug),
				Fix:     `Add the column in a migration, or tag the field db:"-" if it is not stored.`,
			})
		}
	}
	for _, slug := range slugs {
		for _, f := range formOf(p.bySlug[slug]) {
			if s := fieldDef(f); s.Private && openDisk(ctx, s.Disk) {
				report.Problems = append(report.Problems, doctorProblem{
					Check: "private", Subject: slug + "." + s.Name,
					Message: fmt.Sprintf("The field %s of %q is Private, but anyone may open the files of its disk %q by their address.", s.Name, slug, s.Disk),
					Fix:     "Leave Disk out for the local disk, or name a disk without Public.",
				})
			}
		}
	}
	// Unique rules and pivot tables name tables and columns of their own,
	// outside any model, so only the database can say whether they exist.
	tables := map[string]map[string]bool{}
	missing := func(table string, cols ...string) (string, error) {
		have, seen := tables[table]
		if !seen {
			c, exists, err := lg.TableColumns(ctx, table)
			if err != nil {
				return "", err
			}
			if !exists {
				c = nil
			}
			tables[table], have = c, c
		}
		if have == nil {
			return "the table " + table, nil
		}
		for _, col := range cols {
			if !have[col] {
				return "the column " + table + "." + col, nil
			}
		}
		return "", nil
	}
	for _, form := range p.forms() {
		for _, f := range form.fields {
			s := fieldDef(f)
			table, col, ok := strings.Cut(s.Rules.Unique, ".")
			if !ok {
				continue
			}
			gone, err := missing(table, col)
			if err != nil {
				return report, err
			}
			if gone != "" {
				report.Problems = append(report.Problems, doctorProblem{
					Check: "unique", Subject: strings.Trim(form.of, `"`) + "." + s.Name,
					Message: fmt.Sprintf("The field %s of %s is Unique in %s, which does not exist: the form fails to save.", s.Name, form.of, gone),
					Fix:     "Fix the names in Unique(table, column), or create them in a migration.",
				})
			}
		}
	}
	for _, w := range p.allWidgets() {
		d := widgetDef(w)
		if d.Table == "" {
			continue
		}
		gone, err := missing(d.Table, d.Column)
		if err != nil {
			return report, err
		}
		if gone != "" {
			report.Problems = append(report.Problems, doctorProblem{
				Check: "widget", Subject: d.Label,
				Message: fmt.Sprintf("The widget %q counts by %s, which does not exist: it shows an error on the page.", d.Label, gone),
				Fix:     "Fix the name in TableCount(label, table) or TableCountPerDay(label, table, column, days).",
			})
		}
	}
	for _, slug := range slugs {
		res := p.bySlug[slug]
		for _, pv := range pivotsOf(res) {
			gone, err := missing(pv.Table, pv.Own, pv.Related)
			if err != nil {
				return report, err
			}
			if gone != "" {
				report.Problems = append(report.Problems, doctorProblem{
					Check: "pivot", Subject: slug + "." + pv.Table,
					Message: fmt.Sprintf("The resource %q links records through %s, which does not exist: its BelongsToMany fails.", slug, gone),
					Fix:     "Fix the names in Through(table, own, related), or create them in a migration.",
				})
			}
		}
	}

	report.OK = len(report.Problems) == 0
	return report, nil
}

// doctorSummary is the line a healthy panel ends with, its counts in words
// that agree with them.
func doctorSummary(migrations, resources int) string {
	m := fmt.Sprintf("The panel's %d migrations have run", migrations)
	switch migrations {
	case 0:
		m = "The panel needs no migrations of its own"
	case 1:
		m = "The panel's migration has run"
	}
	if resources == 1 {
		return m + ", and its resource matches its table."
	}
	return fmt.Sprintf("%s, and its %d resources match their tables.", m, resources)
}
