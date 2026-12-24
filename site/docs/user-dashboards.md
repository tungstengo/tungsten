# User dashboards

With `Config.Dashboards = true`, every user can build dashboards of their own from the lists they may see, without you writing a widget, and share them with everyone in their tenant.

```go
c.Dashboards = true
```

Run `go run . migrate` once; it adds the `admin_dashboards` table. **Dashboards** then appears in the menu.

## What a user can build

Each widget picks:

| Choice | Options |
| --- | --- |
| Show as | A number, a line chart, a bar chart or a table |
| Records | Any resource the user may view |
| Measure | Count, total, average, lowest or highest of a Number or Money column |
| By date | A Date column, per day, week or month, over the last days |
| Split by | A Text, Badge, BelongsTo or Boolean column's values (the top 12) |
| Only | One of the resource's tabs |
| Width | Half or full |

A number for the last days also shows the change against the period before it, when that had any. Money columns keep their currency.

## Safe by construction

There are no data sources to declare: every widget runs the resource's own query, with its `Query`, tenant and tab, as the person **looking at** the dashboard. A shared dashboard therefore never shows anyone what they may not see, whoever built it; a widget built on a list the viewer may not open shows that it is hidden, not its numbers.

The columns a user can pick are only the table's columns they can see, including `VisibleTo`. Names reach the SQL only from that list, quoted; the dates come from the server's clock. Results are cached for a minute, keyed by the query itself: its SQL carries the viewer's scope and tenant, so two people whose rights differ never share a number.

Charts group by the local day, week (from Monday) or month, across summer-time changes, and the first bar is always a whole period.

## Sharing

A dashboard starts private. Its owner can share it with everyone in the same tenant, who can then open it but not change or delete it. Only the owner edits its widgets. A user has at most 50 dashboards of their own; `CreateDashboard`, below, may go past that.

## Making one from Go

A seeder can give a new app a dashboard to open, built as the editor would, for a user by id (as `auth.ID` gives it) and in the tenant the context carries:

```go
_, err := admin.CreateDashboard(ctx, 1, admin.Dashboard{
    Name:   "Directory overview",
    Shared: true,
    Widgets: []admin.DashboardWidget{
        {ID: "companies", Label: "Companies", Type: "stat", Resource: "companies", Metric: "count"},
        {ID: "cities", Label: "By city", Type: "bar", Resource: "companies", Metric: "count", Group: "city"},
    },
})
```

Only the widgets' shape is checked here: there is no one to check rights against. Whoever opens the dashboard gets each widget computed with their own rights, as always.
