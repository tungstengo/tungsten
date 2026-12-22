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

- As the user types, the form suggests the pool's tags, most used first, those starting with what was typed ahead.
- "Vegan" and " vegan " are one tag; the first spelling names it. A tag is at most 100 characters.
- The pool is named after the field. `Shared("product")` on fields of several resources makes them share one pool.
- Under tenancy each tenant has its own pool.
- Suggestions come only from records the user may see: a pool shared with a resource they may not open, or rows a `Query` hides, never shows its tag names.

In your code: `admin.TagsOf(ctx, "products", id, "topics")`.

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

Text, Textarea, Markdown and RichText fields can be translatable. The column keeps one value per language as JSON: `{"en": "Tea", "tr": "Çay"}`. The form gets a language switcher; while writing another language, a field's placeholder is the default language's text.

| | Behaviour |
| --- | --- |
| Rules | `Required` asks for the default language only; the other rules apply to each |
| Lists, record pages, pickers, search | The user's content language, falling back to the default |
| Existing data | A value stored as plain text before counts as the default language, so making a field translatable needs no data migration |
| API and table edits | Plain text changes the default language and keeps the others |
| Export | The default language |
| Import | Plain text goes to the default language |

Keep them in a text column, `table.Text("name")`; saving and searching work in a JSON one too (`table.JSON`, `table.JSONB`). A search matches the text of each language, not the JSON around it. On PostgreSQL this search needs version 16 or later.

In your code, read one language with a fallback, never by parsing the JSON yourself:

```go
name := admin.Translation(product.Name, "tr", "en")
```

## The panel's own language

The panel's own interface language is separate from the content's. It speaks English (`en`), Arabic (`ar`), German (`de`), Spanish (`es`), French (`fr`), Brazilian Portuguese (`pt-BR`) and Turkish (`tr`). Users start in the app's own language, `APP_LOCALE` or the one your middleware chose for the request, and in English when the panel does not speak it. `Config.Locale` or `ADMIN_LOCALE` sets another: one of those, or `auto` for the first of the browser's languages the panel speaks (another region of a language counts, so `de-AT` gets German). Each user can pick their own under Language in the user menu; the browser remembers it.

Your own code runs in the user's language too: in a widget, an action or a rule, `lang.Get(r, "Order shipped")` gives the text from your `lang` files, and `lang.Locale(r)` is the language's code. An email or a job sent from the panel is in that language as well, which is the admin's and not always the customer's: give your user model a `PreferredLocale` method, or name the language with `mail.To(&user).Locale("tr")`.

### Your labels in the user's language

Write your labels in English, as anywhere in these docs, and translate them in your app's `lang` files. The label itself is the key, so nothing changes in your resources:

```json
{
    "Products": "Ürünler",
    "Price": "Fiyat",
    "In stock": "Stokta"
}
```

With that in `lang/tr.json`, a user who picked Turkish sees `column.Money("price").Label("Price")` as "Fiyat". It holds for everything you name: resources, menu groups, columns, fields with their help and placeholders, options, badges (`Map`), filters, tabs, actions and their questions, relations, pages, widgets, themes and roles. A label the panel made from a column's name is a key too: `contact_email` is "Contact email". A text without a translation stays as you wrote it.

A CSV or Excel export has its headers and badges in the user's language too, and the import reads such a file back: a header or an option may be in English or in the language of the user who uploads it.

What your records hold is not translated: a product's name, or a badge without a `Map`. For content in several languages, see [Translations](#translations).

You need not collect the labels yourself:

```sh
laravel admin:lang tr
```

adds every label of your panel to `lang/tr.json` with an empty translation for you to fill in, plugins and the texts only some users see included. An empty one shows as you wrote the label. Run it again after you add a field: it adds what is new and leaves your translations alone. In an app without a `lang` folder it makes one, and says how to register it in `bootstrap/app.go`. `laravel lang:publish tr` adds Laravel's own messages to the same file.

Dates, numbers and amounts follow the language too: an amount is typed as `12,50` in German.

In Arabic the panel reads right to left: the menu stands on the right and the arrows point the other way. A value keeps its own direction, so a phone number or a time range still reads left to right, and an email address is typed left to right. A custom component that places things with `left` and `right` should use `start` and `end` (`ms-2`, `ps-3`, `text-start`) to follow along.

English and Turkish are written by the panel's authors; the other languages are machine translations that native speakers have yet to review. A better word is a welcome pull request: each language is one file, `admin/ui/src/locales/<code>.ts`, and the build fails if it misses a text English has.
