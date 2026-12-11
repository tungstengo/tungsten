# Performance

The panel is a Go package in your app's binary: no PHP workers, no Node server, one process. The list reads only the page it shows, and the browser gets a small, pre-compressed bundle that is cached for a year.

## Measured against Filament 4

The same 5,000 companies on PostgreSQL, the same list and the same edit form, on one GitHub Actions runner (Ubuntu, 4 CPUs, December 2026), against Filament 4.17 on Laravel Octane with FrankenPHP, its fastest setup. In a headless Chrome, from the user's action to the result on screen (median of 15):

| | Tungsten | Filament on Octane | |
| --- | ---: | ---: | --- |
| Open the list (cache warm) | 143 ms | 171 ms | 1.2× faster |
| First visit, empty cache | 57 ms, 282 KB | 177 ms, 368 KB | 3.1× faster |
| Search, last keystroke to filtered rows | 312 ms | 689 ms | 2.2× faster |
| Sort by name | 46 ms | 161 ms | 3.5× faster |
| Open the edit form | 44 ms | 195 ms | 4.4× faster |

Under load, with 100 users opening lists and forms at once, Tungsten serves 713 pages a second and Filament 56 (41 on PHP-FPM); after the load the server uses 80 MB against 375 MB (218 MB on PHP-FPM).

The search figures include each panel's default debounce: 250 ms here, 500 ms in Filament. The method, the full tables (with PHP-FPM) and the workflow that runs it are in the repository's `bench/` folder; start "Benchmark" from the Actions tab to run it yourself.

## Large tables

On the demo's data grown to a million companies, timed on the server with a warm cache:

| Request | 100,000 rows | 1,000,000 rows |
| --- | ---: | ---: |
| Page 1 | 12 ms | 6.5 ms |
| Page 10,000 | 28 ms | 48 ms |
| Last page | 32 ms | 174 ms |
| Search | 9.5 ms | 6.2 ms |
| Three filters at once | 22 ms | 199 ms |
| Tab counts (5 tabs) | 4.2 ms | 4.3 ms |
| Export to CSV, streamed | 4.5 s | 107 s |

A count the cache does not hold yet reads every matching row: the first search of a million rows took about 10 s, the next ones milliseconds. Counts, totals and widgets are cached for 15 seconds and dropped after any write made in the panel.

## Index for your lists

Those numbers need indexes in the list's order. The list asks for ids first, `ORDER BY` your sort with `LIMIT`/`OFFSET`, then reads those rows; the database is fast only if it can walk an index in that order.

```go
schema.Alter(ctx, "companies", func(table *schema.Blueprint) {
    table.Index("deleted_at", "created_at") // the default sort
    table.Index("deleted_at", "name")       // a sortable column
    table.Index("deleted_at", "city")       // a filter
})
```

On a table with soft deletes, **start each of those indexes with `deleted_at`**, and never index `deleted_at` alone. Every list asks for `deleted_at is null`; an index on that column alone rules out almost nothing, yet SQLite may pick it and sort the whole table. On a million rows that one index made every request take 2 seconds; the pairs above took page 1 to 6.5 ms.

## What the page does

- **One round trip to a full table.** The first page load carries the menu, the user and the list's first rows, made by the same handlers with the same permission checks, so the table draws with its rows on the first render.
- **Small and cached.** JavaScript and CSS are compressed with brotli when the package is built and cached for a year at addresses that change with their content.
- **Streamed exports.** CSV and Excel files are written row by row in chunks, so a large export does not hold the server's memory.

## Your own widgets

Widgets and page blocks run your code on every load. Give a slow one `.CacheFor(time.Minute)`, which keeps its value per user and tenant.
