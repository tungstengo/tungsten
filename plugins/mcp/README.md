# AI assistants for the Tungsten admin panel

An official [Tungsten](https://tungstengo.com) plugin, **being built and not released yet**: an MCP server, so that an AI assistant such as Claude reads the panel's records, as one of its users and no more.

```go
c.Plugins = []admin.Plugin{
    mcp.New[models.User]().Resources("orders", "customers"),
}
```

- **Read-only**, and only the resources you name. Each user's assistant sees what that user sees in the panel: roles, `Can`, `Query`, tenancy and hidden columns all apply.
- A user makes a key on the panel's **AI access** page, with their password. It is shown once and stored as a hash.
- A key ends on the day its user picked, when it is revoked, and when their password changes. It stops working when they may no longer use the panel or the page.
- What an assistant reads goes to the company that runs it. Name only what your users may share with it.

So far it signs an assistant in and lists the resources it may read; reading their records comes next.
