# Actions

Actions are the things a user does to records beyond editing them: publish a batch, send an invoice, recalculate totals. Every action has one handler type, whether it runs on selected rows, on one row or on none.

```go
func (Companies) Actions() []action.Action {
    return []action.Action{
        action.Bulk("publish", "Publish").AlsoRow().Handle(publish),
        action.Row("archive", "Archive").Confirm("Archive this company?").Destructive().Handle(archive),
        action.Header("recount", "Recount categories").Handle(recount),
    }
}

func publish(r *web.Request, in action.Input) (action.Result, error) {
    n, err := model.Query[models.Company]().WhereIn("id", in.IDs).Update(r, db.Values{"published": true})
    return action.Message("%d published", n), err
}
```

## Kinds

| Constructor | Where it appears | `in.IDs` |
| --- | --- | --- |
| `action.Bulk(name, label)` | The bar that opens when rows are selected | the selected records' ids |
| `action.Row(name, label)` | Each row's menu and the record page | the one record's id |
| `action.Header(name, label)` | A button above the list | nil |

`.AlsoRow()` puts a bulk action in each row's menu too. Bulk delete is built in and needs no declaration.

## Options

| Option | What it does |
| --- | --- |
| `.Handle(fn)` | The handler. An action without one stops the app at startup. |
| `.Confirm("Question?")` | Asks before running; without text, a general question |
| `.Destructive()` | Shows the action in red and its confirmation as a warning |
| `.Form(fields...)` | Asks for input first; see below |
| `.InTrash()` | Offers the action in the trash instead of the list |

## Asking for input

An action can show a small form before it runs. Its fields are checked with their rules, exactly as in a resource's form, before the handler sees them:

```go
action.Bulk("move", "Move to category").
    Form(field.BelongsTo("category_id", "categories").Required()).
    Handle(func(r *web.Request, in action.Input) (action.Result, error) {
        cat := in.Values.Float("category_id")
        n, err := model.Query[models.Company]().WhereIn("id", in.IDs).Update(r, db.Values{"category_id": int64(cat)})
        return action.Message("%d moved", n), err
    })
```

`in.Values` reads them with `.String(name)`, `.Float(name)` and `.Bool(name)`. File and Media fields belong in a resource's form: an action that asks for one stops the app at startup.

## Results

A handler returns an `action.Result`. `action.Message("%d published", n)` shows a notice and reloads the list. An error stops there: an `auth.Deny` shows its message to the user; any other error is logged and the user sees a general failure.

## Who may run it

Running a bulk or row action asks the resource's `Can` for `OpAction` with each selected record; a header action asks once, with no record. `admin.ActionName(r)` names the action being asked about:

```go
case admin.OpAction:
    if admin.ActionName(r) == "archive" {
        return auth.Allow(u.IsAdmin)
    }
    return nil
```

Each id must also be within the resource's `Query`, so an id the user may not see is refused before the handler runs, and an action's form is checked after that. Your handler works on ids that are already allowed. With `Config.ActivityLog` on, every record an action ran on gets an entry under the action's name, with the form's values.

## Reacting to changes

Every write made in the panel dispatches `admin.RecordChanged` after its transaction commits: `Action` is `created`, `updated`, `deleted`, `restored`, `force_deleted`, `imported` or an action's name. Listen to it to reindex search, clear a cache or notify someone:

```go
laravel.Listen(func(ctx context.Context, e admin.RecordChanged) error {
    log.Printf("%s %s #%v by %s", e.Action, e.Resource, e.RecordID, e.UserID)
    return nil
})
```
