# Sign-in and access

The panel has its own sign-in page at `/admin/login`, which checks your app's users with your app's session guard. Who may then use the panel is decided by one function you write.

## CanAccess

`admin.Config.CanAccess` runs before every panel request. Return `nil` to let the user in, or an error to refuse:

```go
c.CanAccess = func(r *web.Request) error {
    u := auth.User[models.User](r)
    return auth.Allow(u != nil && u.IsAdmin)
}
```

Without `CanAccess` the panel is locked for everyone. A guest who is refused is sent to the sign-in page; a signed-in user who is refused gets a 403.

The installer writes a rule that lets in signed-in users whose email is listed in `ADMIN_EMAILS`:

```go
emails := c.AdminEmails // ADMIN_EMAILS, comma-separated
c.CanAccess = func(r *web.Request) error {
    u := auth.User[models.User](r)
    return auth.Allow(u != nil && slices.ContainsFunc(emails, func(e string) bool {
        return strings.EqualFold(strings.TrimSpace(e), u.Email)
    }))
}
```

It is a safe start, not a permission system: once your users have roles, check the role instead.

## The user in the header

`Config.User` tells the panel who is signed in, for the header and the account menu:

```go
c.User = func(r *web.Request) admin.UserInfo {
    u := auth.User[models.User](r)
    if u == nil {
        return admin.UserInfo{}
    }
    return admin.UserInfo{Name: u.Name, Email: u.Email}
}
```

## What sign-in does for you

- **Rate limits.** Repeated failed attempts for one email from one address are slowed down, then refused for a while; the page says how long.
- **Remember me.** "Keep me signed in" uses your app's remember-me cookie.
- **Session fixation.** The session is renewed on sign-in and sign-out.
- **CSRF.** Every write needs the token the page carries.

The account features each need one line and a migration:

```go
c.Profile = admin.Profile[models.User]()             // own name, email and password
c.PasswordReset = admin.PasswordReset[models.User]() // email links; the model needs MailAddress()
c.TwoFactor = admin.TwoFactor[models.User]()         // authenticator codes and recovery codes
```

Run `go run . migrate` after switching any of them on.

## Narrower rules

`CanAccess` decides who enters the panel. Inside it, each resource decides what a user may see and do with its `Query` and `Can` methods, described on the [Resources](../resources/) page. A role matrix that admins edit in the panel (`Config.Roles`) and per-tenant workspaces (`Config.Tenancy`) sit on top of those.

## A public demo

For a demo that anyone may try, list the demo accounts on the sign-in page; each becomes a button that fills the form:

```go
c.DemoAccounts = []admin.DemoAccount{
    {Label: "Manager: every right", Email: "manager@example.com", Password: "password"},
    {Label: "Clerk: orders only", Email: "clerk@example.com", Password: "password"},
}
```

> Never set `DemoAccounts` in a real app: it prints the passwords on the page.
