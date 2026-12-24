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
| `Color` | The accent of the Classic theme: links, switches, focus rings. The main buttons are near black in every brand; a [theme](../themes/) can change them |
| `Favicon` | The tab icon. Without one the panel draws the first letter of `Brand` on your `Color` |
| `Locale` | The interface language for users who have not picked one: `en`, `ar`, `de`, `es`, `fr`, `pt-BR`, `tr` or `auto` ([Languages](../languages/)) |

The colour is written into the page itself, so there is no flash of the default blue, and dark mode uses a lighter mix of it. Pick a colour dark enough to read as text on white. A colour that is not `#rrggbb`, or a logo that is neither a path nor an http(s) URL, stops the app at startup rather than breaking the page.

`Color` changes the Classic theme only: the other [themes](../themes/) keep the palettes they were drawn with.

## Assets from elsewhere

The panel's page sends a strict Content-Security-Policy. Images may come from your own site or any https address, so a logo or uploads on a CDN need nothing. To allow only the image hosts you use, list them:

```go
c.ImageSources = []string{"https://cdn.example.com", "https://my-bucket.s3.amazonaws.com"}
```

`ADMIN_IMAGE_SOURCES` (comma-separated) sets it too. Images anywhere else, such as one pasted into rich text from another site, then do not load. Scripts of your own on a CDN go in `Config.Scripts`, which allows each by its exact address. For anything else, replace the whole policy:

```go
c.CSP = "default-src 'self'; img-src 'self' data: https://cdn.example.com; script-src 'self' 'nonce-{nonce}'; style-src 'self' 'nonce-{nonce}'"
```

`{nonce}` stands for the request's nonce, which the panel's own script and style tags carry. Leave `CSP` empty to keep the panel's policy.
