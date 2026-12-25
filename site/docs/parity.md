# Parity

`parity` proves that a port behaves like the original. It sends the same requests to your old Laravel PHP app and to its Laravel for Go (or Rust) rewrite, then reports every difference: status codes, redirects, JSON field by field, Inertia page props, texts line by line, and the rows each request adds, changes or removes in the database.

It is one binary, it exits non-zero when the apps differ, and it writes JUnit XML, so it sits in CI next to your tests.

```out
$ parity run
PASS  Home page (scenarios/home.yaml)
  reset both apps (2.4s)
  ok    1. GET /  [200]
FAIL  Log in and publish a post (scenarios/posts.yaml)
  reset both apps (2.3s)
  ok    1. GET /login  [200]
  ok    2. POST /login  [302]
  diff  3. POST /posts
        location: old "/posts", new "/posts?created=1"
  diff  4. GET /api/posts
        json $.data[0].title: old "First post", new "Second post"

2 scenarios, 1 failed; 5 steps, 2 with differences
```

## Install

```sh
go install {{parity_module}}/cmd/parity@latest
```

Or download a binary for Linux, macOS or Windows from the [releases page]({{parity_repo}}/releases).

## Quick start

```sh
parity init                        # writes parity.yaml and scenarios/home.yaml
parity discover --php ../old-app   # a smoke test of every page, from the PHP routes
# set old.url and new.url in parity.yaml, start both apps
parity run
```

`discover` reads `php artisan route:list --json` and writes a GET step for every route without parameters: a first scenario that checks every page answers the same, before you write any by hand.

## parity.yaml

```yaml
old:                                   # the Laravel PHP app
  url: http://127.0.0.1:8000
  dir: ../old-app                      # where reset runs, relative to this file
  reset: php artisan migrate:fresh --seed --force
  db: mysql://root@127.0.0.1:3306/app_old

new:                                   # its port
  url: http://127.0.0.1:8080
  dir: ../new-app
  reset: ./app migrate:fresh --seed --force
  db: mysql://root@127.0.0.1:3306/app_new

track_tables: [users, posts, comments]
compare_headers: [content-type]

ignore:
  columns: [id, created_at, updated_at, remember_token]
  json: ["$..id", "$..created_at", "$..updated_at", "$.props.head"]
```

| Key | Meaning |
| --- | --- |
| `old`, `new` | Each app's base `url`; an optional `reset` command, run in `dir` before every scenario on both sides, and a `db` |
| `db` | `mysql://` or `mariadb://`, `postgres://`, `sqlite:path` (relative to parity.yaml) or `sqlite:///absolute/path` |
| `track_tables` | Tables snapshotted before and after every step; the two sides' changes are compared |
| `compare_headers` | Response headers compared on every step; none by default |
| `ignore.columns` | Columns left out of tracked rows |
| `ignore.json` | Paths left out of JSON bodies and Inertia pages: `$.a.b`, `$..a`, `[*]`, `[n]` |
| `ignore.text` | Regular expressions; what they match is left out of texts, such as the time in a CSV download |
| `csrf` | The cookie and header the token travels in; `XSRF-TOKEN` and `X-XSRF-TOKEN` by default, as in both Laravel PHP and Laravel for Go |

Resetting both apps before every scenario makes each one start from the same data, so a difference is the code's, not the database's.

## Commands

| Command | |
| --- | --- |
| `parity init [dir]` | Write a sample `parity.yaml` and `scenarios/home.yaml`; `--force` overwrites |
| `parity discover` | Write `scenarios/routes.yaml` from the PHP app's routes: `--php dir`, or `--from routes.json` without PHP |
| `parity run [scenario...]` | Run the scenarios, all of `scenarios/` by default. `-c parity.yaml`, `--scenarios dir`, `--no-reset`, `--fail-fast`, `--html report.html`, `--junit junit.xml` |
| `parity explain <scenario> <step>` | Run up to one step and show both apps' full answers: status, headers, body, database changes, the differences on top. `--markdown` writes it ready for an issue or an AI agent |
| `parity --version` | |

Exit codes: `0` the apps match, `1` they differ, `2` parity could not run (a bad configuration or a key it does not know, a failed reset, a database or an app that does not answer, an answer over 10 MiB).

Next: [writing scenarios](../parity-scenarios/).
