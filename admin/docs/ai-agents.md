# Building with AI agents

Most new panel code is now written by asking an agent: Claude, Codex, Cursor and the like. Tungsten is made for that. The panel's rules come with it in a form an agent reads, and most mistakes show up when the app is built or started, with a message the agent can act on, not later in a browser.

## What the agent gets

**The agent skill.** The installer copies the panel's skill to `.agents/skills/admin-panel/SKILL.md` and lists it in your app's `AGENTS.md`, beside the skills a new Laravel for Go app ships with. Agents that load [Agent Skills](https://agentskills.io) read it when work touches the panel: how to add a resource, the rules that matter (names are database columns, only form fields are written), who sees what, widgets, pages, the official plugins, testing, and what the common errors mean. It is one page and is tested against the panel's code, so every function it names exists and every part a panel is built from is in it.

After you upgrade the panel, refresh the copy; the installer never overwrites one:

```sh
laravel admin:skills --force
```

In an app that had the panel before this, the same command lists the skill in `AGENTS.md` too.

**The docs for your version, on disk.** The panel's module carries every page about the panel as Markdown in `docs/`, for the version you installed, so an agent needs no network to read them. The skill sends it there first:

```sh
ls "$(go list -m -f '{{.Dir}}' github.com/tungstengo/tungsten/admin)/docs"
```

**The documentation as text.** [/llms.txt](https://tungstengo.com/llms.txt) lists every page of these docs with a sentence on each; [/llms-full.txt](https://tungstengo.com/llms-full.txt) is every page in one file. A chat assistant that cannot see your code does best with the second: give it the link, or paste the file, before you ask.

**The Go API** on [pkg.go.dev](https://pkg.go.dev/github.com/tungstengo/tungsten/admin).

## Why it goes right more often

- **Go's types.** A method that does not exist or a handler with the wrong signature fails the build, which names it.
- **Checks at startup.** The panel reads every resource when the app starts and refuses to run when one is wrong, naming the resource and the fix: a `BelongsTo` to a resource that is not registered, a filter on a column the model lacks, `Money` on a float field, `SoftDeletes` on a model without `DeletedAt`, a `Can` method with a signature the panel would never call. An agent that runs the app sees the message and corrects it.
- **Tests through the same API as the screens.** A resource is tested with your app's test client against the panel's JSON API, so an agent can prove a list, a form or an action works without a browser. The skill shows how, and [Testing](testing.md) lists the addresses.

## Asking well

To install the panel, give your agent [the text on the Installation page](installation.md#let-your-ai-agent-do-it).

Name the model, say who may do what, and ask for a test. For example:

- "Add the `Invoice` model to the admin panel: list number, customer, total and status; filter by status and date; a bulk action that marks invoices paid. Write a test for the action."
- "Editors see only the companies they own; admins see all of them. Test both."
- "Add the queue monitor and the system health plugins to the panel."

Then let it run `go test ./...` and start the app. If something is wrong, the build, the startup check or the test says what.

Laravel for Go is not Laravel PHP. An agent that has not read the docs may write Laravel PHP habits in Go; the skill and the bundled Laravel for Go docs (the `writing-laravel-go-apps` skill shows where they are) are there so that it does not have to guess.
