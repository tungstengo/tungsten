package lg_test

import (
	"testing"

	"go.laravel.com/schema"

	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// The database tells a column of dates from one of times, on each dialect.
func TestDateColumns(t *testing.T) {
	ctx := testContext(t)
	if err := schema.Create(ctx, "date_columns", func(table *schema.Blueprint) {
		table.ID()
		table.Date("born_on")
		table.DateTime("met_at")
		table.Timestamps()
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = schema.DropIfExists(ctx, "date_columns") })
	got, err := lg.DateColumns(ctx, "date_columns")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !got["born_on"] {
		t.Errorf("date columns = %v, want born_on only", got)
	}
	if got, err := lg.DateColumns(ctx, ""); err != nil || len(got) != 0 {
		t.Errorf("an unknown table: %v, %v", got, err)
	}
}
