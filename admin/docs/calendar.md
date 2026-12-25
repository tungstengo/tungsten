# Calendar

The calendar plugin shows the records of any resource with a date, such as reservations, appointments or deliveries, by month, by week or as a list. Each record links to its own page.

![The hotel example's stays in December by month: guests' names on each day, coloured by status, with how many more each day holds](https://tungstengo.com/static/img/plugin-calendar-light.webp)

## Install

```shell
go get github.com/tungstengo/tungsten/plugins/calendar
```

```go
c.Plugins = []admin.Plugin{
    calendar.New().
        Show("reservations", "arrival").Until("departure").Title("guest_id").
        Tone("status", map[string]string{"confirmed": "accent", "cancelled": "danger"}),
}
```

A **Calendar** page joins the menu. It needs the panel at `v0.1.0-alpha.44` or later.

## What it shows

- **Show(resource, column)** adds a resource's records on the day of a date or date-time column. The column must be one of the resource's list columns: the calendar reads only what the list shows. Call it again for another resource; each keeps its own options.
- **Until(column)** gives an end column: a record then covers every day from its start to its end, as a stay does. Without it a record takes one day, as does one whose end is still empty.
- **Title(column)** is the text written on the calendar. A BelongsTo column writes what its list shows, the guest's name rather than an id. Without it, the resource's label and the record's id are written.
- **Tone(column, map)** colours each record by a column's value, in the panel's tones: `accent`, `positive`, `warning`, `danger` or `neutral`. A value the map does not name is neutral. Tones follow the user's theme and dark mode.
- **Label(text)** names the page, "Calendar" by default.

The month shows up to three records a day and how many more; a click on "more" opens that week. The week shows every record of its days. A date-time stands on its day in the user's own time zone. The list, the start on a phone, writes each record once with the days it covers. The view a user picks is remembered in their browser.

## Who sees what

The calendar reads records with [`admin.Rows`](plugins.md#reading-a-resource-s-records), the same way the resource's list does, so nothing on it is new to the user:

- a resource the user may not view is left out, and the page is theirs only when they may view at least one;
- the resource's `Can`, `Query`, [roles](roles.md), [tenancy](tenancy.md) and hidden columns all apply: a house manager sees only their own house's stays. A record whose title or tone column is hidden from the user is shown without it, and a resource whose start column is hidden is left out;
- a day offers a new record (the **+** in its corner) only to a user who may create one, and only when the resource's form has the start column, which it then fills with that day.

At most 1000 records of each resource are read for the days on screen; past that the calendar says so.

## Setup mistakes

These stop the app at startup and say which option to fix: a `Tone` outside the five, an option before any `Show`, a name that is not a resource or column name, a resource the panel does not have, and a column that is not on the resource's list (the calendar reads only list columns). Calendar `v0.1.0-alpha.2` and later; before it, a column off the list was refused only when the calendar first asked for it.
