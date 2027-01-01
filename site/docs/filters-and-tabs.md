# Filters and tabs

Filters are the chips above a list; tabs are fixed views with counts, such as "Live" and "Drafts". Both narrow the same list, and both are declared: a filter the request names that the resource did not declare is ignored.

## Filters

```go
func (Companies) Filters() []filter.Filter {
    return []filter.Filter{
        filter.Select("city").Options(cities),
        filter.Boolean("published").Labels("Live", "Draft"),
        filter.BelongsTo("category_id", "categories"),
        filter.DateRange("created_at"),
        filter.NumberRange("employees"),
        filter.Text("phone"),
        filter.Tags("topics"),
    }
}
```

| Filter | Narrows to |
| --- | --- |
| `filter.Select(name)` | One of the options; `.Options` as on a form field |
| `filter.Boolean(name)` | Yes or no; `.Labels("Live", "Draft")` names them |
| `filter.BelongsTo(name, resource)` | A record of another resource, picked by search |
| `filter.DateRange(name)` | Between two dates, either end optional: days in the user's own time zone, as the list shows its times |
| `filter.NumberRange(name)` | Between two numbers, or two amounts on a `Money` column: `12.50`, as the list shows them |
| `filter.Text(name)` | Rows whose column contains the text |
| `filter.Tags(name, pool)` | Rows with a shared tag. `pool` is the one a `Tags` field or column of the resource keeps them in, and may be left out when it is the field's name |

`.Label("...")` renames a filter's chip. Each filter names a column, checked against the model at startup; `Tags` names a pool of tags, checked against the resource's own.

The list's state, with its filters, search, sort, tab and page, lives in the URL, so a filtered list can be bookmarked or sent to a colleague. With `Config.SavedViews = true`, users can also save the current state as a named view of their own. The views have a table: run `go run . migrate` after switching it on.

## Tabs

```go
func (Companies) Tabs() []admin.Tab {
    return []admin.Tab{
        admin.NewTab("live", "Live").Where("published", true),
        admin.NewTab("drafts", "Drafts").Where("published", false),
        admin.NewTab("no_logo", "No logo").WhereNull("logo"),
        admin.NewTab("large", "Large").WhereGe("employees", 250),
    }
}
```

An "All" tab comes first on its own. Each tab shows how many rows it holds, counted with the user's `Query` and cached for a few seconds.

| Condition | Rows where the column |
| --- | --- |
| `.Where(col, v)` | equals `v` |
| `.WhereNot(col, v)` | does not equal `v`, an empty one included |
| `.WhereNull(col)`, `.WhereNotNull(col)` | is empty, or is not |
| `.WhereGe(col, v)`, `.WhereLe(col, v)`, `.WhereLt(col, v)` | is at least, at most, or below `v` |

Several conditions on one tab must all hold. Tab conditions name model columns and are checked at startup. A tab on a column [hidden from the user](../resources/#hiding-a-column-or-field-from-some-users) is not shown to them. Nor is one on a value that only a field hidden from them would show.

## Search

The search box matches the columns marked `Searchable()` in `Table()` and those in `Meta.Search`. Ctrl+K searches every resource at once, with the same columns and each resource's `Query`, so it never finds a record outside it. A record that only `Can` refuses is found by its name, though it does not open: put such a rule [in `Query`](../resources/#query-which-rows-a-user-sees).

## CSV import

`Meta{Import: true}` adds an import button to the list. The file's header names form fields by name or label, as you wrote it or [in the user's language](../languages/#translate-your-labels), or by the heading of the field's column in the list, so an exported file can come back as it is. Where a heading is also what the form calls another field, it is that field; one that the list has over two columns is reported as ignored, since it does not say which is meant. Every row goes through the form's rules and the resource's `Can`, and one bad row imports nothing. A dry run lists the problems without writing. Cells may hold a BelongsTo's label instead of its id (of two records with one name, the older is taken: write the id where names repeat), and the label of a Select, Radio or CheckboxList option instead of its value, in capitals too (`KAPALI` for `Kapalı`), or the word the field's column shows for it with `Map`. Several names in one cell are parted by commas, and a name that has a comma stands in quotes, as an export writes it: `"Tea, coffee", Parking`. A blank cell saves an empty value, or a `Toggle` that is off; a field with no column in the file gets its `Default`. A time is on the clock of whoever imports the file, as an export writes it. A `KeyValue` cell is `Monday: 09:00-18:00; Tuesday: closed`, or the pairs as JSON where one holds a `;`, or a name with a `:`. File, Media, Repeater, read-only and edit-only fields are left out of imports: a column that names one is reported as ignored. A form whose File or Media field is `Required()` cannot be imported, as every row lacks the file. A file holds at most 5,000 rows and 5 MB; its first 500 columns are read, a cell of a BelongsToMany takes 500 names, and after 1,000 names that match no record the rest of the file is not looked at.

An import has ten minutes, where other requests have 30 seconds. A proxy in front of the app may give up sooner, and an import whose request ends before every row is in saves none: for large files, raise its time limit too (`proxy_read_timeout` in nginx).
