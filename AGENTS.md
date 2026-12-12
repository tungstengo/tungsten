# Tungsten

Tungsten, the admin panel for Laravel for Go, as Go modules joined by `go.work` (github.com/tungstengo/tungsten). Its sibling parity lives in github.com/tungstengo/parity (locally `C:\parity`).

- `admin/`: admin panel package for Laravel for Go (main product, v0.1 target ~2027-01-29).
- `plugins/`: official plugins, each a Go module of its own (`plugins/queue`: the queue and scheduler monitor).
- `demo-app/`: a Laravel for Go app (`laravel new demo-app --go`) that uses the panel. Its own `AGENTS.md` and `.agents/skills/` apply inside that folder.

## Rules

- Read the docs (`site/docs/`, `admin/README.md`) before changing behaviour, and keep them true: a change that departs from them updates them in the same commit.
- Never guess Laravel for Go APIs from Laravel PHP. Read the docs bundled with the installed version: `go list -m -f '{{.Dir}}' go.laravel.com` (run in `demo-app/`), then open `docs/<topic>.md`.
- Work one vertical slice at a time (e.g. "admin: a Money column formats minor units by currency, with a test"). Finish a slice before starting the next.
- Each slice ends with `go test ./...`, `go vet ./...` and `golangci-lint run ./...` (v2.15.0, config in `.golangci.yml`) passing in every module; CI (`.github/workflows/ci.yml`) runs the same plus the admin `dist` check, the UI unit tests, the PostgreSQL/MySQL matrix and the Playwright run. The commit message says what it closes.
- Keep Laravel for Go-specific code in the admin panel inside `admin/internal/lg` so that API changes in the beta are fixed in one place.

## Commands

- Test everything: `go test ./admin/... ./demo-app/... ./examples/shop/... ./examples/gallery/... ./plugins/queue/...`
- Admin UI unit tests (Node's own runner, no dependency): `cd admin/ui; npm test`; CI runs them before the build
- Admin tests on PostgreSQL or MySQL (CI's `admin-databases` job): set `ADMIN_TEST_DATABASE_URL` and `DATABASE_URL` to the server, e.g. `postgres://postgres:secret@127.0.0.1:5432/admin?sslmode=disable`, then `go test -p 1 ./admin/... ./demo-app/...`
- Car dealership example (a public site and its panel): `scripts/gallery-demo.ps1`, http://127.0.0.1:8020 and /admin, dealer@example.com / password
- Shop example (Go only, no Node): `scripts/shop-demo.ps1` (`-Fresh` reseeds), http://127.0.0.1:8010/admin, manager@ or clerk@example.com / password
- Run the demo app: `scripts/admin-demo.ps1` (`-Fresh` reseeds; SQLite by default, see `demo-app/.env`), or `cd demo-app; laravel dev`
- README GIF: `node scripts/admin-gif.mjs` while the demo runs (headless local Edge/Chrome, ffmpeg) rewrites `admin/docs/demo.gif`
- Laravel CLI: `~/.laravel/bin/laravel` (Herd's older `laravel.bat` may appear earlier on PATH and does not support `--go`)
