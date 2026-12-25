# Benchmark: the admin panel against Filament 5

Both panels show the same 5,000 companies with the same list (columns, tabs with counts, totals, filters, search, sorting, 25 rows a page) and the same four-tab edit form. Each is measured in a real headless browser, from the user's action to the result on screen, 15 times after a warm-up run, then under load.

## Results on Linux (GitHub Actions)

The [Benchmark workflow](../.github/workflows/bench.yml) runs `bench/linux/run.sh` on one GitHub runner (Ubuntu 24.04, 4 CPUs), one server after another on the same PostgreSQL 17 data, with sessions and caches in Redis on both sides:

- **Tungsten:** the demo app's binary, `APP_ENV=production`.
- **Filament (FPM):** Filament 5.12.7 on Laravel 13, PHP 8.5 with opcache (`validate_timestamps=0`), `php artisan optimize` and `filament:optimize`, a static PHP-FPM pool of 8 workers behind nginx.
- **Filament (Octane):** the same app on Laravel Octane with FrankenPHP, one worker per CPU: Filament's fastest setup.

It ran three times on 2026-12-22. The runners differ in speed, so the milliseconds do too, but the ratios stay: with 100 users Tungsten served 4.9, 5.2 and 5.3 times the pages of Filament on Octane. The numbers here are the middle run's ([the run](https://github.com/tungstengo/tungsten/actions/runs/51101453902), [its report](results/2026-12-22-linux/report.md)). Anyone can run it again from the repository's Actions tab ("Benchmark", "Run workflow"); the tables land on the run's page and the raw results in its artifact.

### In the browser

Headless Chrome, median of 15 in milliseconds, 90th percentile in brackets; lower is better.

| | Tungsten | Filament (FPM) | Filament (Octane) | Against Octane |
| --- | ---: | ---: | ---: | --- |
| Open the list (cache warm) | 228 (258) | 242 (360) | 214 (227) | 7% slower |
| First visit, empty cache | 125, 347 KB | 234, 454 KB | 254, 397 KB | 2× faster, 13% less to download |
| Search, last keystroke to filtered rows¹ | 371 (399) | 773 (807) | 773 (788) | 2.1× faster |
| Sort by name, click to reordered rows | 120 (141) | 255 (273) | 235 (250) | 2× faster |
| Open the edit form | 93 (106) | 291 (331) | 287 (319) | 3.1× faster |

¹ Includes each panel's default search debounce: 250 ms here, 500 ms in Filament.

Opening the list was level in one run (170 against 169 ms) and 15% slower in another (220 against 192 ms).

### Under load

k6 with 1 to 100 users at once for 20 seconds. Each signs in as a user of their own (`bench/linux/users.sql` adds them, `bench1@example.com` and on), the way the panel's sign-in page does it: Tungsten's sign-in API with the page's CSRF token, Filament's Livewire login. Then each opens the company list and an edit form again and again, and one time in four saves the form with a new phone number: a `PATCH` with the CSRF token for Tungsten, Livewire's `save` call for Filament. Every user comes from an address of their own (`X-Forwarded-For`, which both apps trust for this), so per-address limits apply per user as for real visitors.

A step sends every request the browser sends for it, static files left out, and counts when each answers 200 and a save passes validation. `measure.mjs` records them in the browser: Tungsten's list is five requests (the page with its first rows, then the notifications, the saved views, the tab counts and the menu's totals), its form four and a save five; Filament's list and form are one page each, rendered on the server, and a save two. Both serve static files cached for a year. The load script is [`load.js`](load.js).

**Pages per second, saves included** (saves per second in brackets):

| Users | Tungsten | Filament (FPM) | Filament (Octane) |
| ---: | ---: | ---: | ---: |
| 1 | 117 (13) | 10 (1) | 14 (2) |
| 10 | 223 (25) | 27 (3) | 38 (4) |
| 50 | 235 (25) | 32 (3) | 40 (3) |
| 100 | 234 (25) | 38 (3) | 45 (5) |

**Median / 99th percentile in milliseconds, with 100 users:**

| Step | Tungsten | Filament (FPM) | Filament (Octane) |
| --- | ---: | ---: | ---: |
| Open the list | 413 / 757 | 3323 / 4248 | 2317 / 3078 |
| Open a form | 314 / 584 | 3367 / 4156 | 2405 / 3036 |
| Save a form | 916 / 1432 | 3004 / 3514 | 3760 / 4502 |

