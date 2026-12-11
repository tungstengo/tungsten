# Benchmark: the admin panel against Filament 4

Both panels show the same 5,000 companies from the same SQLite data, with the same list (columns, tabs with counts, totals, filters, search, sorting, 25 rows a page) and the same four-tab edit form. Each is measured in a real headless Edge, from the user's action to the result on screen, 15 times after a warm-up run.

## Results

Windows 11 laptop, Edge 143, measured on 2026-12-06, both panels in the same session (median of 15, 90th percentile in brackets; lower is better).

| | This panel | Filament 4.17 | |
| --- | ---: | ---: | --- |
| Open the list (cache warm) | 394 ms (443) | 461 ms (507) | 15% faster |
| First visit, empty cache | 320 ms, 258 KB | 508 ms, 423 KB | 1.6× faster, 40% less to download |
| Search, last keystroke to filtered rows¹ | 380 ms (422) | 948 ms (987) | 2.5× faster |
| Sort by name, click to reordered rows | 110 ms (142) | 417 ms (431) | 3.8× faster |
| Open the edit form | 383 ms (416) | 483 ms (718) | 1.3× faster |
| Server memory after the run | 46 MB (one process) | ~280 MB (4 php-cgi + nginx) | 6× less |

¹ Includes each panel's default search debounce: 250 ms here, 500 ms in Filament.

Server time alone, from `scripts/admin-bench.ps1` against the same data: list 18 ms, sorted 17 ms, search 19 ms, schema 5 ms (median of 20).

### What the first runs found

The first comparison had this panel level with Filament on opening the list and behind on the first visit. Measuring showed why, and each fix is now in the panel:

- The built JS and CSS went out uncompressed and with `Cache-Control: no-cache`. They are now pre-compressed with brotli at build time and cached for a year at their versioned address; font names carry a hash (680 KB → 258 KB on a first visit).
- The page asked for the menu (schema), the user, then the rows, one after another. The shell now carries the schema, the user and, on a list page, the list's first answer, made by the same handler with the same permission checks, so the table draws with its rows on the first render.

## Large tables

`bench/make-big-db.py` grows the demo data to 100,000 and 1,000,000 companies; `bench/big.ps1 -Db go-1m.sqlite` starts the demo on it and times each request on the server's side (median of 5, a warm cache). The list reads only its page: ids from an index with `LIMIT`/`OFFSET`, then those rows. Counts, totals and dashboard widgets are cached for 15 seconds and dropped after any write.

| Request | 100,000 rows | 1,000,000 rows |
| --- | ---: | ---: |
| Page 1 | 12 ms | 6.5 ms |
| Page 10,000 | 28 ms | 48 ms |
| Last page | 32 ms | 174 ms |
| Sort by name, page 10,000 | 35 ms | 48 ms |
| Search "harbour" | 9.5 ms | 6.2 ms |
| City + published + category filter | 22 ms | 199 ms |
| Tab counts (5 tabs) | 4.2 ms | 4.3 ms |
| Dashboard / widgets | 6.6 / 3.6 ms | 5.6 / 3.3 ms |
| Export to CSV (streamed) | 4.5 s, memory 63 → 67 MB | 107 s, memory 73 → 136 MB |

A count the cache does not hold yet reads every matching row: the first search of 1,000,000 rows took 10 s, the next ones 6 ms. Counting fewer rows (an estimate past a threshold) is the next step for tables this size.

### The index that cost 2 seconds

The first 1,000,000-row run took 2.4 s for page 1, and every request about 2 s. The query log (`LOG_LEVEL=debug`) showed one query: the page's ids, `where deleted_at is null order by created_at desc`. The table had an index on `created_at` and one on `deleted_at`; SQLite took the second, which rules out almost nothing when nearly every row is live, and sorted the whole table. Indexes that start with `deleted_at`, `(deleted_at, created_at)` and one for each sortable column and filter, took page 1 to 6.5 ms. Every table with a trash wants them; the admin README says so under "Large tables".

## Setup

- **This panel:** `demo-app` built with `go build`, `APP_ENV=production`, `APP_DEBUG=false`, serving its own pre-compressed (brotli) assets.
- **Filament:** Laravel 13 + Filament 4.17 in `bench/filament`, `APP_ENV=production`, `APP_DEBUG=false`, `php artisan optimize` and `filament:optimize`, PHP 8.5 with opcache (`validate_timestamps=0`), four `php-cgi` workers behind nginx with gzip: the Windows counterpart of a PHP-FPM pool.
- Both use database sessions on the same SQLite file layout and sign in as the same user.

Windows is not where either would run in production, and PHP is slower on Windows than on Linux; the numbers compare the two on equal ground, they are not absolute.

## Running it

1. `scripts/admin-demo.ps1 -Fresh` once, then `python bench/make-db.py` (5,000 companies in `bench/data/`).
2. Filament: `composer create-project laravel/laravel filament`, `composer require filament/filament:^4.0`, `php artisan filament:install --panels`, copy `app/` from this folder's `filament/app`, point `.env` at `bench/data/filament.sqlite` in production mode, `php artisan optimize && php artisan filament:optimize`.
3. Start both: `bench/run-go.ps1` (port 8001) and `bench/run-filament.ps1` (port 8002).
4. `node bench/measure.mjs go`, wait a minute (Filament limits sign-ins to five a minute), `node bench/measure.mjs filament`. Results land in `bench/data/*.json`.

Close other heavy programs first; the script starts and ends its own browser.
