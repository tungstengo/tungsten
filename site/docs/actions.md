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
| `action.Row(name, label)` | Each row's menu and the record page | the one record's id; a request that names more is refused |
| `action.Header(name, label)` | A button above the list | nil |

`.AlsoRow()` puts a bulk action in each row's menu too. If the two should do different things, a `Row` and a `Bulk` action may share a name: several records go to the bulk one, a single record to the one you list first. Bulk delete is built in and needs no declaration.

## Options

| Option | What it does |
| --- | --- |
| `.Handle(fn)` | The handler. An action without one stops the app at startup. |
| `.Confirm("Question?")` | Asks before running; without text, a general question. With a `Form` the question stands in it, above the button |
| `.Destructive()` | Shows the action in red and asks before running, as a warning, with or without `.Confirm` |
| `.Icon("tag")` | One of the panel's [icons](../resources/#icons) beside the action in the row menu; without one, a plain mark, or the bin on a `Destructive` one |
| `.Form(fields...)` | Asks for input first; see below |
| `.FromRecord()` | Opens the form on one record with its values; see [Starting from the record](#starting-from-the-record) |
| `.When("status", "draft")` | Offers the action only on records whose column holds one of the values; see [Only where it applies](#only-where-it-applies) |
| `.WhenNot("closed_at", "")` | The other way around: only on records whose column holds none of the values |
| `.InTrash()` | Offers the action in the trash instead of the list, and runs it on trashed records alone. The resource needs `SoftDeletes` |

## Only where it applies

`When` offers an action on a record only while one of its columns holds one of the values: "Check in" for a stay still to come, "Publish" for a draft.

```go
action.Row("check_in", "Check in").When("status", "confirmed").Handle(checkIn)
action.Bulk("publish", "Publish").AlsoRow().When("published", false).Handle(publish)
```

`WhenNot` is the other way around, and `""` stands for an empty column, NULL included. So an action can go by whether there is a value at all:

```go
action.Row("close", "Close").When("closed_at", "").Handle(closeIt)
action.Row("reopen", "Reopen").WhenNot("closed_at", "").Handle(reopen)
```

A row's menu and the record's page leave the action out where it does not hold. The server checks the same and refuses it there, whatever the browser sends; for a bulk action, one selected record it does not hold for refuses the whole run, and nothing changes. Call `When` again to add a condition that must hold too. The column need not be in the table: the panel reads it itself and sends the browser only which actions apply, never the column. A `When` on a column the model lacks, or on a header action, stops the app at startup.

The check runs before your handler, so two requests at the same moment can both pass it. Where running twice does harm, such as paying money back, let the database decide: write the change with the condition in it, and stop when no row changed.

```go
n, err := model.Query[models.Order]().WhereEq("id", in.IDs[0]).WhereEq("status", "paid").
    Update(r, db.Values{"status": "refunded"})
if err != nil {
    return action.Result{}, err
}
if n == 0 {
    return action.Message("This order was refunded already"), nil
}
// Only now pay the money back.
```

`When` decides what is offered. A rule that needs more than a column's value, such as "only the manager, and only before noon", belongs in [`Can`](#who-may-run-it).

## Asking for input

An action can show a small form before it runs. Its fields are checked with their rules, exactly as in a resource's form, before the handler sees them:

```go
action.Bulk("move", "Move to category").
    Form(field.BelongsTo("category_id", "categories").Required()).
    Handle(func(r *web.Request, in action.Input) (action.Result, error) {
        id, err := strconv.ParseInt(in.Values.String("category_id"), 10, 64)
        if err != nil {
            return action.Result{}, err
        }
        n, err := model.Query[models.Company]().WhereIn("id", in.IDs).Update(r, db.Values{"category_id": id})
        return action.Message("%d moved", n), err
    })
```

`in.Values` holds them by name. A field left empty is there as `nil`, a Toggle as `false`; the readers below take care of it:

| Field | Read it with |
| --- | --- |
| Text, Textarea, Email, Select, Radio, Time, Color | `.String(name)` |
| BelongsTo | `.String(name)`: the picked record's id as text |
| Number | `n, ok := in.Values.Float(name)` |
| Toggle | `.Bool(name)` |
| Date, DateTime | `t, ok := in.Values.Time(name)`; a Date is midnight UTC of its day, so `date.Of(t)` is the day; a DateTime is the moment the user picked on their own clock, in UTC |
| Money | `n, ok := in.Values[name].(int64)`: minor units, such as cents; `ok` is false when it was left empty |
| Repeater | `.String(name)`: JSON text, a list of objects by field name, `[{"code":"A1","count":2}]`; empty for no items |

File and Media fields belong in a resource's form: an action that asks for one stops the app at startup.

### Asking for the password again

An action that someone at a screen left open must not run, such as making an API key or paying money out, can ask for the user's own password first:

```go
action.Header("new_key", "New key").Form(
    field.Text("name").Required(),
    field.CurrentPassword("password").Label("Your password"),
).Handle(newKey)
```

The panel checks it before the handler runs and takes five wrong ones a minute at most. The password is not in `in.Values`, nor in the activity log. It works in a page's form too; in a resource's form it stops the app at startup. If some users sign in through another service and have no password, leave the field out for them with `VisibleTo`.

### Starting from the record

`FromRecord()` opens the form, run on one record, with that record's values: a field named like a column of the model starts with the column's value. Mark a field `ReadOnly()` to show the record beside what the form asks; the handler never receives what it shows, whatever the browser sends, only the field's `Default` if it has one.

```go
action.Row("answer", "Answer").FromRecord().Form(
    field.Textarea("text").Label("Review").ReadOnly(),
    field.Textarea("reply").Label("Your answer"),
).Handle(answer)
```

The values come only to a user who may run the action on that record and may view it, inside the resource's `Query` and tenant. A bulk action with `AlsoRow()` opens with them from a row's menu, or with one record selected; with several selected it opens with the fields' defaults. A field that is not a column of the model, such as `reply` on a model without one, starts empty, and so does one whose column is [hidden from the user](../resources/#hiding-a-column-or-field-from-some-users).

### A link that opens the form

A header action's form opens from a link to the list, with values already in it: `action` names it, and `action.<field>` fills a field.

```
/admin/r/reservations?action=book&action.arrival=2027-07-20&action.room_type_id=4
```

Use it from a page of your own, a notification or an email. The link only opens the form: the user still presses its button, and the fields' rules, `Can` and your handler decide as always. An action without a form does nothing from a link, and a password field is never filled from one.

## Results

A handler returns an `action.Result`. `action.Message("%d published", n)` shows a notice and reloads the list. `action.Redirect("/orders/7")` sends the browser to a path on this site instead, as a full page load; a redirect to another site is dropped. Page forms return the same results. An error stops there: an `auth.Deny` or an `action.Invalid` shows its message to the user, a value the database refuses because another record has it or it is too large says so, and any other error is logged and the user sees a general failure.

A handler that makes something secret, such as an API key or a first password, gives it to the user once with `Reveal`:

```go
return action.Result{Message: "The key for " + shop.Name, Reveal: key, Note: "Enter it on the till's Settings page."}, nil
```

A dialog shows the value under your message, with a button that copies it, until the user closes it; `Note` is a line below it, such as where the value goes. The panel keeps it nowhere, the activity log included, so store only a hash of a key yourself.

Some things only the handler can tell: a room is taken, a code is used up. Refuse such a value with `action.Invalid`, and the form stays open with your words under that field:

```go
if free == 0 {
    return action.Result{}, action.Invalid("arrival", "No room is free on these nights.")
}
```

Any other error keeps the form open too, with its message at the top and everything that was typed still there.

The form of a record takes `action.Invalid` too: see [a rule of your own](../forms/#a-rule-of-your-own).

## Who may run it

Running a bulk or row action asks the resource's `Can` for `OpAction` with each selected record; a header action asks once, with no record. `admin.ActionName(r)` names the action being asked about:

```go
case admin.OpAction:
    if admin.ActionName(r) == "archive" {
        return auth.Allow(u.IsAdmin)
    }
    return nil
```

When the answer hangs on the user alone, `VisibleTo` is shorter, as on a [column or a field](../resources/#hiding-a-column-or-field-from-some-users):

```go
action.Row("refund", "Refund").VisibleTo(isManager).Handle(refund)
```

Others have no such button in the row, on the record's page or above the list, and a request made by hand gets a 404. They still read in the activity log that it was run, where they may see the record, without what was filled in.

A button the user could never use is not shown either. With [roles](../roles/) on, that is every action of a resource whose `action` right the role lacks. A header action's button also goes when `Can` refuses it. For a bulk or row action the answer depends on the record, so the button stays and `Can` decides when it runs.

Each id must also be within the resource's `Query`, so an id the user may not see is refused before the handler runs, and an action's form is checked after that. Your handler works on ids that are already allowed. A record named twice in one request runs once. With `Config.ActivityLog` on, every record an action ran on gets an entry under the action's name, with the form's values. A header action's entry belongs to no record: where the resource has a `Query` or a `Can` of its own, only whoever ran it and the super role see its values.

## Reacting to changes

Every action, and every other change to a record, dispatches `admin.RecordChanged` after its transaction commits: `Action` is `created`, `updated`, `deleted`, `restored`, `force_deleted`, `imported` or an action's name. A page's form dispatches nothing. Listen to it to reindex search, clear a cache or notify someone ([Events](../events/) has what it holds):

```go
laravel.Listen(func(ctx context.Context, e admin.RecordChanged) error {
    log.Printf("%s %s #%v by %s", e.Action, e.Resource, e.RecordID, e.UserID)
    return nil
})
```
