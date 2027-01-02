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
    return auth.Allow(u != nil && slices.Contains(emails, u.Email))
}
```

Write each address exactly as its account has it, capital and small letters included. It is a safe start, not a permission system: once your users have roles, check the role instead ([Roles](roles.md#the-first-admin) has a rule for both).

If anyone can sign up in your app:

- **List an address only once it has its account.** Whoever signs up with a listed address is let in, and an app that does not verify emails cannot tell that it is theirs. `admin:make-user` makes the account first, then lists it. For an address that has an account already it says so and lists it as it is, with the password it has: look whose account that is before you answer.
- **Do not compare emails with `strings.EqualFold`.** It takes some letters outside ASCII for plain ones, so two different addresses can pass for one. The rule the installer wrote before alpha.42 did; [replace it](upgrading.md#your-app-s-own-access-rule).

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

- **Rate limits.** After five failed tries for one email from one address, more are refused for a while; the page says how long.
- **Remember me.** "Keep me signed in" uses your app's remember-me cookie (see [How long a session lasts](#how-long-a-session-lasts)).
- **Session fixation.** The session is renewed on sign-in and sign-out.
- **CSRF.** Every write needs the token the page carries, or a browser that says the request comes from your own site (`Sec-Fetch-Site: same-origin`); one from another site is refused.

The account features each need one line, and two-factor sign-in a migration:

```go
c.Profile = admin.Profile[models.User]()             // own name, email and password
c.PasswordReset = admin.PasswordReset[models.User]() // email links; the model needs MailAddress()
c.TwoFactor = admin.TwoFactor[models.User]()         // authenticator codes and recovery codes
```

Run `go run . migrate` after switching any of them on. The email with the link goes through the queue, so `queue:work` must be running; without it nobody gets the link, and the page says nothing of it.

## How long a session lasts

The panel signs users in with your app's own sessions, so the app's session settings decide how long someone stays signed in:

| Setting | What it does | Default |
|---|---|---|
| `SESSION_LIFETIME` | Minutes without a request before the session ends | `120` |
| `SESSION_EXPIRE_ON_CLOSE` | End the session when the browser closes | `false` |
| `SESSION_DRIVER` | Where sessions are kept: use `database` or `redis` in production, so signing out ends a session on the server too, not only in the browser | |

- **Keep me signed in.** Ticking it gives the browser Laravel for Go's remember-me cookie, which lasts 400 days: when the session ends, the next visit signs the user in again. Leave it unticked on a shared computer.
- **Two-factor sign-in.** A user with codes on shows a code again whenever a new session starts, one restored from the remember-me cookie included. That is the panel's own, `Config.TwoFactor`; Laravel for Go's asks only when the user signs in. Code of yours that switches a session to another user on another proof, as the impersonation plugin does, calls `admin.PassedTwoFactor(r)` after the switch: if a code was shown in that session, it counts for the new user too. Never call it after a password alone.
- **A new password.** Changing the password on the profile page keeps that browser signed in and signs the user out everywhere else, remember-me cookies included.
- **Signing out** ends the session in that browser, and the user's remember-me cookies in all of them, as Laravel does. Where someone else is signed in as them, with the [impersonation](impersonation.md) plugin, it ends that browser's session and nothing of the user's own.

### An idle timeout for the panel

An app whose customers stay signed in for days may want its panel to sign out sooner. `Config.IdleTimeout`, or `ADMIN_IDLE_MINUTES` in `.env`, signs a user out after that long without using the panel:

```go
c.IdleTimeout = 15 * time.Minute
```

- **What counts as use.** A click, a key or a request the user makes. The requests the panel sends by itself, such as the bell's poll, do not, so a tab left open still times out. While someone types a long form without saving, the page tells the server that they are at work.
- **When it runs out,** the page reloads to the sign-in page, which says why and brings the user back to where they were after they sign in. A page with unsaved changes stays as it is; its save then asks to sign in again.
- **The whole browser is signed out.** The panel and your app share one session, so the user is signed out of the app in that browser too; their other devices stay signed in. Using your app does not count as using the panel: someone who worked there for longer than the timeout and then opens the panel is signed out of both.
- **No "Keep me signed in".** The sign-in page hides it and the panel gives no remember-me cookie, and a remember-me cookie from your app's own sign-in does not open the panel, also after it signed the user in on another page of your app: it would bring back whoever just timed out. A two-factor code does not make up for it: the password is asked for first.
- **Two-factor sign-in and impersonation** start over: signing in again asks for the code again, and an impersonation ends with the session.

Without it, `SESSION_LIFETIME` decides for the whole app.

### Users in the trash

If your users are a resource of the panel with [`SoftDeletes`](resources.md), a user in the trash is out of the panel at once, whatever `CanAccess` says: they cannot sign in to it, their open sessions stop working in it, and so do their keys for [AI assistants](mcp.md). One in which they [signed in as someone else](impersonation.md) ends too, on every page of the app. Restoring them lets them back in. Your app's own pages do not follow: Laravel for Go signs in every user it finds in the table.

## Narrower rules

`CanAccess` decides who enters the panel. Inside it, each resource decides what a user may see and do with its `Query` and `Can` methods, described on the [Resources](resources.md) page. A role matrix that admins edit in the panel (`Config.Roles`) and per-tenant workspaces (`Config.Tenancy`) sit on top of those.

## A public demo

For a demo that anyone may try, list the demo accounts on the sign-in page; each becomes a button that fills the form:

```go
c.DemoAccounts = []admin.DemoAccount{
    {Label: "Manager: every right", Email: "manager@example.com", Password: "password"},
    {Label: "Clerk: orders only", Email: "clerk@example.com", Password: "password"},
}
```

> Never set `DemoAccounts` in a real app: it prints the passwords on the page.

The panel's version shows under the accounts and at the end of the user menu, with a link to the [changelog](https://tungstengo.com/changelog/), so visitors know which release they are looking at. A panel without `DemoAccounts` never tells its version. It comes from your app's `go.mod`; an app that builds the panel from a folder (`replace` or `go.work`) shows none.

Everyone who tries the demo shares these accounts, so the panel keeps each one as the sign-in page shows it. Signed in as a demo account, a visitor may try everything else (records, roles, settings, plugins), but the panel refuses to change the account itself: its profile (name, email, password), its two-factor sign-in, and reset links, which are never sent for a demo account's email. A resource of your users is no way around it: there too, a demo account's own row cannot be changed or deleted. Nor is an account of the visitor's own making: a user they add or change through the panel counts as a demo account too, until the app restarts. An [action](actions.md) of your own that changes a user is yours to guard: refuse in it when `admin.IsDemoAccount(r)` says so. The backups plugin lists backups without letting a demo account download them, as a backup holds every visitor's data.

The panel knows a demo account by the email it was signed in with on the panel's sign-in page, and for a sign-in elsewhere (your app's own login page) by the email `Config.User` reports, so set `Config.User` when the app has a sign-in page of its own. A plugin asks with `admin.IsDemoAccount(r)` before doing what a shared account should not; it answers true for those accounts as well.

Data visitors change stays until you reset it: the hosted demos start from a freshly seeded database every hour (`demo-app/demo.sh`).
