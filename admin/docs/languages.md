# Languages

The panel speaks English, Arabic, German, Spanish, French, Brazilian Portuguese and Turkish. Your own labels join in: write them in English, translate them in one file, and each user sees the whole panel in the language they picked.

![A companies list in Turkish: the menu, tabs, filters, column headers and buttons are translated, the companies' names are as they were typed](https://tungstengo.com/static/img/languages-light.webp)

## The language a user sees

Each user picks a language under Language in the user menu, and the browser remembers it. Until then the panel is in your app's own language, `APP_LOCALE` or the one your middleware chose for the request, and in English when the panel does not speak it.

`ADMIN_LOCALE` or `Config.Locale` sets another start: `en`, `ar`, `de`, `es`, `fr`, `pt-BR`, `tr`, or `auto` for the first of the browser's languages the panel speaks. Another region of a language counts, in the setting and in the browser's list: `de-AT` gets German, and `pt_BR` is read as `pt-BR`.

Dates, numbers and amounts follow the language: an amount is typed as `12,50` in German. In Arabic the panel reads right to left: the menu stands on the right and the arrows point the other way. A phone number, a time range or an email address keeps its own direction, in a form too.

## Translate your labels

The label itself is the key, so nothing changes in your resources. Collect the labels first:

```sh
laravel admin:lang tr
```

This adds every label of your panel to `lang/tr.json` with an empty translation, the plugins' and the ones only some users see included. The first time it also makes `lang/lang.go`; register it in `bootstrap/app.go`:

```go
return laravel.Options{
    // ...
    Translations: lang.Files,
}
```

Then fill the file in:

```json
{
    "Company name": "Şirket adı",
    "Price": "Fiyat",
    "Published": "Yayında"
}
```

A user who picked Turkish now sees `column.Money("price").Label("Price")` as "Fiyat". A text without a translation shows as you wrote it, so you can go a few lines at a time. (Keep `APP_FALLBACK_LOCALE=en`: with another language there, its translation shows instead.)

Run the command again after you add a field: it adds what is new and leaves your translations alone. `laravel lang:publish tr` adds Laravel's own messages, such as the password reset email, to the same file. A Brazilian Portuguese file is `pt_BR.json`.

What it covers:

- resources, menu groups, columns, filters, tabs, relations and the options of a field
- fields, with their help and placeholders
- badges and tags with a `Map`
- actions and pages, their questions, buttons and forms, and a page's fixed `Markdown`
- widgets, settings, themes, roles and demo accounts
- a label the panel made itself: the column `contact_email` is "Contact email"

A text has one translation wherever it stands. If "Order" is a purchase in one place and a sequence in another, give one of them a label of its own.

Exports have their headers and badges in the user's language, and [the import](filters-and-tabs.md#csv-import) reads such a file back: a header or an option may be in English or in the language of the user who uploads it.

What your records hold is not translated: a product's name stays as it was typed. To keep content in several languages, see [Translations](tags-and-translations.md#translations).

## Text your code writes

A widget, an action, a rule or a page's function runs in the language of the user it answers. Use Laravel's `lang.Get`, and `lang.Choice` where a number decides the wording:

```go
import "go.laravel.com/lang"

func publish(r *web.Request, in action.Input) (action.Result, error) {
    n, err := model.Query[models.Company]().WhereIn("id", in.IDs).Update(r, db.Values{"published": true})
    return action.Result{Message: lang.Choice(r, n, "Published :count company.", "Published :count companies.")}, err
}
```

`admin:lang` cannot see these texts, as they are inside your functions: add them to the file yourself. For a plural the key is the plural text, with a form for each case the language has:

```json
{
    "Published :count companies.": {
        "one": ":count şirket yayınlandı.",
        "other": ":count şirket yayınlandı."
    }
}
```

- `Label(...)` takes the English text, never `lang.Get`: a resource's methods have no request.
- `action.Message` formats like `fmt.Sprintf`, so a `%` in a translation would break it. Put a translated text in `action.Result{Message: ...}` as above.
- A [custom component](custom-components.md) reads the user's language from `Admin.locale`, or gets its words from the server with its data. One that places things with `left` and `right` should use `start` and `end` (`ms-2`, `ps-3`, `text-start`), for Arabic.
- An email or a job sent from the panel is in the admin's language, which is not always the customer's. Give your user model a `PreferredLocale` method, or name the language with `mail.To(&user).Locale("tr")`.

## Good to know

- The panel's own sentences from the server, such as "Other records still use this one, so it cannot be deleted.", come translated. To word one your own way, add it to your `lang` file with the English sentence as the key: your line wins.
- What the queue, health and backup plugins report on their pages ("ready for a worker") is still in English in every language.
- With `APP_DEBUG=true` an edit of a `lang` file shows when you reload the page. In production the files are read once, when the app starts.
- English and Turkish are written by the panel's authors; the other languages are machine translations that native speakers have yet to review. Your app cannot add a language of its own yet. A new one, or a better word, is a welcome pull request: a language is two files, `admin/ui/src/locales/<code>.ts` for the interface and `admin/sentences/<code>.json` for what the server says (`pt.json` for Brazilian Portuguese), and a check fails if one misses a text English has.
