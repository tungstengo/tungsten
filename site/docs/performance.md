# Performance

The panel is a Go package in your app's binary: no PHP workers, no Node server, one process. The list reads only the page it shows, and the browser gets a small, pre-compressed bundle that is cached for a year.

## Measured against Filament 5

The same 5,000 companies on PostgreSQL, the same list and the same edit form, on one GitHub Actions runner (Ubuntu, 4 CPUs, December 2026), against Filament 5.12 on Laravel Octane with FrankenPHP, its fastest setup. In a headless Chrome, from the user's action to the result on screen (median of 15):

| | Tungsten | Filament on Octane | |
| --- | ---: | ---: | --- |
| Open the list (cache warm) | 228 ms | 214 ms | 7% slower |
| First visit, empty cache | 125 ms, 347 KB | 254 ms, 397 KB | 2× faster |
| Search, last keystroke to filtered rows | 371 ms | 773 ms | 2.1× faster |
| Sort by name | 120 ms | 235 ms | 2× faster |
| Open the edit form | 93 ms | 287 ms | 3.1× faster |

Under load, with 100 users signed in at once, each as a user of their own, opening lists and forms and saving one form in four, Tungsten serves 234 pages a second and saves 25 forms; Filament serves 45 and saves 5 (38 pages on PHP-FPM). A page counts with every request the browser sends for it, static files left out. The slowest 1% of saves take 1.4 s against 4.5 s. After the load the server uses 90 MB against 378 MB (220 MB on PHP-FPM). The benchmark ran three times that day: Tungsten served 4.9 to 5.3 times the pages, and these are the middle run's numbers.

The search figures include each panel's default debounce: 250 ms here, 500 ms in Filament. The method, the full tables (with PHP-FPM) and the workflow that runs it are in the repository's `bench/` folder; start "Benchmark" from the Actions tab to run it yourself.

## Large tables

On the demo's data in SQLite, grown to a million companies, timed on the server with a warm cache:

| Request | 100,000 rows | 1,000,000 rows |
| --- | ---: | ---: |
| Page 1 | 12 ms | 6.5 ms |
| Page 10,000 | 28 ms | 48 ms |
| Last page | 32 ms | 174 ms |
| Search | 9.5 ms | 6.2 ms |
| Three filters at once | 22 ms | 199 ms |
| Tab counts (5 tabs) | 4.2 ms | 4.3 ms |
| Export to CSV, streamed | 4.5 s | 107 s |

A count the cache does not hold yet reads every matching row. On a million rows the first search takes 2 to 5 s in SQLite and about 1.5 s in PostgreSQL, where [an index for it](#search-on-postgresql) makes it faster; repeating a search with many matches takes milliseconds. Counts, totals and widgets are cached for 15 seconds. A user who saves something is given only counts computed after their save; other users see it within those 15 seconds, as they do a write made outside the panel. Requests that need the same count at once share one query.

## Index for your lists

Those numbers need indexes in the list's order. The list asks for ids first, `ORDER BY` your sort with `LIMIT`/`OFFSET`, then reads those rows; the database is fast only if it can walk an index in that order. On a table with soft deletes, which index that is depends on your database.

### SQLite and MySQL

```go
schema.Alter(ctx, "companies", func(table *schema.Blueprint) {
    table.Index("deleted_at", "created_at") // the default sort
    table.Index("deleted_at", "name")       // a sortable column
    table.Index("deleted_at", "city")       // a filter
})
```

On a table with soft deletes, **start each of those indexes with `deleted_at`**, and never index `deleted_at` alone. Every list asks for `deleted_at is null`; an index on that column alone rules out almost nothing, yet SQLite may pick it and sort the whole table. On a million rows that one index made every request take 2 seconds; the pairs above took page 1 to 6.5 ms.

### PostgreSQL

PostgreSQL cannot use those pairs for the order: it never takes `deleted_at is null` for a fixed value, so it reads every row and sorts. Put **the sort column first**, then `id` and `deleted_at`, which let it answer from the index alone. Filters keep `deleted_at` first.

```go
schema.Alter(ctx, "companies", func(table *schema.Blueprint) {
    table.Index("created_at", "id", "deleted_at") // the default sort
    table.Index("name", "id", "deleted_at")       // a sortable column
    table.Index("deleted_at", "city")             // a filter
})
```

On a million rows this took page 1 from 340 ms to 10 ms with its count cached. Do not give SQLite these indexes next to ones that start with `deleted_at`: it picks one of those and sorts the whole table.

### Search on PostgreSQL

A search looks for text anywhere in a column, which an ordinary index cannot help with. PostgreSQL's `pg_trgm` extension can. Index every column the list searches, in one index; a column left out makes the search read the whole table again:

```go
for _, sql := range []string{
    `create extension if not exists pg_trgm`,
    `create index companies_search_index on companies
        using gin (name gin_trgm_ops, city gin_trgm_ops, phone gin_trgm_ops)`,
} {
    if _, err := db.Exec(ctx, sql); err != nil {
        return err
    }
}
```

On a million rows, a search that finds little went from 1.5 s to under 0.1 s, and one that finds 73,000 rows from 1.4 s to under 1 s. The index needs at least three characters to help.

## What the page does

- **One round trip to a full table.** The first page load carries the menu, the user and the list's first rows, made by the same handlers with the same permission checks, so the table draws with its rows on the first render.
- **Small and cached.** JavaScript and CSS are compressed with brotli when the package is built and cached for a year at addresses that change with their content.
- **Streamed exports.** CSV and Excel files are written row by row in chunks, so a large export does not hold the server's memory.

## Your own widgets

Widgets and page blocks run your code on every load. Give a slow one `.CacheFor(time.Minute)`, which keeps its value per user and tenant.
