# Contributing

Thanks for helping. Issues and pull requests are welcome, in English or Turkish.

## Before you start

- For anything larger than a small fix, open an issue first so we can agree on the approach.
- Tungsten targets [Laravel for Go](https://laravel.com/go), which is in beta. Check the docs bundled with the version in `go.mod` (`go list -m -f '{{.Dir}}' go.laravel.com`, then `docs/`) rather than assuming the PHP API.
- In `admin/`, keep code that touches Laravel for Go internals inside `admin/internal/lg`, so a framework change is fixed in one place.

## Checks

A pull request should pass what CI runs:

```sh
cp demo-app/.env.example demo-app/.env
go test ./admin/... ./demo-app/... ./examples/shop/... ./examples/gallery/...
go vet ./admin/... ./demo-app/... ./examples/shop/... ./examples/gallery/...
(cd admin && golangci-lint run ./...) && (cd examples/shop && golangci-lint run ./...) && (cd examples/gallery && golangci-lint run ./...)   # v2.15.0
(cd admin/ui && npm test)                  # the UI's unit tests
```

If you change the admin UI (`admin/ui`), run `npm ci && npm run build` there and commit `admin/dist`: the Go package embeds it, and CI checks that it matches a fresh build.

parity has [its own repository](https://github.com/tungstengo/parity) and its own guide.

Add a test with every behaviour change; table tests are the usual shape here.
