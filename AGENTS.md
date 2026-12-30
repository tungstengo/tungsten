# Tungsten

Tungsten, the admin panel for Laravel for Go, as Go modules joined by `go.work` (github.com/tungstengo/tungsten). Its sibling parity lives in github.com/tungstengo/parity (locally `C:\parity`).

- `admin/`: admin panel package for Laravel for Go (main product, v0.1 target 2027-01-04, with the stable Laravel for Go).
- `plugins/`: official plugins, each a Go module of its own (`plugins/queue`: the queue and scheduler monitor; `plugins/health`: system health; `plugins/logs`: the log viewer; `plugins/backup`: database backups; `plugins/impersonate`: signing in as a user; `plugins/calendar`: records by date; `plugins/mcp`: AI assistants read the panel's records). `examples/plugin-starter` is a small complete plugin to copy when writing a new one.
- `demo-app/`: a Laravel for Go app (`laravel new demo-app --go`) that uses the panel. Its own `AGENTS.md` and `.agents/skills/` apply inside that folder.

## Rules

- Read the docs (`site/docs/`, `admin/README.md`) before changing behaviour, and keep them true: a change that departs from them updates them in the same commit. The panel's module carries a copy in `admin/docs/*.md`: after changing `site/docs/`, run `go run . module-docs` in `site/` (a site test fails until you do).
- Never guess Laravel for Go APIs from Laravel PHP. Read the docs bundled with the installed version: `go list -m -f '{{.Dir}}' go.laravel.com` (run in `demo-app/`), then open `docs/<topic>.md`.
- Work one vertical slice at a time (e.g. "admin: a Money column formats minor units by currency, with a test"). Finish a slice before starting the next.
- Each slice ends with `go test ./...`, `go vet ./...` and `golangci-lint run ./...` (v2.15.0, config in `.golangci.yml`) passing in every module; CI (`.github/workflows/ci.yml`) runs the same plus the admin `dist` check, the UI unit tests, the PostgreSQL/MySQL matrix and the Playwright run. The commit message says what it closes.
- The admin panel uses Laravel for Go's public types and calls directly (`web.Request`, `db`, `auth`). Put in `admin/internal/lg` what works around the framework or depends on how it behaves inside: dialect-specific SQL, the model-to-column mapping, error classification, rate limits, CSRF. A framework change is then mostly fixed there.

## Commands

- Test everything: `go test ./admin/... ./demo-app/... ./examples/shop/... ./examples/gallery/... ./examples/hotel/... ./examples/plugin-starter/... ./plugins/backup/... ./plugins/calendar/... ./plugins/health/... ./plugins/impersonate/... ./plugins/logs/... ./plugins/mcp/... ./plugins/queue/...`
- Admin UI unit tests (Node's own runner): `cd admin/ui; npm ci; npm test` (`npm ci` once per clone: one module imports React); CI runs them before the build
- Admin UI lint: `cd admin/ui; npm run lint` (oxlint: React's hook rules and correctness; `.oxlintrc.json` says why each rule left off is off). Mark a rare exception on its line with `// eslint-disable-next-line <rule> -- <why>`
- Admin UI browser tests: start the demo with `TRUST_PROXY=true` (else a fast run meets the rate limits), on a database seeded with `DEMO_OWNER_PASSWORD=password` in the environment (it makes owner@example.com, the admin the tests make users with), then `cd admin/ui; npx playwright test` (`E2E_CHANNEL=msedge` uses the installed Edge). With `E2E_COVERAGE=1`, `node e2e/coverage.mjs --lines` then lists the UI lines no test ran; CI fails below 80%. They write to the demo's database: `scripts/admin-demo.ps1 -Fresh` brings it back
- The site (its own `go.work`): `cd site; go test ./...`
- Admin tests on PostgreSQL or MySQL (CI's `admin-databases` job): set `ADMIN_TEST_DATABASE_URL` and `DATABASE_URL` to the server, e.g. `postgres://postgres:secret@127.0.0.1:5432/admin?sslmode=disable`, then `go test -p 1 ./admin/... ./demo-app/...`
- Plugin tests on PostgreSQL or MySQL (the same job): set `PLUGIN_TEST_DATABASE_URL` to the server, then `go test -p 2 ./plugins/queue/...` and so on. Each app of a test gets a database of its own there (`testdb_test.go`), gone when the test ends; a new plugin with tables copies that file
- Car dealership example (a public site and its panel): `scripts/gallery-demo.ps1`, http://127.0.0.1:8020 and /admin, dealer@example.com / password
- Hotel example (four houses, their site and back office; the largest example): `cd examples/hotel; cp .env.example .env; go run . key:generate; go run . migrate:fresh --seed; go run .`, http://127.0.0.1:8030 and /admin, director@ or manager@example.com / password. `HOTEL_SEED=large` seeds ten years (use PostgreSQL)
- Shop example (Go only, no Node): `scripts/shop-demo.ps1` (`-Fresh` reseeds), http://127.0.0.1:8010/admin, manager@ or clerk@example.com / password
- Run the demo app: `scripts/admin-demo.ps1` (`-Fresh` reseeds; SQLite by default, see `demo-app/.env`), or `cd demo-app; laravel dev`
- README GIF: `node scripts/admin-gif.mjs` while the demo runs (headless local Edge/Chrome, ffmpeg) rewrites `admin/docs/demo.gif`
- Public API against the last release: `bash scripts/apidiff.sh` (needs `go install golang.org/x/exp/cmd/apidiff@latest`); CI runs it, and a breaking change must be named in CHANGELOG.md
- Releasing: give what is under Unreleased in CHANGELOG.md a part of its own (`## admin/v… (date)`), add the same release to `site/changelog.md`, and what an app must do to `site/docs/upgrading.md`; a site test compares the two changelogs
- Try a newer Laravel for Go: `bash scripts/compat.sh v0.4.0` (no version: the newest published) moves every module's go.mod to it; `git checkout` the go.mod/go.sum files to undo. CI's nightly `Compatibility` workflow does the same and opens an issue on failure
- Laravel CLI: `~/.laravel/bin/laravel` (Herd's older `laravel.bat` may appear earlier on PATH and does not support `--go`)
