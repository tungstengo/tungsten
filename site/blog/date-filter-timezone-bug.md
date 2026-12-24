---
date: 2026-12-24
topics: Go, Time zones, Testing
search-title: Date filter timezone bug: whose day is it?
description: A record added at 01:30 was found under the day before. Why a date filter needs the reader's time zone, and why DATE columns must be left alone.
image: two-days
image-alt: Two timelines of the same night. In UTC the record falls on 21 December at 22:30, in Istanbul on 22 December at 01:30
caption: One record, one moment, two different days.
lead: The list showed times in the browser's zone. The filter above it counted days in UTC. Each was fine alone.
---

# Added at 01:30, Found Under Yesterday: The Timezone Bug in My Date Filter

Someone in Istanbul adds a record at half past one at night, on 22 December. The list shows it: 22 December, 01:30. Now filter that same list by 22 December, and the record is gone. It is under the 21st.

That was the date filter in my admin panel until this week. Nothing crashed and no test failed. The small programs were run on the Go Playground, and the rest comes from my project's repository.

The bug fits in a few lines:

```go
package main

import (
	"fmt"
	"time"
)

const stamp = "2006-01-02 15:04 MST"

func main() {
	istanbul, err := time.LoadLocation("Europe/Istanbul")
	if err != nil {
		panic(err)
	}
	created := time.Date(2026, 12, 21, 22, 30, 0, 0, time.UTC)
	fmt.Println("in the database:", created.Format(stamp))
	fmt.Println("in the list:    ", created.In(istanbul).Format(stamp))

	for _, zone := range []*time.Location{time.UTC, istanbul} {
		from, _ := time.ParseInLocation(time.DateOnly, "2026-12-22", zone)
		to := from.AddDate(0, 0, 1)
		found := !created.Before(from) && created.Before(to)
		fmt.Printf("22 December in %s starts at %s, found: %t\n", zone, from.UTC().Format(stamp), found)
	}
}
```

```out
in the database: 2026-12-21 22:30 UTC
in the list:     2026-12-22 01:30 +03
22 December in UTC starts at 2026-12-22 00:00 UTC, found: false
22 December in Europe/Istanbul starts at 2026-12-21 21:00 UTC, found: true
```

Storing the time in UTC is right. Showing it in the reader's zone is right. The filter is the odd one out: it took a day the reader picked and gave it the server's meaning.

## A day is not a date

I am building [Tungsten](https://github.com/tungstengo/tungsten), an open-source admin panel for Laravel for Go. Tungsten is in public alpha, and Laravel for Go is in beta. This was the function behind the filter:

```go
func day(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", strings.TrimSpace(s))
	return t, err == nil
}
```

It looks harmless, and it hides a decision. `time.Parse` needs a zone, and when the text has none it takes UTC. So `2026-12-22` became midnight in UTC, which is 03:00 in Istanbul and 19:00 the evening before in New York.

"22 December" is not a moment. It is a stretch of about 24 hours, and where it starts depends on who is asking. The function had no way to know, because nobody told it. Now somebody does:

```go
// day is the start of a day written 2026-12-22, in zone.
func day(s string, zone *time.Location) (time.Time, bool) {
	t, err := time.ParseInLocation(time.DateOnly, strings.TrimSpace(s), zone)
	return t, err == nil
}
```

The zone comes from the only place that knows it, the browser. It goes along with the filter as `tz=Europe/Istanbul`:

```javascript
const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
if (zone) q.set('tz', zone);
```

Send the name, not the offset. `+03:00` is true for one moment. `Europe/Istanbul` or `America/New_York` is true for every day in the filter, including the ones on the other side of a clock change.

If the server does not know the name, the panel falls back to the server's own zone. In Go, also make sure the server has the zone list at all: a very small container image may not, and then `LoadLocation` fails. Importing `_ "time/tzdata"` puts the list into your binary.

## The end of the day

A filter from the 1st to the 1st should find everything on the 1st. So the range starts at midnight and ends before the next midnight. The tempting way to write "next midnight" is to add 24 hours.

Twice a year that is wrong in many places. In New York, 1 November 2026 has 25 hours:

```go
day, _ := time.ParseInLocation(time.DateOnly, "2026-11-01", newYork)
fmt.Println("plus 24 hours:", day.Add(24*time.Hour))
fmt.Println("the next day: ", day.AddDate(0, 0, 1))
```

```out
plus 24 hours: 2026-11-01 23:00:00 -0500 EST
the next day:  2026-11-02 00:00:00 -0500 EST
```

With 24 hours, everything after 23:00 that day is missing. `AddDate` works on the calendar, so it lands on midnight, and it only can because the value carries its zone.

## Then the columns that have no time

At this point it is tempting to treat every date in the panel this way. That would break the other half of them.

A company was founded on 17 May 2020. The column is a `DATE`, with no time in it, and the day is the same day for everyone. But Go has no type for a date alone, so the panel gets it as midnight UTC. Move that to New York and look at it:

```out
founded:       2020-05-16 20:00
```

Now the company was founded on the 16th. So a `DATE` column has to be left alone: its filter takes the day as it is written, whoever asks.

How do you know which kind you have? Not from the value. I had already made that mistake two days earlier, in the export. It wrote a time at exactly midnight UTC as a date only, because it looked like one. Such a record lost its hour, or landed on the wrong day for readers outside UTC.

The value cannot tell you. The column can. The panel now asks the database which columns have the type `date`, and treats everything else as a moment.

## The first page is a special case

Fixing the filter had one more consequence. The panel sends the first list inside the page itself, so that it shows up without a second request. But a page is requested before any script has run. If the address says `created_at from 2026-12-22`, the server has a day and no zone, and it is back to guessing.

So in that one case it does not guess. When the address holds a date filter, the page comes without its list, and the browser asks for it a moment later with its zone. One extra request, only there.

There is a side effect to know about. The address of a filtered list holds the day, not the zone. Two people in two countries who open the same link each get their own 22 December.

## A test that can fail

Why did no test catch this? In UTC there is nothing to catch. If your build server runs in UTC, and it probably does, the wrong filter and the right one give the same answer all day.

So the test names its zones. This is one record, added at 22:30 UTC on the 21st, and the days it should be found under:

```go
{"created_at", "2026-12-22", "Europe/Istanbul", 1},
{"created_at", "2026-12-21", "Europe/Istanbul", 0},
{"created_at", "2026-12-21", "America/New_York", 1},
{"created_at", "2026-12-22", "America/New_York", 0},
{"founded_on", "2020-05-17", "Europe/Istanbul", 1},
{"founded_on", "2020-05-17", "America/New_York", 1},
{"founded_on", "2020-05-16", "America/New_York", 0},
{"founded_on", "2020-05-18", "Europe/Istanbul", 0},
```

The zeros matter as much as the ones. A filter that finds the record under both days would pass half of this table.

The browser test goes further away. It runs in `Pacific/Kiritimati`, which is 14 hours ahead of UTC. Most records there fall on another day than in UTC, so a wrong zone shows at once instead of only around midnight.

## What I look for now

Any place where a day without a zone meets a time with one. A filter is the obvious case. "Orders today" on a dashboard is another, and so is a report that runs "for yesterday", or a deadline that ends "on Friday".

For each of them there is one question, and it should have an answer in the code: whose day is it?

The whole filter is in [`admin/filters.go`](https://github.com/tungstengo/tungsten/blob/main/admin/filters.go), and the test is `TestDateFilterTakesTheViewersDays` in [`admin/filter_test.go`](https://github.com/tungstengo/tungsten/blob/main/admin/filter_test.go). The fix is in `v0.1.0-alpha.37` and later.
