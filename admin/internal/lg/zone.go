package lg

import "time"

// AddDays is the first moment of the day n days after t's. Where the clocks
// go forward at midnight that is 01:00: there time.Date gives an hour of the
// day before, or one that the days counted from it keep.
func AddDays(t time.Time, n int) time.Time {
	y, m, d := t.Date()
	start, noon := time.Date(y, m, d+n, 0, 0, 0, 0, t.Location()), time.Date(y, m, d+n, 12, 0, 0, 0, t.Location())
	if start.Day() != noon.Day() {
		return ZoneEnd(start)
	}
	return start
}

// ZoneEnd is when the stretch of its zone that t is in ends, zero when it
// never does: a loop goes from one end to the next.
//
// It is the end time.ZoneBounds gives, except on the last day of a leap year
// with a Go before 1.27.5. That counts every year as 365 days, in a zone with
// summer time, and gives an end that is not after t: a loop never got past it.
func ZoneEnd(t time.Time) time.Time {
	_, end := t.ZoneBounds()
	return endAfter(t, end)
}

// endAfter is end, or a day after t when end is not after it. The offset is
// the same on both sides, so a loop only takes one step more.
func endAfter(t, end time.Time) time.Time {
	if end.IsZero() || end.After(t) {
		return end
	}
	return t.AddDate(0, 0, 1)
}
