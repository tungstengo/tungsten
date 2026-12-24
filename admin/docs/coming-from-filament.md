# Coming from Filament

If you have built panels with Filament, you know most of this one already: resources with a table, a form, filters, tabs and actions, widgets on a dashboard, policies for who may do what. This page maps each piece, using one resource written both ways: the companies list of the [benchmark](performance.md), built in Filament 4 in the repository's `bench/filament` and in Go in `demo-app/panel/resources.go`.

## The resource

A Filament resource is a class with a model, a `form`, a `table` and the pages it routes. Here it is a Go type that embeds `admin.Base` with the model, and the pages come with it: list, create, edit and a record page, under `/admin/r/companies`.

```php
class CompanyResource extends Resource
{
    protected static ?string $model = Company::class;

    public static function form(Schema $schema): Schema { return CompanyForm::configure($schema); }
    public static function table(Table $table): Table { return CompaniesTable::configure($table); }
}
```

```go
type Companies struct{ admin.Base[models.Company] }

func (Companies) Meta() admin.Meta {
    return admin.Meta{Slug: "companies", Label: "Companies", Icon: "building", DefaultSort: "-created_at", SoftDeletes: true}
}
func (Companies) Table() []column.Column { /* ... */ }
func (Companies) Form() []field.Field    { /* ... */ }
```

`Meta` holds what Filament spreads over static properties: the label, the menu icon and group, the default sort, soft deletes, the columns search reads. `laravel admin:resource Company` writes a first version from the model, as `make:filament-resource` does.

## The table

| Filament | Here |
| --- | --- |
| `TextColumn::make('name')->sortable()->searchable()` | `column.Text("name").Sortable().Searchable()` |
| `TextColumn::make('category.name')` | `column.BelongsTo("category_id", "categories")` |
| `TextColumn::make('amenities.name')->badge()` | `column.BelongsToMany("amenities", "amenities").Through("amenity_company", "company_id", "amenity_id")` |
| `ImageColumn::make('logo')` | `column.Image("logo")` |
| `ToggleColumn::make('published')` | `column.Toggle("published")` |
| `IconColumn::make('delivery')->boolean()` | `column.Boolean("delivery")` |
| `->badge()->color(...)` | `column.Badge("status").Map(...).Tones(...)` |
| `->summarize([Sum::make(), Average::make()])` | `.Sum().Avg()` |
| `->since()` | `.Since()` |
| `->toggleable(isToggledHiddenByDefault: true)` | `.HiddenByDefault()` |
| `TextInputColumn` | `.Editable()`, saved through the form field with its rules |
| `->defaultSort('created_at', 'desc')` | `Meta.DefaultSort: "-created_at"` |

Every column can be toggled by the user; `HiddenByDefault` only decides where it starts. See [Tables](tables.md).

## The form

| Filament | Here |
| --- | --- |
| `TextInput::make('name')->required()->maxLength(160)` | `field.Text("name").Required().Max(160)` |
| `Select::make('category_id')->relationship('category', 'name')->searchable()` | `field.BelongsTo("category_id", "categories").Display("name")` |
| `Select::make('city')->options(...)` | `field.Select("city").Options(cities)` |
| `Toggle`, `Radio`, `TagsInput` | `field.Toggle`, `field.Radio`, `field.Tags` |
| `FileUpload::make('photos')->image()->multiple()->maxFiles(8)` | `field.File("photos").Image().Multiple(8)`, or `field.Media` for the media library |
| `Repeater::make('branches')->schema([...])` | `field.Repeater("branches").Schema(...)` |
| `KeyValue`, `MarkdownEditor`, `RichEditor` | `field.KeyValue`, `field.Markdown`, `field.RichText` |
| `->regex(...)`, `->unique()` | `.Regex(...)`, `.Unique("companies", "slug")` |
| `->numeric()->minValue(1)->maxValue(50)` | `field.Number(...).Min(1).Max(50)` |
| `Toggle::make('delivery')->live()` with `->visible(fn (Get $get) => $get('delivery'))` | `.VisibleWhen("delivery", true)` |

Layout is where the two differ most. Filament nests fields inside `Tabs`, `Tab` and `Section` components; here the form is one flat list, and `field.Tab("General")` or `field.Section("Public details")` gathers the fields that follow it, up to the next one:

```go
field.Tab("General"),
field.Text("name").Label("Company name").Required().Max(160),
field.Select("city").Label("City").Options(cities).Required().Half(),
field.Tab("Contact and media"),
field.Section("Public details").Help("Shown on the company's public page."),
field.Text("phone").Label("Phone").Regex(phonePattern).Required().Half(),
```

