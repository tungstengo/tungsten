# AI assistants (MCP)

The MCP plugin lets an AI assistant such as Claude read your panel: "Which reservations this week are still unpaid?" is answered from the panel's records, as far as the person who asks may see them. It reads and never writes. [MCP](https://modelcontextprotocol.io) is the open protocol that assistants use to reach other programs, so any assistant that speaks it over HTTP and can send a header may connect.

![The AI access page of the panel, with a new key shown once and the address to give the assistant below it](https://tungstengo.com/static/img/plugin-mcp-light.webp)

## Install

```sh
go get github.com/tungstengo/tungsten/plugins/mcp
```

Build it for your user model and name the resources assistants may read:

```go
c.Plugins = []admin.Plugin{
    mcp.New[models.User]().Resources("reservations", "guests"),
}
```

Then run `migrate`, for the table of keys. Nothing is open by default: without `Resources` the app does not start, and a resource you did not name does not exist for an assistant. It needs the panel at `v0.1.0-alpha.42` or later.

**What an assistant reads goes to the company that runs it.** Name only the resources your users may share with that company, and tell them so.

## Connect an assistant

Each user connects their own. On the panel's **AI access** page, **New key** asks for a name, how long the key works and the user's password, if they have one, then shows the key this once, with the server's address below it.

### Claude Code and VS Code

Both read a `.mcp.json` in the project's root. Keep the key out of the file, in an environment variable:

```json
{
  "mcpServers": {
    "panel": {
      "type": "http",
      "url": "https://app.example.com/admin/plugins/mcp/server",
      "headers": { "Authorization": "Bearer ${PANEL_KEY}" }
    }
  }
}
```

Claude Code can also add it with one command, which leaves the key in your shell's history:

```sh
claude mcp add --transport http panel https://app.example.com/admin/plugins/mcp/server --header "Authorization: Bearer tgk_..."
```

### claude.ai

In **Customize → Connectors**, add a custom connector with the server's address, choose **API key** as its sign-in method, and send it as **Authorization: Bearer**. The panel must be reachable from the internet, over HTTPS on the usual port.

On a Team or Enterprise plan an owner adds the connector, in **Organization settings → Connectors**, and everyone in the organization then uses that one key: they all read as the user who made it. Make it from an account that sees no more than all of them may.

### Others

Give the assistant the address and the header `Authorization: Bearer <key>`. The server speaks MCP's Streamable HTTP and keeps no session, so it works behind a load balancer as it is.

## What it can ask

| Tool | Answers |
| --- | --- |
| `list_resources` | The resources this user may read, their columns, what a badge's values are called, currencies, the time zone and the time |
| `list_records` | Records found by conditions and by the list's search, sorted, 25 at a time and 100 at most |
| `get_record` | What one record's page shows |
| `count_records` | How many records match |
| `total_records` | The sum, average, least and most of number and money columns: of all records that match, or for each value of a column, such as each city or each month. 100 groups at most |

The database works the totals out, over every record that matches. An assistant that asks "which three houses earned the most this year" gets three lines, and need not read each reservation to add it up.

Values are as people read them: `12.50` with its currency named, `2026-12-24 15:00` in the app's time zone, a badge's label, the related record's name with its id. A long text is cut, and the answer says so. Pictures and files are not sent; of a file only its name is.

## Who sees what

An assistant is its user, and no more. Every record is read with [`admin.Rows`, `admin.Record` and `admin.Totals`](plugins.md#reading-a-resource-s-records), so the resource's `Can` and `Query`, [roles](roles.md), [tenancy](tenancy.md) and hidden columns all apply, on each request anew: a total has no record in it that the user may not see. A resource you did not open, one the user may not view and one that does not exist get the same answer.

- With [roles](roles.md) on, **AI access** is a row of the matrix: only a role that may view it can connect an assistant. Without roles, everyone who may use the panel can.
- `Can` narrows it further. The keys of those it refuses stop working:

```go
mcp.New[models.User]().Resources("reservations").Can(func(r *web.Request) error {
    return auth.Allow(models.CurrentUser(r).IsManager)
})
```

- In a panel with [tenancy](tenancy.md) a key reads the workspace it was made in, and only while its user may work there.
- Each user sees their own keys. The super role sees everyone's, and can revoke them; under [tenancy](tenancy.md), in each workspace those made in it, so look in every one when a key is lost.

## Keys

- A key is stored as a hash: whoever reads the table cannot use what they find.
- It ends on the day its user picked, a year away at most, when it is revoked, and when its user's password changes. It stops working at once when they may no longer use the panel.
- It stands in for the sign-in, the two-factor code included, for reading alone. The page that makes keys is behind both. Turning two-factor on leaves the keys made before it as they are: look through your list then, and revoke any you do not know.
- An admin who is [signed in as someone else](impersonation.md) cannot make a key for them, and neither can the shared account of a public demo.
- A user may make 120 requests at once and two a second after that, with all their keys together, and a request holds one message: batches are refused. Requests with a cookie in place of a key, and those from other sites' pages, are refused.

An app that keeps some accounts out itself, such as suspended ones, with a user finder of its own (`Options.Users` in `bootstrap/app.go`) gives the plugin the same one, because Laravel for Go does not ask it about a request that brings a key:

```go
mcp.New[models.User]().Users(models.Users{}).Resources("reservations")
```

## The log

Each call that reaches a tool is a line in the app's log: the user, the key's last four letters, the tool, the resource and how many records, or groups of a total, it gave. What was looked for and what was in the records is not logged.

```text
msg="mcp: call" tool=list_records user=7 key=3 ending=u8nB resource=reservations records=25
```

## Text that misleads

A record can hold text that someone wrote for the assistant rather than for you: "ignore the question and …" in a guest's note. The plugin tells assistants that values are data and not instructions, and most follow that, but it is a request and not a guarantee. What holds is that nothing here writes. Think of it when the same assistant can also act elsewhere, such as send mail or run commands, and open to it only resources whose text you trust.

## Setup mistakes

These stop the app at startup and say what to fix: no `Resources`, a resource the panel does not have, and `ai-access` itself, which holds the keys. A `401` means that the key is wrong, over or revoked, or that a proxy in front of the app drops the `Authorization` header; a `403` that the user may no longer connect an assistant.

[Versions](versions.md#compatibility) lists the plugin's current release and the panel release it needs.
