package widget

import (
	"testing"
	"time"
)

// A day on which the clocks change has 23 or 25 hours; it is one bar all the
// same.
func TestPerDayCountsCalendarDays(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no time zones here:", err)
	}
	for _, today := range []time.Time{time.Date(2026, 3, 31, 0, 0, 0, 0, berlin), time.Date(2026, 10, 27, 0, 0, 0, 0, berlin)} {
		first := today.AddDate(0, 0, -4)
		var times []time.Time
		for i := range 5 {
			day := first.AddDate(0, 0, i)
			times = append(times, day.Add(time.Minute).UTC(), time.Date(day.Year(), day.Month(), day.Day(), 23, 30, 0, 0, berlin).UTC())
		}
		if c := perDay(today, first, 5, times); len(c.Values) != 5 || c.Values[0] != 2 || c.Values[1] != 2 || c.Values[2] != 2 || c.Values[3] != 2 || c.Values[4] != 2 {
			t.Errorf("until %s: %v on %v, want two on each day", today.Format(time.DateOnly), c.Values, c.Labels)
		}
	}
}