A hidden field is neither checked nor written, so a `VisibleWhen` field never needs a matching rule on the server. See [Forms](forms.md).

## Filters, tabs and search

| Filament | Here |
| --- | --- |
| `SelectFilter::make('category_id')->relationship('category', 'name')` | `filter.BelongsTo("category_id", "categories")` |
| `SelectFilter::make('city')->options(...)` | `filter.Select("city").Options(cities)` |
| `TernaryFilter::make('published')` | `filter.Boolean("published").Labels("Published", "Draft")` |
| A `Filter` with min and max inputs and a `query` callback | `filter.NumberRange("employees")` |
| A `Filter` with two `DatePicker`s | `filter.DateRange("created_at")` |
| `getTabs()` with `Tab::make()->modifyQueryUsing(...)` | `Tabs()` with `admin.NewTab("live", "Published").Where("published", true)` |

Tabs show their counts without extra code. Filters, sorting, search and the page are in the URL, so a filtered list can be bookmarked or shared. See [Filters and tabs](filters-and-tabs.md).

## Actions

| Filament | Here |
| --- | --- |
| `EditAction`, `DeleteAction`, `DeleteBulkAction` | Built in; `Can` decides who sees them |
| `Action::make('duplicate')->action(fn (Company $record) => ...)` | `action.Row("duplicate", "Duplicate").Handle(duplicate)` |
| `BulkAction::make('publish')->action(fn (Collection $records) => ...)` | `action.Bulk("publish", "Publish").Handle(publish)`, with the ids in `in.IDs` |
| A header action on the list page | `action.Header("publish_drafts", "Publish drafts")` |
| `->schema([...])` (an action's form) | `.Form(field.BelongsTo(...), field.Toggle(...))` |
| `->requiresConfirmation()` | `.Confirm()` |
| `Notification::make()->title(...)->send()` | `return action.Message("Published %d.", n)` |

A handler gets the request and the input and returns a result: no Livewire component in between. See [Actions](actions.md).

## Who may do what

| Filament | Here |
| --- | --- |
| `canAccessPanel()` on the user | `Config.CanAccess` |
| A policy: `viewAny`, `view`, `create`, `update`, `delete`, `restore`, `forceDelete` | One `Can(r, op, record)` method, with `admin.OpView`, `OpCreate`, `OpUpdate`, `OpDelete`... |
| `getEloquentQuery()` | `Query(r, q)` |
| `->visible(fn () => auth()->user()->isAdmin())` on a field, column or action | `.VisibleTo(isAdmin)`; on a column it also covers the form, exports, search, filters and the activity log |
| A roles and permissions plugin | `Config.Roles`, built in: a matrix of resources and operations |

`Can` and `Query` run on every read and write, however it arrives: the list, a record by id, an export, a picker in another form. See [Resources](resources.md) and [Roles](roles.md).

## Relations, widgets and pages

| Filament | Here |
| --- | --- |
| A relation manager | `Relations()` with `admin.HasMany("companies", "category_id")`, on the record page |
| An infolist on the view page | `Detail()` with columns and `column.Section` |
| `StatsOverviewWidget` with `Stat::make(...)` | `widget.NewStat("Revenue today", fn)` returning a `widget.Stat` |
| `ChartWidget` | `widget.Line`, `widget.Bar`, `widget.CountPerDay` |
| A custom page | `page.New("reports", "Reports")` with blocks |
| Database notifications | `Config.Notifications` and `admin.Notify(ctx, userID, ...)` |
| Spatie settings plugin | `Config.Settings` |
| Filament Shield | `Config.Roles` |
| Spatie tags, media library and translatable plugins | `field.Tags(...).Shared()`, `field.Media`, `.Translatable()` |

## What is different underneath

- **No Livewire round trip.** The interface is a React app that asks the server for JSON. Sorting, paging and searching fetch rows; they do not re-render the page on the server. That is most of the difference in the [benchmark](performance.md).
- **One binary.** The interface is built into the package: no `npm run build`, no `filament:assets`, nothing to publish after an upgrade. `go get`, build, migrate.
- **Mistakes stop the app, not a page.** Each resource's table, form, filters and actions are built once at startup, so a mistake in them, such as an editable column without a matching field, an action without a handler or two resources with one slug, stops the app with the resource's name.
- **A smaller ecosystem.** Filament has hundreds of community plugins; this panel has a [plugin API](plugins.md) and builds in what a back office most often adds (roles, settings, tags, media, translations, dashboards).

## Moving a whole app

When the whole Laravel app moves to Laravel for Go, not only its panel, [parity](https://tungstengo.com/docs/parity/) sends the same requests to the old app and the new one and reports every difference, so the port can be checked before it goes live.
