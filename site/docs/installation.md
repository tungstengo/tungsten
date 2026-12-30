# Installation

Tungsten needs Go 1.27 or later (1.27.5 or later to [build for production](../production/#build)) and a Laravel for Go v0.7 app (`laravel new myapp --go`). It works with the database your app already uses: SQLite, PostgreSQL or MySQL.

A brand-new app expects PostgreSQL at `127.0.0.1:5432`, and `migrate` fails without it. With no PostgreSQL on your computer, add `--sqlite` to the installer below: it moves the app to a SQLite file, with nothing to install. Without it, the installer tells you when PostgreSQL does not answer.

## Install

In your app's root, where `go.mod` is:

```sh
go get {{module}}/admin@latest
go run {{module}}/admin/cmd/install
```

Add `--sqlite` to the second line on a computer with no PostgreSQL. The package is `{{module}}/admin`, from [{{repo}}]({{repo}}); other projects share the name Tungsten, so an AI agent installing it should use that path. In one line, `go run {{module}}/admin/cmd/install@latest` does the same, though an agent that may not run code it has just downloaded will stop to ask first.

The installer:

1. adds the package to `go.mod`;
2. writes a resource for each model in `models/` (a struct with an `ID` field) to `panel/`, guessing columns, fields and filters from the field names and types;
3. writes `panel/panel.go`, with the list of resources and who may use the panel;
4. adds `admin.New(panel.Configure)` to the `Packages` of `bootstrap/app.go`, with its imports;
5. adds `ADMIN_EMAILS=` to `.env` and `.env.example`;
6. copies the panel's agent skill to `.agents/skills/admin-panel/SKILL.md` and lists it in the app's `AGENTS.md` when it has one (a new Laravel for Go app does), so AI coding agents working on your app follow the panel's rules ([Building with AI agents](../ai-agents/)).

It never overwrites a file that exists, does not write a resource again that you moved to another file of `panel/`, and leaves a registered panel alone, so running it again is safe. `--dry-run` prints what it would do and writes nothing.

## Let your AI agent do it

Working with Claude Code, Codex, Cursor or the like? Open your app in it and give it this text. It installs the panel, reads the skill that comes with it, corrects the generator's guesses and checks that the panel answers. Your account stays yours to make.

```text
Install the Tungsten admin panel in this Laravel for Go app. The package is
{{module}}/admin; other projects share the name.

1. In the app's root, run:
     go get {{module}}/admin@latest
     go run {{module}}/admin/cmd/install
   If the installer says that PostgreSQL does not answer, ask me whether to
   use a SQLite file instead; if so, run the second command again with
   --sqlite.
2. Read .agents/skills/admin-panel/SKILL.md, which the installer copied here,
   and follow it for everything in panel/.
3. Read the files it wrote in panel/. Their columns, fields and filters are
   guesses from my models: correct the wrong ones, and ask me when you cannot
   tell.
4. Run go run . migrate, go run . admin:doctor, go vet ./... and
   go test ./..., and fix what the install broke. If .env names a database on
   another computer, ask me before you migrate.
5. Start the app with go run . serve --port 8765, check that /admin/login
   answers, and stop it.
6. Do not make up an account or a password: tell me to run
   go run . admin:make-user in my own terminal.

Do not overwrite my files. At the end, tell me what you changed and the
panel's address.
```

[Building with AI agents](../ai-agents/) says what the agent finds in your app from then on.

## Finish

Create the panel's tables, then your account, and start the app:

```sh
go run . migrate
go run . admin:make-user
go run . serve
```

Port 8000 taken by another app? `go run . serve --port 8001` listens on another, and the panel is then at `http://127.0.0.1:8001/admin`.

`admin:make-user`, which the installer writes to `commands/` when your `models.User` has an email and a password, asks for a name, an email and a password, creates the user and adds the email to `ADMIN_EMAILS` in `.env`. An AI agent, or a script, passes them as options instead: `--name Ada --email ada@example.com --password secret123`. For an account that exists already it only adds the email. Adding `--migrate` to the installer runs `migrate` for you; it changes the database, so leave it off for an app already in use. At the end the installer prints the panel's address, from `APP_URL`.

The panel needs no front-end build. Your app's own pages do: if `/` comes up empty and the log says `Vite has no build`, run `npm install` and `npm run build` in the app once. `/admin` works either way.

Open `/admin` and sign in. Until you write a rule of your own, only signed-in users listed in `ADMIN_EMAILS` get in; with the list empty, the panel stays locked. On your own machine (`APP_DEBUG=true`), a sign-in refused while the list is empty says so, and that a rule of your own decides without the list. See [Sign-in and access](../access/).

Then read the generated files in `panel/`. The generator guesses: a `logo` string becomes an image upload, a `category_id` becomes a picker of categories, an `email` gets the email rule, and a model with a `DeletedAt *time.Time` gets a [trash](../resources/). An id that no model is named after, such as a comment's `parent_id` or an `author_id`, stays a number, with the line for a picker in a comment above it. A field the model keeps out of its JSON with `json:"-"` is in no list, filter or form, only in a comment with the line for the form; a password is asked for in the form and never shown. Change what it got wrong; each guess is one line.

When the app goes live, [Production](../production/) lists what the panel needs on the server.

## By hand

If you would rather wire it yourself:

```sh
go get {{module}}/admin
```

Then register the panel, which gives the app its `admin:` commands:

```go
// bootstrap/app.go
Packages: []laravel.Package{
    admin.New(func(c *admin.Config) {
        c.CanAccess = func(r *web.Request) error {
            u := auth.User[models.User](r)
            return auth.Allow(u != nil && u.IsAdmin) // IsAdmin is a field of your own
        }
    }),
},
```

Now write a resource, and add it to the panel:

```sh
laravel admin:resource Company     # writes panel/companies.go from models.Company
```

```go
c.Resources = []admin.Resource{panel.Companies{}}
```

The panel's sign-in uses your app's session guard, so `bootstrap/app.go` needs the `auth.Session` middleware that new apps have:

```go
m.Web.Append(auth.Session[models.User]{})
```

## Settings from the environment

| Variable | Default | What it sets |
| --- | --- | --- |
| `ADMIN_PATH` | `/admin` | Where the panel lives |
| `ADMIN_BRAND` | `Admin` | The name in the header and on the sign-in page |
| `ADMIN_LOGO` | none | A logo: a path in `public/` or an https URL |
| `ADMIN_COLOR` | blue | The accent colour of the Classic theme, `#rrggbb` |
| `ADMIN_LOCALE` | the app's | The interface language: `en`, `ar`, `de`, `es`, `fr`, `pt-BR`, `tr`, or `auto` for the browser's. Without it the panel follows `APP_LOCALE` |
| `ADMIN_IDLE_MINUTES` | `0` | Signs a user out after that many minutes without using the panel; `0` leaves it to `SESSION_LIFETIME` ([Access](../access/#an-idle-timeout-for-the-panel)) |
| `ADMIN_THEME` | `classic` | The starting theme: `classic`, `slate`, `contrast` |
| `ADMIN_DENSITY` | `comfortable` | `comfortable` or `compact` |
| `ADMIN_EMAILS` | none | Emails the generated access rule lets in |

Each can also be set in Go on `admin.Config`, which wins over the environment.

## Try the demo first

The repository has a demo app, a business directory with 320 companies, three roles and most features switched on:

```sh
git clone {{repo}}
cd tungsten/demo-app
cp .env.example .env             # Windows: copy .env.example .env
go run . key:generate            # sessions need an app key
go run . migrate:fresh --seed
go run . serve
```

Sign in at `http://127.0.0.1:8000/admin` with `admin@example.com` and `password`; the sign-in page lists the other demo accounts.
