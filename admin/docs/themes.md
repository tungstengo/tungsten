# Themes

Each user picks a theme, light, dark or system mode and a density on the Appearance page, in the user menu. The change applies at once, with no reload, and is kept in their browser.

![The Appearance page with the Classic, Slate and Contrast themes](https://tungstengo.com/static/img/themes/appearance.webp)

The panel ships three themes:

| Theme | Look |
| --- | --- |
| `classic` | The panel's own: warm paper greys and a clear blue, or your brand colour |
| `slate` | Cool greys, indigo and crisp hairlines instead of shadows |
| `contrast` | Strong contrast, visible lines and thick focus rings, for glare and for low vision |

```go
c.Theme = "slate"      // ADMIN_THEME: where users start
c.Density = "compact"  // ADMIN_DENSITY: or "comfortable"
```

Compact tightens rows, controls and cards for people who work through long lists all day.

![An orders list in the Classic theme, light](https://tungstengo.com/static/img/themes/classic-light.webp)

![The same list in the Classic theme, dark](https://tungstengo.com/static/img/themes/classic-dark.webp)

![The same list in the Slate theme](https://tungstengo.com/static/img/themes/slate-light.webp)

![The same list in the Contrast theme](https://tungstengo.com/static/img/themes/contrast-light.webp)

## Your own theme

A theme is one CSS file that sets the panel's tokens under its name, light and dark at once with `light-dark()`:

```css
[data-theme='forest'] {
    --color-canvas: light-dark(#f4f6f1, #0f1410);
    --color-surface: light-dark(#ffffff, #161d17);
    --color-ink: light-dark(#18201a, #e7eee8);
    --color-accent: light-dark(#2f6b3a, #8fd19c);
    --radius-md: 0.5rem;
    --font-heading: 'Fraunces', Georgia, serif;
}
[data-theme='forest'] .adm-sidebar { color-scheme: dark; background: #1f3a26; }
```

Serve it from your app and register it:

```go
c.Themes = []admin.Theme{
    {Name: "forest", Label: "Forest", Description: "Deep greens, serif headings", Stylesheet: "/css/forest.css"},
}
```

It appears on the Appearance page with a live preview. A theme name that is not lowercase letters, digits and dashes, or a stylesheet that is not a path of your own app, stops the app at startup.

### Tokens

| Group | Tokens |
| --- | --- |
| Surfaces | `--color-canvas`, `--color-surface`, `--color-surface-sunken`, `--color-sidebar` |
| Lines | `--color-line`, `--color-line-strong` |
| Text | `--color-ink`, `--color-ink-muted`, `--color-ink-faint` |
| Accent and states | `--color-accent`, `--color-accent-soft`, `--color-positive(-soft)`, `--color-warning(-soft)`, `--color-danger(-soft)` |
| On an ink fill (the selection bar, notices) | `--color-positive-on-ink`, `--color-danger-on-ink` |
| Shape | `--radius-md`, `--radius-lg`, `--radius-xl`, `--shadow-card`, `--shadow-lift`, `--shadow-pop` |
| Type | `--font-sans`, `--font-heading`, `--font-mono` |

### Hooks

A theme gets one signature touch through the hooks `.adm-sidebar`, `.adm-main`, `.adm-card`, `.adm-table` and `.adm-input`. Redefining a token inside a hook recolours everything in it, its text and its shadow included, and `color-scheme: dark` on a hook turns every token in it to its dark value, the panel's own too: that is how a light theme gets a dark menu.

> Themes change colour, corners, shadows and type. They never change layout, navigation or controls, so a user who switches themes finds everything where it was.

## Meaningful badge colours

Status badges read best when their colour means something:

```go
column.Badge("status").Tones(map[any]string{
    "paid": "positive", "pending": "warning", "refunded": "danger", "draft": "neutral",
})
```

The tones are `neutral`, `accent`, `positive`, `warning` and `danger`, and every theme draws them, light and dark.

## Themes from a plugin

A plugin can bring themes with its own files; see [Plugins](plugins.md).
