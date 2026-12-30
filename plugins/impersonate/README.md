# Impersonation for the Tungsten admin panel

An official [Tungsten](https://tungstengo.com) plugin: "Sign in as" on your users, to see the app as one of them when they report a problem, and one click back to your own account. Its page in the docs: [tungstengo.com/docs/impersonation](https://tungstengo.com/docs/impersonation/).

```sh
go get github.com/tungstengo/tungsten/plugins/impersonate
```

Build it once for your user model, add it to the panel, and give your users resource its row action:

```go
var Impersonate = impersonate.New[models.User]()

c.Plugins = []admin.Plugin{Impersonate}

func (Users) Actions() []action.Action { return []action.Action{Impersonate.Action()} }
```

- **Sign in as** asks first, then signs you in as that user and sends the browser to `/` (`Then("/admin")` for users who may use the panel).
- While it lasts the panel shows a banner, also when the user you became may not use the panel: open `/admin` and it is there, "You are signed in as Ada.", with **Back to my account**. The way back is `POST /impersonate/stop`, an app route that checks CSRF itself, so it works for users the panel does not let in. Your own layout can offer it too:

  ```html
  {{if impersonating}}
  <form method="post" action="/impersonate/stop">{{csrfField}}<button>Back to my account</button></form>
  {{end}}
  ```

  with `impersonating` a template function that calls `impersonate.Active(r)`.
- It ends by itself when your account is deleted, for good or into the trash of a resource with `SoftDeletes`, or its password changes, on the next request to any page: the browser is signed out, as your other sessions are. To end it also when you lose the right to impersonate, set `While`.
- **Sign out** ends it too, and your own session with it. The user stays signed in on their own devices.
- You cannot sign in as yourself, or as someone else while you already are someone else.
- Each start and return is logged at warning level with both users' IDs (`impersonation started by=1 as=7`), so the [log viewer](../logs) keeps them.
- If you showed a two-factor code to reach the panel, the impersonated session counts as having shown one, and so does your return. If you did not (you have no two-factor sign-in), a user who has one is asked for their own code before the panel opens as them; the page that asks has the banner, for when you have none to enter.

## Who may

With roles on, only the super role may start one. Without roles the panel cannot tell its users apart, so nobody may until `Allow` says who. It sees both users, so it can also keep admins from being impersonated:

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

The banner names a user by their `Name` or `Email` field; `Label(func(*models.User) string)` changes that.
