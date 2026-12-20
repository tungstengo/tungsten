package admin

import "testing"

// The doctor's last line agrees with its counts.
func TestDoctorSummaryAgreesWithItsCounts(t *testing.T) {
	for _, c := range []struct {
		migrations, resources int
		want                  string
	}{
		{0, 1, "The panel needs no migrations of its own, and its resource matches its table."},
		{1, 2, "The panel's migration has run, and its 2 resources match their tables."},
		{3, 2, "The panel's 3 migrations have run, and its 2 resources match their tables."},
	} {
		if got := doctorSummary(c.migrations, c.resources); got != c.want {
			t.Errorf("doctorSummary(%d, %d) = %q", c.migrations, c.resources, got)
		}
	}
}
