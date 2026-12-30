# Tables

`Table()` describes the list: which columns it shows, in what order, and how each looks. Every column names a database column.

```go
func (Companies) Table() []column.Column {
    return []column.Column{
        column.Image("logo"),
        column.Text("name").Sortable().Searchable(),
        column.BelongsTo("category_id", "categories"),
        column.Money("min_order").Currency("EUR").Sum(),
        column.Badge("status").Tones(map[any]string{"live": "positive", "draft": "neutral"}),
        column.Date("created_at").Since().Sortable(),
    }
}
```

## Column types

| Column | Shows |
| --- | --- |
| `column.Text(name)` | Text, on one line in the list and cut with an ellipsis where it is long; whole on the record's page |
| `column.Number(name)` | A number in the user's locale: `1.5` is "1,5" in Turkish. For an integer, a float, shown with up to three decimals, or a `numeric.Decimal`, shown with all it has |
| `column.Money(name)` | An integer of minor units (cents) as an amount: `.Currency("EUR")`; `.Whole()` rounds to whole amounts, "€25,000" for a price |
| `column.Badge(name)` | A coloured label; `.Map` names values, `.Tones` colours them |
| `column.Boolean(name)` | A check or a dash |
| `column.Toggle(name)` | A switch that saves in the row; needs a `field.Toggle` of the same name |
| `column.Date(name)` | A date; a timestamp's time is shown when the mouse rests on it. `.Since()` writes "3 days ago" |
| `column.BelongsTo(name, resource)` | The related record's title, linked to it for users who may view that resource. In the list's first column, and where the value is edited in the row, a click does that column's work instead |
| `column.BelongsToMany(name, resource)` | Chips for the records linked through a pivot table |
| `column.Image(name)` | A thumbnail of a stored image path |
| `column.Media(name)` | The first picture and the count of a Media field's files |
| `column.Tags(name)` | Chips for "a, b" text or a JSON array; `.Shared()` for shared tags |
| `column.Color(name)` | A swatch and the hex value |
| `column.KeyValue(name)` | Ordered pairs, such as opening hours |
| `column.Repeater(name)` | The items of a Repeater field |
| `column.Markdown(name)`, `column.RichText(name)` | A line of the text in the list, the whole of it on the record page |

## Options

| Option | What it does |
| --- | --- |
| `.Label("Company name")` | The header; by default the name, humanized |
| `.Sortable()` | Lets the user sort by it, a `BelongsTo` by its id rather than the name it shows. Nothing else sorts. Links, media and shared tags are kept outside the model's table, so they neither sort nor search; the app says so at startup. Text sorts ignoring case on every database ("Camry" before "CX-5"). |
| `.Searchable()` | The search box matches what the column stores: a Badge's value, not its label. On a `BelongsTo` column it matches the related record's shown name, among the records of that resource the user may see: a reservation is found by its guest's name |
| `.HiddenByDefault()` | Off until the user turns it on in the column picker |
| `.Editable()` | Edit the value in the row; see below |
| `.Sum()`, `.Avg()` | Totals under the list, over every page of the filtered rows |
| `.Map(map[any]string{...})` | Labels for the values of a Badge or Tags column: `true: "Live"` |
| `.Tones(map[any]string{...})` | Badge colours: `neutral`, `accent`, `positive`, `warning`, `danger` |
| `.Currency("EUR")` | The currency of a Money column |
| `.Since()` | Relative dates |
| `.Display("title")` | Which column of the related record a BelongsTo shows |
| `.Help("...")` | A mark next to the header, here and on the record's page, that opens these words |
| `.VisibleTo(fn)` | Only for users `fn` allows; see [Resources](../resources/) |

Search ignores case in every alphabet: `ärger` finds `Ärger` on SQLite, PostgreSQL and MySQL. The four letters i follow both Turkish and English: `istanbul` finds `İstanbul`, `ışık` finds `IŞIK` and `info` finds `INFO`, while `ı` and `i` stay two letters (`kır` does not find `kir`). Characters typed as part of a search, such as `%` or `*`, are matched literally.

Where empty values go in a sorted list is up to the database. From high to low, or newest first, PostgreSQL shows the rows without a value first; SQLite and MySQL show them last. From low to high it is the other way round. For a column that is mostly empty, such as the due date of a cheque, give the list a [tab](../filters-and-tabs/#tabs) that leaves those rows out:

```go
admin.NewTab("cheques", "Cheques").WhereNotNull("cheque_due_on")
```

## Editing in the row

`.Editable()` on a Text, Number or Money column turns its cells into inputs: click and type; Enter or leaving the cell saves, Escape cancels. On a Badge or Text column whose form field is a `field.Select`, the cell offers the field's options.

```go
column.Text("phone").Editable()
```

The cell saves through the form field of the same name, so it has the same rules, `Can(OpUpdate)` check and activity log entry as the form. The app refuses to start if that field is missing, read-only, conditional or shown only on create. A user who may not see the field sees the value, not an input.

## Totals

```go
column.Money("amount").Currency("EUR").Sum().Avg()
```

Totals cover every row the list's filters and search match, not just the page on screen. The sum of an exact number (`numeric.Decimal`) shows every digit it has, up to fifteen; an average shows up to two decimals, and up to four where it is below 1. A Money column's have its currency's decimals.

## Exports

The list's download button offers CSV and Excel. Both follow the list's filters, search, sort and visible columns, and stream the file, so a large export does not hold the server's memory. Image columns are left out, and a Media column gives its files' names. A file ends at 1,000,000 rows, and its last line says so. In Excel, numbers, amounts and dates are real values and the header row is frozen; times are written in the viewer's time zone. In the hour that comes twice when a clock is set back, a CSV writes one of the two times with its offset (`2026-11-01T01:30:00-05:00`), so that an import knows which it was. Exporting needs `OpExport`.

A resource with `Import: true` in its [`Meta`](../resources/) takes a CSV file back: the header names the form's fields, every row goes through the form's rules, and one wrong row means nothing is saved. A number's decimal mark is a dot or a comma. In a column of whole numbers, `25.000` is twenty-five thousand; in one that takes decimals it is 25, so write `25000` there. An amount is read by its groups of three, so `25.000` and `25,000` in a `Money` column are both twenty-five thousand, except in a currency with three decimals, such as the Kuwaiti dinar, where they are 25.

Text that a spreadsheet would run as a formula (`=`, `+`, `-`, `@` at the start) is escaped in CSV. In Excel, text cells are written as text, so the same text never runs as a formula there either.

## Large tables

The list reads ids for the page first, then those rows, and caches counts and totals for a few seconds. That stays fast on millions of rows only if the database can walk an index in the list's order, so index what your lists sort and filter by:

```go
table.Index("deleted_at", "created_at") // SoftDeletes on SQLite or MySQL
table.Index("created_at", "id", "deleted_at") // SoftDeletes on PostgreSQL
```

On a table with soft deletes, never index `deleted_at` alone: every list asks for `deleted_at is null`, and that index tempts SQLite into sorting the whole table. On SQLite a column of text needs an index that ignores case. [Performance](../performance/) says which indexes each database needs, and how to index a search.
