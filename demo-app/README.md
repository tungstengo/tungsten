# Business directory: the demo app

A [Laravel for Go](https://laravel.com/go) app with everything the [admin panel](../admin) has switched on: a business directory (companies, their categories and amenities), roles, dashboards, a page of its own and all seven [official plugins](../plugins). The panel's browser tests run against it.

Try it at [full.tungstengo.com](https://full.tungstengo.com/admin); it resets every hour.

## Run it

```sh
cp .env.example .env
go run . key:generate
go run . migrate:fresh --seed     # SQLite, or the database DATABASE_URL names in .env
go run . serve                    # http://127.0.0.1:8000/admin
```

| Sign in as | Password | May |
| --- | --- | --- |
| admin@example.com | password | everything |
| editor@example.com | password | add and change what is in the directory, delete nothing |
| viewer@example.com | password | look at it |

`scripts/admin-demo.ps1`, from the repository's root, builds the panel's interface first and then starts the app; `-Fresh` reseeds it.

## Where to look

- `bootstrap/app.go`: where the panel is registered, with its resources, roles and plugins.
- `panel/`: each of those: the resources, the report page, the roles, the settings.
- `database/`: the tables and the data the seeders write.

For smaller apps to read, see [the shop](../examples/shop) and [the car dealership](../examples/gallery).

A security problem in the panel goes to its [security policy](../SECURITY.md), not here.
