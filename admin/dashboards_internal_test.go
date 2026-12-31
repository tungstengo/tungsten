package admin

import (
	"slices"
	"testing"
	"time"
	_ "time/tzdata" // Europe/Berlin on any machine

	"github.com/tungstengo/tungsten/admin/internal/lg"
)

func TestOffsetSpansSplitAtSummerTime(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	// Clocks went forward on 29 March 2026 at 01:00 UTC.
	from := time.Date(2026, 3, 27, 0, 0, 0, 0, berlin)
	to := time.Date(2026, 4, 2, 0, 0, 0, 0, berlin)
	spans := offsetSpans(from, to)
	if len(spans) != 2 {
		t.Fatalf("spans = %v, want 2", spans)
	}
	change := time.Date(2026, 3, 29, 1, 0, 0, 0, time.UTC)
	if !spans[0].from.Equal(from) || !spans[0].to.Equal(change) || spans[0].offset != 3600 {
		t.Errorf("first span = %+v", spans[0])
	}
	if !spans[1].from.Equal(change) || !spans[1].to.Equal(to) || spans[1].offset != 7200 {
		t.Errorf("second span = %+v", spans[1])
	}

	// No change: one span.
	if got := offsetSpans(time.Date(2026, 6, 1, 0, 0, 0, 0, berlin), time.Date(2026, 6, 30, 0, 0, 0, 0, berlin)); len(got) != 1 {
		t.Errorf("June spans = %v, want 1", got)
	}
}

func TestBucketStart(t *testing.T) {
	sunday := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	for interval, want := range map[string]string{"day": "2026-12-06", "week": "2026-11-30", "month": "2026-12-01"} {
		if got := bucketStart(sunday, interval).Format(time.DateOnly); got != want {
			t.Errorf("bucketStart(%s) = %s, want %s", interval, got, want)
		}
	}
}

// Every day once, today last, also where the clocks go forward at midnight:
// there a day stood twice, or today was missing.
func TestBucketKeysAcrossASkippedMidnight(t *testing.T) {
	for zone, days := range map[string][2]string{
		"Africa/Cairo":     {"2026-04-20", "2026-04-28"},
		"America/Santiago": {"2026-09-01", "2026-09-09"},
		"America/Havana":   {"2026-03-04", "2026-03-12"},
		"Europe/Berlin":    {"2026-03-25", "2026-04-02"},
	} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		first, _ := time.Parse(time.DateOnly, days[0])
		last, _ := time.Parse(time.DateOnly, days[1])
		var want []string
		for d := first; !d.After(last); d = d.AddDate(0, 0, 1) { // in UTC, which skips nothing
			want = append(want, d.Format(time.DateOnly))
		}
		start := time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, loc)
		if got := bucketKeys(start, lg.AddDays(start, len(want)-1), "day"); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", zone, got, want)
		}
	}
}
