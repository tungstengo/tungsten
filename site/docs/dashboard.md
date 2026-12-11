# Dashboard widgets

The panel's home page shows the numbers and charts you put in `Config.Widgets`, above the latest records. Each widget is a Go function the panel calls with the request, so it sees the signed-in user, their tenant and your own data.

```go
c.Widgets = []widget.Widget{
    widget.CountStat("Companies", "companies"),
    widget.PerDay("New companies", "companies", "created_at", 30),
    widget.NewStat("Revenue this month", revenue).Currency("EUR"),
    widget.Bar("Orders by status", ordersByStatus).Half(),
}
```

## Ready-made widgets

| Widget | Shows |
| --- | --- |
| `widget.CountStat(label, table)` | The table's rows, the change against the 30 days before, and a sparkline of the last 12 weeks |
| `widget.PerDay(label, table, column, days)` | A line of how many rows got their timestamp `column` on each of the last `days` days |

Both read the table directly, inside the current tenant only: they count trashed rows and rows the resource's `Query` hides. They suit an overview for people who may see all of the table, so give them `VisibleTo(admin.CanView("orders"))` or your own check. For numbers that depend on the user, write your own.

## Your own

```go
func revenue(r *web.Request) (widget.Stat, error) {
    total, err := model.Query[models.Order]().
        WhereGe("created_at", startOfMonth(r)).
        Sum[int64](r, "total")
    return widget.Stat{Value: float64(total)}, err
}

func ordersByStatus(r *web.Request) (widget.Chart, error) {
    return widget.Chart{Labels: []string{"Paid", "Shipped", "Refunded"}, Values: []float64{120, 86, 4}}, nil
}
```

| Constructor | Your function returns |
| --- | --- |
| `widget.NewStat(label, fn)` | `widget.Stat{Value, Delta, Hint, Trend}`: a number, a change in percent, a line under it and a sparkline |
| `widget.Line(label, fn)` | `widget.Chart{Labels, Values}`, drawn as a line |
| `widget.Bar(label, fn)` | `widget.Chart{Labels, Values}`, drawn as bars |
| `widget.Custom(label, component, fn)` | Anything; drawn by your own React component, see [Custom components](../custom-components/) |

Charts have one series each, the clearest kind to read at a glance.

## Options

| Option | What it does |
| --- | --- |
| `.Half()` | Half the width, so two sit side by side |
| `.Currency("EUR")` | Formats the value as money; the value is in minor units |
| `.Description("...")` | A line under the title |
| `.DownIsGood()` | A falling number shows as good: refunds, open tickets |
| `.CacheFor(time.Minute)` | Keeps the value per user and tenant for that long |
| `.VisibleTo(fn)` | Only for users `fn` allows. With [roles](../roles/) on, a widget without it is the Super role's; `admin.CanView("orders")` shows it to roles that may view orders |

A widget whose function fails is left out and logged; the others still show. `CountStat` and `PerDay` are cached for a few seconds already; give `CacheFor` to a function that is slow.

## Under tenancy

Your functions read the current tenant with `admin.CurrentTenant(r)` and narrow their own queries; the panel cannot narrow a query it does not run. See [Tenancy](../tenancy/).
