# Calendar for the Tungsten admin panel

An official [Tungsten](https://tungstengo.com) plugin: the records of any resource with a date, such as reservations, appointments or deliveries, by month, by week or as a list, each a link to its record. Its page in the docs: [tungstengo.com/docs/calendar](https://tungstengo.com/docs/calendar/).

```sh
go get github.com/tungstengo/tungsten/plugins/calendar
```

```go
c.Plugins = []admin.Plugin{
    calendar.New().
        Show("reservations", "arrival").Until("departure").Title("guest_id").
        Tone("status", map[string]string{"confirmed": "accent", "cancelled": "danger"}),
}
```

- **Show(resource, column)** adds a resource's records on the day of a date or date-time list column; call it again for another resource.
- **Until(column)** spans each record to an end day; **Title(column)** writes a column's text (a BelongsTo column's label); **Tone(column, map)** colours by value with the panel's tones `accent`, `positive`, `warning`, `danger` and `neutral`; **Label(text)** names the page.
- It reads records with `admin.Rows`, so each user sees only what the resource's list shows them: roles, `Can`, `Query`, tenancy and hidden columns all apply.
- A day offers a new record, with the day filled in, to a user who may create one when the form has the start column.
- No JavaScript to build: the page is drawn by a small script on the panel's own React, in the user's theme.

Needs the admin panel `v0.1.0-alpha.44` or later. MIT, like the panel.
