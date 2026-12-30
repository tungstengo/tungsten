# Impersonation

The impersonation plugin adds "Sign in as" to your users, so support staff can see the app as a user who reports a problem, and go back to their own account in one click.

![An admin signed in as Eddie Editor: the panel shows the editor's menu, with the banner and Back to my account above it](https://tungstengo.com/static/img/plugin-impersonate-light.webp)

## Install

```shell
go get github.com/tungstengo/tungsten/plugins/impersonate
```

Build it once for your user model, add it to the panel, and give your users resource its row action:

```go
var Impersonate = impersonate.New[models.User]()

c.Plugins = []admin.Plugin{Impersonate}

func (Users) Actions() []action.Action { return []action.Action{Impersonate.Action()} }
```

No migration: the plugin keeps who started it in the session. If your panel has no [roles](roles.md), say [who may](#who-may) with `Allow`: until then nobody does.

## How it works

- **Sign in as** asks first, then signs you in as that user and sends the browser to `/`.
- While it lasts the panel shows a banner, "You are signed in as Ada.", with **Back to my account**. The banner shows also when the user you became may not use the panel: open `/admin` and it is there.
- The way back is `POST /impersonate/stop`, an app route, so it works for users the panel does not let in. It checks CSRF itself, as the panel does. It signs you back in and sends you to the panel.
- It ends by itself when your account is deleted, for good or into the trash of a resource with `SoftDeletes`, or its password changes, on the next request to any page: the browser is signed out, as your other sessions are. To end it also when you lose the right to impersonate, set `While`.
- **Sign out** ends it too, and your own session with it: there is no way back then but to sign in. The user stays signed in on their own devices.
- You cannot sign in as yourself, or as someone else while you already are someone else.
- Each start and return is logged at warning level with both users' IDs (`impersonation started by=1 as=7`), so the [log viewer](log-viewer.md) keeps them.
- With the [activity log](pages-and-settings.md#activity-log) on, what you change as someone else is logged under both names: `Ada Admin → Cem Customer`.
- If you showed a two-factor code to reach the panel, the impersonated session counts as having shown one, and so does your return. If you did not (you have no two-factor sign-in), a user who has one is asked for their own code before the panel opens as them; the page that asks has the banner, for when you have none to enter. Entered, it opens the panel and nothing more: the banner, both names in the log and your way back stay. This is the panel's two-factor, `Config.TwoFactor`; for a user who has only Laravel's own, no code is asked.

Your own layout can offer the way back too, with a template function `impersonating` that calls `impersonate.Active(r)`:

```html
{{if impersonating}}
<form method="post" action="/impersonate/stop">{{csrfField}}<button>Back to my account</button></form>
{{end}}
```

## Options

| Option | Default | |
| --- | --- | --- |
| `Allow(func(r *web.Request, target *U) error)` | the super role | Who may sign in as whom; it sees the target |
| `While(func(r *web.Request, by *U) error)` | none | Whether one under way may go on; it sees who started it |
| `Then(path)` | `"/"` | Where the impersonated user lands; `"/admin"` for users who may use the panel |
| `Label(func(*U) string)` | the user's `Name`, else `Email` | How the banner and the activity log name the admin behind the visit, and the banner the user; who made a change is named by the panel's `Config.User`, as everywhere |

## Who may

With [roles](roles.md) on, only the super role may start one. Without roles the panel cannot tell its users apart, so nobody may until `Allow` says who. It sees both users, so it can also keep admins from being impersonated:

```go
impersonate.New[models.User]().Allow(func(r *web.Request, target *models.User) error {
    return auth.Allow(models.CurrentUser(r).IsAdmin && !target.IsAdmin)
})
```

Losing your rights does not end an impersonation that is under way, unless `While` says so. It is asked on every request while one lasts, with the user who started it:

```go
Impersonate.While(func(_ *web.Request, by *models.User) error {
    return auth.Allow(by.IsAdmin)
})
```

The plugin looks your account up in the table itself. If your app has a `Users` type of its own that leaves some accounts out, suspended ones for example, say the same in `While`.

While you are someone else, the app treats you as that user everywhere, the panel's rules included: you see their menu, and what they cannot do, you cannot either until you go back.

## Sign-in listeners

Starting and ending an impersonation dispatches Laravel for Go's `auth.LoggedIn` and `auth.UserAuthenticated` events, as a sign-in does. A listener that mails "new sign-in to your account" or keeps a last-login time should leave them out:

```go
laravel.Listen(func(ctx context.Context, e auth.LoggedIn[models.User]) error {
    if impersonate.Switching(ctx) {
        return nil
    }
    // A person signed in.
    return nil
})
```

This works in listeners that run in the request, not in queued ones.

[Versions](versions.md#compatibility) lists the plugin's current release and the panel release it needs.
