# Forms

`Form()` describes the create and edit form. It is also the panel's write list: **only the columns named here are ever written**, whatever a request sends.

```go
func (Companies) Form() []field.Field {
    return []field.Field{
        field.Section("Company"),
        field.Text("name").Required().Max(160),
        field.BelongsTo("category_id", "categories").Required(),
        field.Select("city").Options(cities).Required().Half(),
        field.Email("email").Half(),
        field.Section("Shop"),
        field.Money("min_order").Currency("EUR").Min(0),
        field.Time("opens_at"),
        field.Toggle("published"),
    }
}
```

## Field types

| Field | Input | Stored as |
| --- | --- | --- |
| `field.Text(name)` | One line | text |
| `field.Textarea(name)` | Several lines | text |
| `field.Email(name)` | One line with the email rule | text |
| `field.Password(name)` | Masked; empty on edit keeps the old one, also when it is `Required()` | a hash (`hash.Make`), never sent back |
| `field.Number(name)` | A number: "1.5" or "1,5" | number |
| `field.Money(name)` | An amount: "12,50" or "12.50" | integer minor units (cents) |
| `field.Select(name)` | A list of options | the option's value |
| `field.Radio(name)` | Options as radio buttons | the option's value |
| `field.CheckboxList(name)` | Several options | a JSON array in a text column |
| `field.Toggle(name)` | A switch | boolean |
| `field.Date(name)` | A date picker, for a `date.Date` or a `time.Time`; a plain `date.Date` is always required, as only a `*date.Date` can be empty | date |
| `field.DateTime(name)` | A date and time picker, on the user's own clock as the lists show it | timestamp |
| `field.Time(name)` | "09:30" | text |
| `field.Color(name)` | A colour picker | "#rrggbb" |
| `field.Slug(name, from)` | Filled from another field while typing on the create page; a request to the API must send it | text |
| `field.Tags(name)` | Chips | "a, b" text; `.Shared()` keeps them in the panel's tables |
| `field.BelongsTo(name, resource)` | A searchable picker of another resource's records | the related id |
| `field.BelongsToMany(name, resource)` | A multi-picker, saved in a pivot table | rows of the pivot |
| `field.File(name)` | An upload; `.Image()` for pictures, `.Multiple(n)` for a gallery | the stored path |
| `field.Media(name)` | Files in the panel's media library, with alt text and thumbnails | the panel's own table |
| `field.Markdown(name)` | Markdown with a preview | text |
| `field.RichText(name)` | A formatting editor | cleaned HTML |
| `field.KeyValue(name)` | Ordered pairs: `.Keys("Monday", ...)` | JSON text |
| `field.Repeater(name)` | A list of small forms: `.Schema(fields...)`. `.AddLabel("Add branch")` names the button that adds one | JSON text |
| `field.Hidden(name)` | Nothing; carries a value | as given |

Money is stored as an integer: the model's field must be `int64` (or another integer type), and the app refuses to start on a float. Through the JSON API, a number is minor units and a string is an amount. A quantity with decimals, such as 1.5 kg, is a `Number` over a `float64` field: round it in your own calculations, since a float is not exact.

An amount your app keeps in Laravel's exact number, a `numeric.Decimal` over a `decimal` column, is a `Number` as well: `field.Number("total")` passes on every digit that was typed, and `column.Number("total")` shows every digit that was kept. PostgreSQL and MySQL round to the decimals the column has, so 0.07255 is 0.0726 in a `decimal(8, 4)`: give the column as many as you need. An amount larger than the column holds is refused at its field, with the most it takes, and so is a text longer than its column. Through the JSON API, send it as a string, `"149.99"`, as you get it.

## Rules

Rules run on the server on every save; errors come back next to each field, in the user's language.