With 100 users Tungsten serves 5.2 times the pages Filament on Octane does and saves five times as many forms. Each save also writes Tungsten's activity log and drops its cached counts; Filament keeps no activity log. The tables for 1, 10 and 50 users are in the [report](results/2026-12-22-linux/report.md).

### Memory after the load

Proportional set size (Pss), which counts memory that processes share, such as PHP-FPM workers' opcache, once in all.

| Tungsten | Filament (FPM) | Filament (Octane) |
| ---: | ---: | ---: |
| 90 MB, one process | 220 MB, 8 workers and nginx | 378 MB, FrankenPHP and its workers |

### Why it was ten times before

Until 2026-12-22 this page said 10.3 times the pages, against Filament 4.17 ([results of 2026-12-11](results/2026-12-11-linux)). That load test sent only the page and the record for Tungsten and left out what the page asks for after it: the notifications, the saved views, the tab counts and the menu's totals. It sends them now.

## Earlier results: a Windows laptop

The first comparison, before the Linux one: Windows 11 laptop, Edge 143, both panels on the same SQLite file, measured on 2026-12-06 in the same session (median of 15, 90th percentile in brackets; lower is better).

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

`bench/make-big-db.py` grows the demo data to 100,000 and 1,000,000 companies; `bench/big.ps1 -Db go-1m.sqlite` starts the demo on it and times each request on the server's side (median of 5, a warm cache). The list reads only its page: ids from an index with `LIMIT`/`OFFSET`, then those rows. Counts, totals and dashboard widgets are cached for 15 seconds; a user's own write makes them out of date for that user, and others see it within the 15 seconds.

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

A count the cache does not hold yet reads every matching row: see the first visits below. Counting fewer rows (an estimate past a threshold) is the next step for tables this size.

### PostgreSQL, and the first visit

Measured on 2026-12-16 on the same data in PostgreSQL 18 (1,000,440 companies, a Windows laptop, median of 5). "First" is after a write by the same user, so the count and totals are computed; "again" has them cached. "Before" is the panel up to alpha.18 with the index pairs that start with `deleted_at`; "now" also computes the list's three totals in one query, reads a search's matches before ordering them, and has the demo's PostgreSQL indexes.

| Request | Before: first / again | Now: first / again | Now, with a `pg_trgm` index |
| --- | ---: | ---: | ---: |
| Page 1 | 1301 / 338 ms | 602 / 10 ms | |
| Page 10,000 | 1484 / 606 ms | 603 / 71 ms | |
| Sort by name | 1263 / 348 ms | 567 / 8 ms | |
| Search, 73,048 matches | 4578 / 1023 ms | 1386 / 11 ms | 896 / 25 ms |
| Search, 4 matches | 5036 / 873 ms | 1529 / 714 ms | 95 / 50 ms |
| Search, no match | 4701 / 1260 ms | 1374 / 655 ms | 16 / 11 ms |

On SQLite the same searches (median of 3) went from 7.5 s to 5.0 s for many matches, and for none from over 20 s, or a 503 at the 30-second limit, to 2.8 s. The runs vary by tens of percent from one to the next; the steps between the columns are larger than that.

### The three databases on Linux

The `Large tables` workflow (Actions tab), or `bench/linux/big.sh` on your own machine, grows the demo to a million companies in SQLite, PostgreSQL and MySQL, a runner for each with 1 GB for the database's memory, and times them with `bench/big.py`. "First" is after a save by the same user, "again" has the counts and totals cached; medians of 3 on 2026-12-25:

