# Events

Every change to a record, every [action](../actions/) and every save of the settings, the roles or an account dispatches `admin.RecordChanged`, through Laravel for Go's [events](https://laravel.com/go/docs/events). Your app or a plugin listens to it to notify someone, call a webhook, reindex search or clear a cache, without touching the panel's handlers.

The form of [a page of your own](../pages-and-settings/) dispatches nothing, as the panel cannot tell what its handler changed: dispatch an event of your own there. Nor do the views and dashboards that users save for themselves.

## Listening

Register a listener in `listeners.All`, as for any event:

```go
// listeners/panel_changes.go
func PanelChange(ctx context.Context, e admin.RecordChanged) error {
    log.Printf("%s %s #%s (%s) by user %s", e.Action, e.Resource, e.RecordID, e.Title, e.UserID)
    return nil
}

// listeners/listeners.go
var All = []laravel.Listener{
    laravel.Listen(PanelChange),
}
```

A [plugin](../plugins/) registers its listeners through the app it is given: `r.App().Listeners(laravel.Listen(p.changed))` in its `Register` method.

The event arrives after the write is saved: when the write runs in a transaction, once it commits. A listener that fails, or panics, does not fail the write the user asked for; the panel logs what went wrong.

Listeners run one after another, in the order they are registered, and the first that returns an error, or panics, ends the round: those after it do not hear of the change. One that fails now and then, such as a webhook, should log its error and return `nil`, so that it silences no other. Work that takes time, such as a call to another service, belongs in a [queued listener](https://laravel.com/go/docs/events#queued-listeners) (`laravel.ListenQueued`), so the user does not wait for it.

## What the event holds

| Field | |
| --- | --- |
| `Resource` | The resource's slug, such as `companies`; for the panel's own pages `admin.ResourceSettings` (`@settings`), `admin.ResourceAccount` (`@account`, a user's change to their own account, a new password through a reset link included) and `admin.ResourceRoles` (`@roles`) |
| `RecordID` | The record's id; empty for a header action, which is about the resource as a whole, and for the settings, the roles and an account |
| `Title` | The record's name as the panel shows it, such as `Harbour Market`; empty when it has none |
| `Action` | `created`, `updated`, `deleted`, `restored`, `force_deleted`, `imported`, or the name of one of your actions. For the panel's own pages: `settings`, `roles`, and for an account `profile`, `password_reset`, `two_factor_on`, `two_factor_off` and `recovery_codes` |
| `UserID` | The signed-in user's id; for `password_reset`, the account's |
| `Changes` | For `updated`: each changed field, by name, with its old and new value (`e.Changes["price"].From`, `.To`), both of the model field's type. Links, shared tags and files are there by their names, as text: `Wi-Fi, Parking` |
| `Values` | For `created` and `imported`: the record's fields, by name, each of the model field's type: a `BelongsTo` is the id, an `int64` where the model has one. For an action with a form: its form's values, a `BelongsTo` by the id too. For the settings page and a profile: `fields`, the names of what changed. For the roles: `roles`. Empty for a password reset and two-factor sign-in |

A password never reaches a listener: it shows as `••••••`, in `Changes` only that it changed. An update that changes nothing dispatches nothing.

For example, to post to a chat channel when a price changes:

```go
func PriceChanged(ctx context.Context, e admin.RecordChanged) error {
    c, ok := e.Changes["price"]
    if e.Resource != "products" || !ok {
        return nil
    }
    text := fmt.Sprintf("%s: price %v → %v", e.Title, c.From, c.To)
    return postToChannel(ctx, text) // your own function
}
```

## Model events

Laravel for Go also dispatches its own [model events](https://laravel.com/go/docs/models#events), `model.Created[T]`, `model.Updated[T]` and `model.Deleted[T]`, after each single-model write. The panel's writes go through the model, so a listener on them hears the panel too, with the model itself in `e.Model`. Which one to listen to:

| In the panel | `admin.RecordChanged` | Model event |
| --- | --- | --- |
| A new record, an imported row | `created`, `imported` | `model.Created` |
| An edit, an inline edit | `updated` | `model.Updated` |
| Delete, on a resource without a trash | `deleted` | `model.Deleted` |
| Move to the trash, restore | `deleted`, `restored` | `model.Updated` |
| Delete from the trash for good | `force_deleted` | `model.Deleted` |
| One of your actions | its name | whatever its handler writes |
| A profile, a new password | `profile`, `password_reset` | `model.Updated` of the user |
| Settings, roles, two-factor sign-in | `settings`, `roles`, `two_factor_on` and the like | none |

Moving a record to the trash and taking it back are updates of its `deleted_at`, so a `model.Updated` listener hears them as well: `e.Changed("deleted_at")` tells them from an edit. `model.Deleted` comes only when the record goes for good. Listen to the model events for what must happen however a record changes, in the panel or anywhere else in the app; listen to `admin.RecordChanged` for what is about the panel, such as who did it and which action they ran.

## The activity log

The [activity log](../pages-and-settings/) (`Config.ActivityLog`) keeps the same writes in the database for people to read. Events are dispatched whether the log is on or off.
