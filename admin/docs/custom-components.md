# Custom components

When a built-in input, cell or widget is not enough, draw it with a React component of your own. No build step: a plain JavaScript file using the panel's own React.

## Load your script

```go
c.Scripts = []string{"/js/admin.js"} // served from your app's public/ folder
```

Scripts load after the panel, with the page's nonce, so the Content-Security-Policy stays strict. They run with the signed-in user's rights: load only your own code.

## Register a component

```js
// public/js/admin.js
const { h, register } = window.Admin;

function Stars({ id, value, onChange, invalid }) {
    const n = Number(value) || 0;
    return h('div', { id, role: 'radiogroup', 'aria-invalid': invalid || undefined },
        [1, 2, 3, 4, 5].map((i) =>
            h('button', { key: i, type: 'button', role: 'radio', 'aria-checked': i === n, onClick: () => onChange(i) },
                i <= n ? '★' : '☆')));
}

register('field', 'stars', Stars);
```

Then name it on a field, column or widget:

```go
field.Number("rating").Min(1).Max(5).Component("stars")
column.Number("rating").Component("stars")
widget.Custom("Map", "city-map", cityCounts)
```

## What each kind receives

| Kind | Props |
| --- | --- |
| `field` | `field` (its spec and rules), `id`, `value`, `onChange(value)`, `onBlur`, `invalid`, `describedBy` |
| `column` | `column` (its spec), `value`, `full` (true on the record page) |
| `widget` | `data` (what your Go function returned), `widget` |

Of the `field`, `column` and `widget` objects, these keys are kept from one release to the next; build on them:

| Object | Stable keys |
| --- | --- |
| `field` | `type`, `name`, `label`, `help`, `placeholder`, `options` (each `{value, label}`), `default`, `read_only`, `currency` (a Money field's code), `component`, and `rules`: `required`, `min`, `max`, `email`, `regex` |
| `column` | `type`, `name`, `label`, `map` (a Badge's labels), `currency`, `component` |
| `widget` | `type`, `label`, `description`, `currency`, `half`, `component` |

Anything else in them is the panel's own way of drawing its built-in parts, and may change in any release without notice.

`window.Admin` also gives `React`, `h` (`React.createElement`) and `locale` (the user's panel language: `en`, `ar`, `de`, `es`, `fr`, `pt-BR` or `tr`; `document.documentElement.dir` is `rtl` for Arabic), and, from `version` 2:

| | |
| --- | --- |
| `path` | The panel's path, such as `/admin` |
| `request(method, url, body?)` | A JSON request to the app, with the session's CSRF token on a write; it resolves to the answer and rejects with the panel's message (an expired session says so) |
| `navigate(url)` | Moves to a page of the panel without reloading it, as its own links do |
| `notify(message)` | Shows the panel's notice at the bottom of the screen |

A plugin's script checks `window.Admin.version >= 2` before using them, so that it can say what it needs on an older panel.

## Safe fallbacks

- A field keeps its type's **server** rules whatever the component does: a `Number` field with `.Max(5)` refuses 6 even if a component sends it.
- A failing field or column falls back to the built-in one, and so does one whose name nothing is registered under, a slip in it for example. A widget has no built-in one and says that it could not be loaded. The browser console names each such component once, however many rows of a list draw it.
- A widget's `data` is sent to the browser as is: return only what it shows.

Use the panel's CSS variables, such as `var(--color-ink)` and `var(--color-accent)`, for colours, so a component follows the user's theme and mode.
