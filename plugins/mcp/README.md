# AI assistants for the Tungsten admin panel

An official [Tungsten](https://tungstengo.com) plugin: an MCP server, so that an AI assistant such as Claude reads the panel's records, as one of its users and no more. Its page in the docs: [AI assistants (MCP)](https://github.com/tungstengo/tungsten/blob/main/admin/docs/mcp.md).

```sh
go get github.com/tungstengo/tungsten/plugins/mcp
```

```go
c.Plugins = []admin.Plugin{
    mcp.New[models.User]().Resources("orders", "customers"),
}
```

The user makes a key on the panel's **AI access** page and gives it to the assistant with the server's address, which stands under the key. In Claude Code:

```
claude mcp add --transport http panel https://app.example.com/admin/plugins/mcp/server --header "Authorization: Bearer tgk_..."
```

It can then list the resources and their columns, find, sort and count records, total them (a sum for each month, an average for each city) and read one record's page.

- **Read-only**, and only the resources you name. Each user's assistant sees what that user sees in the panel: roles, `Can`, `Query`, tenancy and hidden columns all apply.
- A key is made with the user's password (if they have one), shown once and stored as a hash.
- A key ends on the day its user picked, when it is revoked, and when their password changes. It stops working when they may no longer use the panel or the page.
- Each call that reaches a tool is in the app's log: the user, the key, the tool, the resource and how many records, never what was in them.
- What an assistant reads goes to the company that runs it. Name only what your users may share with it.
- A record can hold text that someone wrote to mislead an assistant. Assistants are told that values are data, but that is a request, not a guarantee: it matters when the same assistant can also act elsewhere, such as send mail.

Needs the admin panel `v0.1.0-alpha.42` or later. MIT, like the panel.