| Request | SQLite: first / again | PostgreSQL 18 | MySQL 8.4 |
| --- | ---: | ---: | ---: |
| Page 1 | 130 / 3 ms | 204 / 5 ms | 327 / 8 ms |
| Page 10,000 | 145 / 16 ms | 225 / 25 ms | 381 / 55 ms |
| Last page | 182 / 50 ms | 285 / 87 ms | 513 / 193 ms |
| Sort by name | 252 / 122 ms | 204 / 5 ms | 328 / 9 ms |
| Sort by employees | 132 / 5 ms | 370 / 174 ms | 328 / 9 ms |
| Search, 73,000 matches | 1526 / 10 ms | 1404 / 7 ms | 4154 / 113 ms |
| Search, 3 matches | 755 / 737 ms | 2145 / 1066 ms | 2046 / 2018 ms |
| Search, no match | 765 / 745 ms | 1393 / 697 ms | 1982 / 1998 ms |
| One filter | 229 / 33 ms | 159 / 16 ms | 363 / 36 ms |
| Three filters at once | 354 / 33 ms | 93 / 15 ms | 474 / 40 ms |
| Tab: delivery (no index) | 1285 / 19 ms | 285 / 12 ms | 3204 / 21 ms |
| Tab counts (5 tabs) | 747 / 3 ms | 364 / 4 ms | 1912 / 4 ms |
| Export to CSV, 168 MB | 18.6 s | 25.3 s | 28.4 s |

The runners differ by tens of percent from one to the next: an hour earlier PostgreSQL's page 1 took 138 ms on the same data.

**What MySQL showed.** Page 1 took 1.8 s after a save. Its count takes 0.1 s; the rest was the list's `Sum` and `Avg`, for which MySQL found each company through an index on `deleted_at` and then looked it up in the table, a million times. With both columns in one index, `(deleted_at, employees, id, min_order)`, they take 0.16 s instead of 1.3 s, and the sort by employees 24 ms instead of 1.7 s. SQLite gained as much: page 1 went from 576 to 130 ms. A search has no such index: with `(deleted_at, name, city, phone)` MySQL took as long as before. With its default 128 MB of memory, MySQL took 2.5 s for totals it has to look up and 2.8 s for a search.

### The index that cost 2 seconds

The first 1,000,000-row run took 2.4 s for page 1, and every request about 2 s. The query log (`LOG_LEVEL=debug`) showed one query: the page's ids, `where deleted_at is null order by created_at desc`. The table had an index on `created_at` and one on `deleted_at`; SQLite took the second, which rules out almost nothing when nearly every row is live, and sorted the whole table. Indexes that start with `deleted_at`, `(deleted_at, created_at)` and one for each sortable column and filter, took page 1 to 6.5 ms. Every table with a trash wants them on SQLite. PostgreSQL needs others: it cannot walk those pairs in order, and takes `(created_at, id, deleted_at)`. `demo-app/tests/feature/list_index_test.go` asks SQLite, PostgreSQL and MySQL for their plan in CI.

## The Windows setup

- **This panel:** `demo-app` built with `go build`, `APP_ENV=production`, `APP_DEBUG=false`, serving its own pre-compressed (brotli) assets.
- **Filament:** Laravel 13 + Filament 4.17 in `bench/filament`, `APP_ENV=production`, `APP_DEBUG=false`, `php artisan optimize` and `filament:optimize`, PHP 8.5 with opcache (`validate_timestamps=0`), four `php-cgi` workers behind nginx with gzip: the Windows counterpart of a PHP-FPM pool.
- Both use database sessions on the same SQLite file layout and sign in as the same user.

Windows is not where either would run in production, and PHP is slower on Windows than on Linux; the numbers compare the two on equal ground, they are not absolute.

## Running it

On Linux: start the Benchmark workflow from the Actions tab, or run `bench/linux/run.sh` on a machine with Go, PHP 8.5 (composer, php-fpm, phpredis), nginx, Node, Chrome, k6, psql, PostgreSQL and Redis; its header lists the settings.

On Windows, the earlier laptop setup:

1. `scripts/admin-demo.ps1 -Fresh` once, then `python bench/make-db.py` (5,000 companies in `bench/data/`).
2. Filament: `composer create-project laravel/laravel filament`, `composer require filament/filament:^4.0`, `php artisan filament:install --panels`, copy `app/` from this folder's `filament/app`, point `.env` at `bench/data/filament.sqlite` in production mode, `php artisan optimize && php artisan filament:optimize`.
3. Start both: `bench/run-go.ps1` (port 8001) and `bench/run-filament.ps1` (port 8002).
4. `node bench/measure.mjs go`, wait a minute (Filament limits sign-ins to five a minute), `node bench/measure.mjs filament`. Results land in `bench/data/*.json`.

Close other heavy programs first; the script starts and ends its own browser.
