# Parity scenarios

A scenario is a YAML file in `scenarios/`, or in a folder in it: steps sent to both apps, in order, each compared as it goes. One file holds one scenario.

```yaml
name: Log in and publish a post
steps:
  - get: /login
  - post: /login
    form: {email: admin@example.com, password: password}
    expect: {status: 302}
  - post: /posts
    form: {title: Hello, body: Same on both sides.}
  - get: /posts
    inertia: true          # ask the way the Inertia client does; compare the page JSON
```

## How requests are sent

- **Separate sessions.** Each side gets its own cookie jar, so logins and CSRF tokens never cross.
- **Like a browser's client.** `post` sends the form urlencoded, with the CSRF cookie's value in the header, the way Axios and Inertia do. Open a page with `get` before the first `post`, as a browser does: without the cookie both apps refuse the form.
- **Form values as written.** `12.50` is sent as `12.50` and `007` as `007`, quoted or not.
- **PUT, PATCH and DELETE** go the way a Laravel form sends them: a `post` with `_method: PUT` in the form.
- **Redirects compared, not followed.** The `Location` itself is the answer under test.
- **Expectations.** `expect: {status: 302}` is checked on both sides: either app answering otherwise is a difference, which catches a scenario that no longer tests what it meant to, such as a login that silently failed on both.

## What is compared

| Layer | How |
| --- | --- |
| Status | Exactly. Two apps that both answer 500 or more, or 419 (an expired form), are alike and prove nothing: that is a difference too, unless the step's `expect` names the status |
| Redirects | `Location`; a redirect to the app's own host is compared as a path with its fragment, query parameters in sorted order; one that moves between http and https says so |
| JSON | Structurally, field by field, minus `ignore.json`; array order matters. An array that holds the same items in another order is one line, and so is an item that came or went |
| Inertia | The component name, props, flash data and which props are deferred, read from `X-Inertia` answers or from the HTML (`data-page` in Inertia v1 and v2, the JSON script of v3). A 409 version mismatch is followed as a browser would |
| Text | Any other text, such as CSV, XML or plain text, line by line, minus `ignore.text` |
| Headers | Only those in `compare_headers`; `content-type` ignoring case and spaces |
| Database | The rows each step added and removed in `track_tables`, per side, as multisets. An update one side made is one line naming the columns, `row changed only in new: {…} col: from X to Y`; one that only touched ignored columns disappears. Values are normalised: booleans to `1`/`0`, times to UTC |

Comparing the database catches what the answers hide: a port that answers the same but forgets to write a column, or writes it twice.

## What it does not check

- **HTML pages that are not Inertia, and files** such as a PDF, are compared by status, redirect and kind, not by what is in them. The step carries a note when the two sides differ there.
- **Cookies**, but for what the session in them changes in the next answers.
- **Requests other than GET and a posted form**: no JSON bodies, uploads, lists in a form or headers of your own, such as `Authorization`.
- **Order inside arrays matters**, order of keys does not; ignore a field whose order is noise with `ignore.json`.
- **Only the tables in `track_tables`**: files, queues, mail and other services are not seen.
- **One request at a time**, in order, with one session per side: races and load are out of scope.
- **Answers up to 10 MiB**; a larger one stops the step with an error.
- **The same starting data**: without `reset` on both sides, a difference may come from the data, not the code.

## Hand a difference to your AI agent

```sh
parity explain scenarios/posts.yaml 4 --markdown
```

prints the step's context (the steps before it, the form it sent), the differences, and what each app answered, ending with an instruction to make the port answer like the original. Paste it into Claude Code, Cursor or an issue. Values whose name says password, secret, token, key, card number or the like are shown as `***`; the rest is as the apps answered, so read it before you post it.

## In CI

```yaml
- run: parity run --junit parity.xml --html parity.html
- uses: actions/upload-artifact@v4
  if: always()
  with: {name: parity-report, path: "parity.*"}
```

The HTML report is one self-contained page with every scenario, step and difference; JUnit puts each scenario in your CI's test view.

## A worked example

parity's repository has [`examples/php-blog`]({{parity_repo}}/tree/main/examples/php-blog), a Laravel PHP blog and its Laravel for Go port, with three deliberate porting bugs behind `PARITY_DEMO_BUGS=1`: a JSON order change, a redirect with an extra query, and a database column set on one side only. `scripts/php-blog-e2e.sh` installs both apps and runs parity against them, so you can watch it find each one.