| Rule | Checks |
| --- | --- |
| `.Required()` | A value is given |
| `.Min(n)`, `.Max(n)` | Characters for text (a RichText field's as they are stored, tags included), the value for numbers, whole amounts for money |
| `.Regex(pattern)` | The text matches |
| `.Unique(table, column)` | No other row has the value |
| none needed | A `Number` over an integer column takes whole numbers only; over a `float64` or a `numeric.Decimal` it takes decimals. It is typed as the user's language writes it: `25.000` is twenty-five thousand in Turkish and 25 in English, and the input shows what was understood |
| `.MinItems(n)`, `.MaxItems(n)` | How many a list field holds: the values of `Tags` and `CheckboxList` (500 without `MaxItems`, each counted once), the pairs of a `KeyValue` (50 without it), the records of a `BelongsToMany`, the items of a `Repeater`. A request holds about 1,000 values in all, which is what bounds a long Repeater |
| `.MaxKB(n)` | The size of an upload: 5 MB for `File` and 10 MB for `Media` unless set. A request larger than the largest `MaxKB` in the panel, or than 16 MB if that is more, is refused without being read to its end. One within it is read before the sign-in is checked, as Laravel for Go reads every request, so with a `MaxKB` of tens of megabytes also limit requests at your proxy |

`Email` fields check the address, `Select` and `Radio` values must be one of the options, and `BelongsTo` ids must exist in the related resource, within that resource's `Query`. A form saved over a record someone else changed since it was opened answers with a conflict, and the form asks what to keep. The panel knows by the record's `updated_at`, so a model without an `UpdatedAt` field has no such check: the last save wins. Links, files and shared tags count as well, though they are not in the record's own row: a change to them moves `updated_at` on. Either way a save writes only the fields the user changed, after checking the whole form: a column your app sets meanwhile, such as a balance or a status, keeps its new value.

`Unique` looks before it writes, so two saves in the same instant can both pass it. Give the column a unique index in its migration too: the database then refuses the second, and the form shows the same message on the field. An import, an action, a page's form and the profile say it too.

An index over two fields of the form, such as one booking per member and class, is the way to say that only the two together are taken: `table.Unique("member_id", "class_id")`. The form then says above its fields that a record with these values already exists.

### A rule of your own

A rule that looks at several values, or at other records, goes in the resource's `Can`: it is asked about the record as it would be saved. Refuse one field with `action.Invalid`, and the form stays open with your words under that field:

```go
func (Bookings) Can(r *web.Request, op admin.Op, b *models.Booking) error {
    switch op {
    case admin.OpView:
        return nil
    case admin.OpCreate, admin.OpUpdate:
        if b != nil && !b.EndsAt.After(b.StartsAt) {
            return action.Invalid("ends_at", "The end comes after the start.")
        }
        return nil
    }
    return auth.Deny("Bookings are kept.")
}
```

An edit asks `Can` about the record as it is before it asks about the new one, so a record that broke the rule before there was one cannot be corrected in the panel. Where there may be such records, put the rule in the model's hook.

A rule that holds outside the panel too belongs in the model's [hook](https://laravel.com/go/docs/models#hooks), which needs to know nothing of the panel: the framework's own error does the same.

```go
func (b *Booking) Creating(ctx context.Context) error {
    if !b.EndsAt.After(b.StartsAt) {
        return &web.InputError{Fields: validation.Errors{
            {Field: "ends_at", Messages: []string{"The end comes after the start."}},
        }}
    }
    return nil
}
```

The model's `Creating` and `Updating` hooks run on every save in the panel, a create, an edit, one in the list and each line of an import, and `Deleting` on every delete, all in the transaction of the write: a hook that fails leaves nothing behind. `Updating(ctx, values)` gets the new values beside the model, which still holds the old ones. An action's handler runs them where it writes with `model.Update` and the like, not with an update on a query.

Both refusals also show in the list where a value is edited, and beside the line of an imported file. A field that is not on the screen has no place for its message, so it shows above the form then. `auth.Deny("...")` refuses the save as a whole.

## Options

```go
cities := []string{"Ankara", "Istanbul", "Izmir"}
field.Select("city").Options(cities)

statuses := []field.Option{{Value: "live", Label: "Live"}, {Value: "draft", Label: "Draft"}}
field.Radio("status").Options(statuses)
```

`Options` takes strings, `field.Option` values, or a `map[string]string` of value to label. Those of a map stand in the order of their labels, as the user's language sorts them; the others stand as you wrote them.

A status is often a Go type of its own, `type ProductStatus string` with constants. An option's value is a string, so convert it; a badge's `Map` and `Tones` take the constants as they are:

```go
field.Select("status").Options([]field.Option{{Value: string(models.ProductDraft), Label: "Draft"}})
column.Badge("status").Map(map[any]string{models.ProductDraft: "Draft"})
```

`laravel admin:resource` writes both for you when the constants are in `models/`.

## Layout

- `field.Section("Contact")` starts a card; every field after it, up to the next section, belongs to it. `.Columns(1–4)` sets its grid and `.Span(n)` widens a field in it.
- `.Half()` puts two fields side by side.
- `field.Tab("Details")` splits the form into tabs, and `field.Step("Address")` into a wizard: Next checks the step's required fields, and every rule is checked again on save.
- `.Help("...")` writes a hint under a field and `.Placeholder("...")` inside it.

## Opening it filled in

The create form takes values from its address, by field name: `/admin/r/bookings/create?room_id=4&starts_at=2027-01-04T10:20` opens a booking for that room and hour, for a link in an email or on a page of yours. The user still sees the form and saves it. A password, a file and a BelongsToMany are not read, and neither is a field the user's form does not have.

## Behaviour

| Option | What it does |
| --- | --- |
| `.Default(v)` | The value on the create form |
| `.ReadOnly()` | Shown, never written; its `.Default(v)` is, when a record is created |
| `.VisibleWhen("delivery", true)` | Shown only while another field holds one of the values; a hidden field is neither checked nor written, and neither is one that depends on it. `""` stands for empty; a `CheckboxList` or `Tags` needs one of the values among its own. `BelongsToMany`, `Media`, `KeyValue`, `Repeater`, shared tags and translatable fields have no single value to go by |
| `.OnlyOnCreate()`, `.OnlyOnEdit()` | Shown on one of a record's two forms. The form of an action or a page, the settings and the items of a `Repeater` start anew each time, so `OnlyOnEdit` there stops the app at startup, and so does `OnlyOnCreate` in the profile |
| `.Translatable()` | One value per content language (Text, Textarea, Markdown, RichText) |
| `.VisibleTo(fn)` | Only for users `fn` allows; others do not get the field, and cannot write it. One exception: a record made from a [related list](../detail-and-relations/) belongs to the record it was made from, whoever sees that field; `Can` is asked with it filled in. To hide the value itself, [hide its column](../resources/#hiding-a-column-or-field-from-some-users) |
| `.Component("stars")` | Draw it with a component of your own, keeping the type's server rules |

## Uploads

```go
field.File("logo").Image().MaxKB(2048)
field.File("photos").Image().Multiple(8)
field.Media("gallery").Image().Multiple(12)
```

Every upload's type is read from its bytes, not its name or the browser's claim, and only these are taken: pictures, PDF, plain text, CSV and JSON, RTF, Word, Excel, PowerPoint and OpenDocument files, ZIP, 7z and gzip archives, and the usual audio and video. HTML, SVG, XML, files that start as a script (`#!/bin/sh`, `<?php`) and everything else are refused; other source code is stored as `.txt`. Files are stored under random names signed to the user and the field, and a save takes only the record's own files and uploads the same user made for that field: a request cannot point a record at another file on the disk. A file is 5 MB at most by default for `File`, 10 MB for `Media` (`MaxKB` changes it; `MaxKB(0)` means 64 MB), and a user may upload 60 files a minute and 500 MB a day (`ADMIN_UPLOAD_QUOTA_MB`). A file is uploaded when it is picked, and Save waits until it is in; one that no save puts in a record is deleted a day later, by the scheduler ([Production](../production/#the-scheduler)). `File` keeps paths in a column of the model; `Media` keeps files in the panel's own table, with alt text, order and thumbnails, so any resource can have one without a schema change. Run `go run . migrate` after adding the first field of either kind.

Both store on the `public` disk unless `.Disk(name)` says otherwise: a file there opens for everyone who has its address. For files only some may see, add [`.Private()`](../media/#private-files). A seeder may put a file on that disk and its path in the column; the panel shows it like an upload. Deleting a record deletes its `Media` files, but leaves a `File` field's on the disk, and so does putting another file in its place or taking it out, as your app may use the path elsewhere: delete it in your own code if nothing else needs it. Until then a file on the `public` disk opens at its old address.
