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

`window.Admin` also gives `React`, `h` (`React.createElement`) and `locale`.

## Safe fallbacks

- A field keeps its type's **server** rules whatever the component does: a `Number` field with `.Max(5)` refuses 6 even if a component sends it.
- A missing or failing component falls back to the built-in one, and the error goes to the browser console once.
- A widget's `data` is sent to the browser as is: return only what it shows.

Use the panel's CSS variables, such as `var(--color-ink)` and `var(--color-accent)`, for colours, so a component follows the user's theme and mode.
