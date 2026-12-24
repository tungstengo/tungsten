# Tungsten documentation

The docs of the admin panel for Laravel for Go, for the version of `github.com/tungstengo/tungsten/admin` this folder came with. They are the pages of https://tungstengo.com/docs/, one file each. Laravel for Go is not Laravel PHP: never guess its APIs from PHP.

Generated from the site's sources (`site/docs`) by `go run . module-docs` in `site/`; do not edit these files.

## Getting started

- [Introduction](introduction.md): Tungsten is an admin panel package for Laravel for Go.
- [Installation](installation.md): Tungsten needs Go 1.27 or later and a Laravel for Go v0.5 app (laravel new myapp --go).
- [Quick start: a complete CRUD](quick-start.md): One page, top to bottom, for a products table: the migration, the model, the resource, who may do what, and tests.
- [Your first resource](first-resource.md): This page builds a resource for a Company model by hand, one method at a time, so you know what each part does.
- [Building with AI agents](ai-agents.md): Most new panel code is now written by asking an agent:
- [Sign-in and access](access.md): The panel has its own sign-in page at /admin/login, which checks your app's users with your app's session guard.
- [Coming from Filament](coming-from-filament.md): If you have built panels with Filament, you know most of this one already: resources with a table, a form, filters, tabs and actions, widgets on a dashboard, policies for who may do what.
- [Troubleshooting](troubleshooting.md): The problems people meet first, with what causes each and what fixes it.

## Resources

- [Resources](resources.md): A resource is one model's screens: a Go type in your app's panel package that embeds admin.Base[T].
- [Tables](tables.md): Table() describes the list: which columns it shows, in what order, and how each looks.
- [Forms](forms.md): Form() describes the create and edit form.
- [Filters and tabs](filters-and-tabs.md): Filters are the chips above a list; tabs are fixed views with counts, such as "Live" and "Drafts".
- [Actions](actions.md): Actions are the things a user does to records beyond editing them: publish a batch, send an invoice, recalculate totals.
- [Detail pages and relations](detail-and-relations.md): Each record has a page of its own at /admin/r/{resource}/{id}: its values, the records related to it and its history.

## Features

- [Dashboard widgets](dashboard.md): The panel's home page shows the numbers and charts you put in Config.Widgets, above the latest records.
- [User dashboards](user-dashboards.md): With Config.Dashboards = true, every user can build dashboards of their own from the lists they may see, without you writing a widget, and share them with everyone in their tenant.
- [Media library](media.md): field.Media attaches files to any record without a column for them.
- [Languages](languages.md): The panel speaks English, Arabic, German, Spanish, French, Brazilian Portuguese and Turkish.
- [Tags and translations](tags-and-translations.md): field.Tags("topics") stores tags as "a, b" text in a column of the model; column.Tags("topics") shows them as chips.
- [Pages, settings and notifications](pages-and-settings.md): Beyond resources, the panel has room for your own pages, app-wide settings, a notification bell and a record of who changed what.

## Appearance

- [Branding](branding.md): The panel carries your app's name, logo and colour without a build step.
- [Themes](themes.md): Each user picks a theme, light, dark or system mode and a density on the Appearance page, in the user menu.

## Security

- [Security](security.md): The panel aims to be safe without configuration: each protection below is covered by tests and on by default, but for two-factor sign-in and the password reset, which need a line each.
- [Roles](roles.md): A resource's Can is code you write.
- [Tenancy](tenancy.md): Tenancy splits the panel between teams, shops or branches.

## Plugins

- [Plugins](plugins.md): A plugin adds a part someone else wrote: a blog, a shop's orders, an audit report, a set of themes.
- [Events](events.md): Every write made in the panel dispatches admin.RecordChanged, through Laravel for Go's events.
- [Queue monitor](queue-monitor.md): The queue monitor shows the queue and the scheduler of a Laravel for Go app in its panel: how many jobs wait, which failed and why, how many ran each hour, and whether the scheduler runs at all.
- [System health](system-health.md): The system health page checks, each time it opens, whether what the app depends on works: the database, the cache, the default disk, the queue, the scheduler and the settings that matter in production.
- [Log viewer](log-viewer.md): The log viewer keeps the app's warnings and errors, from its web server and its queue workers, in the database and lists them in the panel.
- [Backups](backups.md): The backups plugin copies the database onto a disk every day and on demand, keeps the last few, and lists them in the panel to download.
- [Impersonation](impersonation.md): The impersonation plugin adds "Sign in as" to your users, so support staff can see the app as a user who reports a problem, and go back to their own account in one click.
- [Calendar](calendar.md): The calendar plugin shows the records of any resource with a date, such as reservations, appointments or deliveries, by month, by week or as a list.
- [AI assistants (MCP)](mcp.md): The MCP plugin lets an AI assistant such as Claude read your panel: "Which reservations this week are still unpaid?" is answered from the panel's records, as far as the person who asks may see them.

## Going further

- [Performance](performance.md): The panel is a Go package in your app's binary: no PHP workers, no Node server, one process.
- [Production](production.md): The panel is part of your app's binary, so you deploy it the way you deploy the app: follow the Laravel for Go deployment guide for the build, the server, the process manager and the load balancer.
- [Custom components](custom-components.md): When a built-in input, cell or widget is not enough, draw it with a React component of your own.
- [Upgrading](upgrading.md): How to move an app to a newer panel, and what an app made with an alpha has to look at on the way to 0.1.
- [Versions and limits](versions.md): What a release promises, what it does not yet, and the limits worth knowing before you build on the panel.
- [Help and services](help.md): Where to ask a question, report a problem, or get help from the people who make Tungsten.
