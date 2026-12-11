# Branding

The panel carries your app's name, logo and colour without a build step.

```go
admin.New(func(c *admin.Config) {
    c.Brand = "Acme"                     // ADMIN_BRAND
    c.Logo = "/brand/logo.svg"           // ADMIN_LOGO: a path in public/ or an https URL
    c.LogoDark = "/brand/logo-dark.svg"  // optional, for the dark mode
    c.Color = "#0e7c66"                  // ADMIN_COLOR: the accent
    c.Favicon = "/brand/icon.png"
})
```

| Setting | What it changes |
| --- | --- |
| `Brand` | The name in the header, on the sign-in page and in the browser tab |
| `Logo`, `LogoDark` | The mark beside the name; without one, a tile with the brand's first letter |
| `Color` | The accent of the Classic theme: links, switches, focus rings, the primary button |
| `Favicon` | The tab icon |
| `Locale` | The interface language for users who have not picked one: `en`, `tr` or `auto` |

The colour is written into the page itself, so there is no flash of the default blue, and dark mode uses a lighter mix of it. Pick a colour dark enough to read as text on white. A colour that is not `#rrggbb`, or a logo that is neither a path nor an http(s) URL, stops the app at startup rather than breaking the page.

`Color` changes the Classic theme only: the other [themes](../themes/) keep the palettes they were drawn with.

## Assets from elsewhere

The panel's page sends a strict Content-Security-Policy. A logo from your own `public/` folder needs nothing; one on a CDN, or scripts of your own from one, need the policy to allow that host:

```go
c.CSP = "default-src 'self'; img-src 'self' data: https://cdn.example.com; script-src 'self' 'nonce-{nonce}'; style-src 'self' 'nonce-{nonce}'"
```

`{nonce}` stands for the request's nonce, which the panel's own script and style tags carry. Leave `CSP` empty to keep the panel's policy.
