# Dashboard widgets

The panel's home page shows the numbers and charts you put in `Config.Widgets`, above the latest records. Each widget is a Go function the panel calls with the request, so it sees the signed-in user, their tenant and your own data.

The latest records are each resource's last five added: by the `id` when it is an integer, which its primary key index finds at once on any table, else by `created_at`. A resource that is not [in the menu](../resources/#inmenu-out-of-the-menu) is left out. `c.HideLatestRecords = true` leaves out all of them, for a home page of your widgets alone.

```go
c.Widgets = []widget.Widget{
    widget.Count("Companies", "companies"),
    widget.CountPerDay("New companies", "companies", "created_at", 30),
    widget.NewStat("Revenue this month", revenue).Currency("EUR"),
    widget.Bar("Orders by status", ordersByStatus).Half(),
}
```

## Ready-made widgets

| Widget | Shows |
| --- | --- |
| `widget.Count(label, resource)` | The records of a resource the user may see, the change against the 30 days before, and a sparkline of the last 12 weeks |
| `widget.CountPerDay(label, resource, column, days)` | A line of how many of those records got their timestamp `column` on each of the last `days` days |
| `widget.TableCount(label, table)` | As `Count`, over every row of a table in the current tenant |
| `widget.TableCountPerDay(label, table, column, days)` | As `CountPerDay`, over every row of a table in the current tenant |

`Count` and `CountPerDay` take a resource's slug and count what its list shows the user: its `Query`, tenant and `Can` apply, and trashed records are left out. A user who may not view the resource does not get the widget, with roles on or off, so they need no `VisibleTo`. A name that is not a registered resource stops the app at start, as does a column the resource's model lacks: `Count` reads `created_at` for its trend, `CountPerDay` the column it names.

`TableCount` and `TableCountPerDay` read the table directly, inside the current tenant only: they count trashed rows and rows the resource's `Query` hides. Use them for a table without a resource, and give them `VisibleTo(admin.CanView("orders"))` or your own check. Before alpha.36 they were `CountStat` and `PerDay`.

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
| `widget.NewStat(label, fn)` | `widget.Stat{Value, Delta, Hint, Trend}`: a number, a change in percent, the words beside it and a sparkline. Say in `Hint` what the change is against, such as `since Monday`; a `.Description` stands under it |
| `widget.Line(label, fn)` | `widget.Chart{Labels, Values}`, drawn as a line, or `{Labels, Series}` as several |
| `widget.Bar(label, fn)` | `widget.Chart{Labels, Values}`, drawn as bars, or `{Labels, Series}` as bars side by side |
| `widget.Custom(label, component, fn)` | Anything; drawn by your own React component, see [Custom components](../custom-components/) |

### Several series

To compare, give a chart `Series` instead of `Values`: this year and last, or one shop beside another. A line chart draws a line for each, a bar chart a column for each, side by side under every label.

```go
func nightsByYear(r *web.Request) (widget.Chart, error) {
    return widget.Chart{
        Labels: []string{"Jan", "Feb", "Mar"},
        Series: []widget.Series{
            {Name: "2026", Values: []float64{410, 380, 520}},
            {Name: "2025", Values: []float64{350, 390, 470}},
        },
    }, nil
}
```

A chart takes up to six series (`widget.MaxSeries`), and each has a value for every label. A legend names them, hovering a label reads out every series' value, and screen readers get them as a table. The colours go in a fixed order chosen to stay apart for colour-blind readers, so keep the series in the same order from one chart to the next and each keeps its colour. A chart with more than six series, a series without a name or with values missing, or both `Values` and `Series` fails like any widget: it is logged and left out.

## Options

| Option | What it does |
| --- | --- |
| `.Half()` | Half the width for a chart, so two sit side by side. Numbers always share one row above the charts |
| `.Currency("EUR")` | Formats the value as money; the value is in minor units |
| `.Description("...")` | A line under the title |
| `.DownIsGood()` | A falling number shows as good: refunds, open tickets |
| `.CacheFor(time.Minute)` | Keeps the value per user and tenant for that long |
| `.VisibleTo(fn)` | Only for users `fn` allows. With [roles](../roles/) on, a widget without it is the Super role's; `admin.CanView("orders")` shows it to roles that may view orders |

A widget whose function fails is left out and logged; the others still show. A widget written in Go, the ready-made ones included, is computed on every load; give `CacheFor` to one that counts a large table or calls something slow. The widgets of [dashboards built in the panel](../user-dashboards/) are cached for a minute.

## Under tenancy

Your functions read the current tenant with `admin.CurrentTenant(r)` and narrow their own queries; the panel cannot narrow a query it does not run. See [Tenancy](../tenancy/).
