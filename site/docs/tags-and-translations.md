# Tags and translations

## Plain tags

`field.Tags("topics")` stores tags as "a, b" text in a column of the model; `column.Tags("topics")` shows them as chips. It suits a handful of free-form labels.

## Shared tags

`.Shared()` keeps the tags in the panel's own tables instead, so the model needs no column, the form suggests tags already in use, and a filter finds records by tag:

```go
field.Tags("topics").Shared()
column.Tags("topics").Shared()
filter.Tags("topics")
```

Run `go run . migrate` after adding the first one.

- As the user types, the form suggests up to 20 of the pool's tags: the one that was typed, then those that start with it, then those that contain it, each most used first.
- "Vegan" and " vegan " are one tag; the first spelling names it. Signs count: C, C++ and C# are three. A tag is at most 100 characters.
- The pool is named after the field. `Shared("product")` on fields of several resources makes them share one pool. Name it in the column and the filter as well, `column.Tags("topics").Shared("product")` and `filter.Tags("topics", "product")`: without it they look in the pool of the field's name, and the column stays empty.
- Under tenancy each tenant has its own pool.
- Suggestions come only from records the user may see: a pool shared with a resource they may not open, or rows a `Query` hides, never shows its tag names. Tags that only a resource's form shows, in no column or filter, are suggested to those who may create or edit its records.

In your code: `admin.TagsOf(ctx, "products", id, "topics")`. The last argument is the pool: the field's name, or the name given to `Shared`, as in `admin.TagsOf(ctx, "products", id, "product")`. It works outside the panel too, on a public page or in a job, also under tenancy.

## Translations

For content in more than one language, name the languages, the default first:

```go
c.ContentLocales = []string{"en", "tr"}
```

Then mark the fields to translate:

```go
field.Text("name").Required().Translatable()
field.Markdown("description").Translatable()
```

Text, Textarea, Markdown and RichText fields can be translatable, in a resource's form, on the settings page, in the profile and in an action's or a page's form. Without `ContentLocales` the app stops at startup, and so it does for a translatable field in a `Repeater`: give each language a field of its own there. The column keeps one value per language as JSON: `{"en": "Tea", "tr": "Çay"}`. The form gets a language switcher; while writing another language, a field's placeholder is the default language's text.

| | Behaviour |
| --- | --- |
| Rules | `Required` asks for the default language only; the other rules apply to each. `Unique` cannot be checked for one language, so the app stops at startup when a translatable field has it |
| Lists, record pages | The user's content language, falling back to the default |
| Pickers, the names of related records, search results | The default language; a search finds a word of any language |
| Existing data | A value stored as plain text before counts as the default language, so making a field translatable needs no data migration |
| API and table edits | Plain text changes the default language and keeps the others; the table's box holds that language's text |
| Export | The default language |
| Import | Plain text goes to the default language |

Keep them in a text column, `table.Text("name")`. A JSON column saves and searches too, but on PostgreSQL take `table.JSONB`, not `table.JSON`: a `json` column cannot be ordered there, so sorting the list by it fails, and so does every picker that names records by it. A search matches the text of each language, not the JSON around it, and so does a `filter.Text`. A sort goes by the stored text, so by the language whose code comes first in the alphabet, whoever reads the list, and in a `jsonb` column it does not follow the text at all: leave `.Sortable()` out where that is not the order you want. On PostgreSQL this search needs version 16 or later.

In your code, read one language with a fallback, never by parsing the JSON yourself:

```go
name := admin.Translation(product.Name, "tr", "en")
```

It cannot tell you that a translation is missing. `admin.Translations` can: it gives the languages that have a text, with their texts, and leaves the empty ones out. The second argument is your default language, which a value stored as plain text counts as:

```go
if _, ok := admin.Translations(product.Name, "en")["tr"]; !ok {
    // not translated into Turkish yet
}
```

## The panel's own language

Translations are for what your records hold. For the language of the menu, the buttons and your own labels, see [Languages](../languages/).
