package main

import "strings"

// Everything the page says that is a fact lives here, next to the file in the
// repository it comes from, so a change there is easy to carry over.

// RepoURL is Tungsten's repository and ParityRepoURL parity's, both under
// the tungstengo organization: change them here and every link, install
// line and import path follows.
const (
	// SiteURL is where the site is published, for canonical links, the
	// sitemap and link previews.
	SiteURL       = "https://tungstengo.com"
	RepoURL       = "https://github.com/tungstengo/tungsten"
	ParityRepoURL = "https://github.com/tungstengo/parity"
	YouTubeURL    = "https://www.youtube.com/@tungsten-admin"
	XURL          = "https://x.com/dadmodecoding"
)

// modulePath is RepoURL without the scheme: Tungsten's Go import path.
func modulePath() string { return strings.TrimPrefix(RepoURL, "https://") }

// parityModulePath is parity's Go import path.
func parityModulePath() string { return strings.TrimPrefix(ParityRepoURL, "https://") }

// BenchRow is one line of bench/README.md's results table.
type BenchRow struct {
	Label    string
	Ours     float64 // median
	OursP90  string
	Theirs   float64
	TheirP90 string
	Unit     string
	Verdict  string
	Note     string
}

// bench is bench/README.md, "Results on Linux": a GitHub runner, Chrome,
// 2026-12-22, median of 15, 90th percentile in brackets, against Filament
// on Octane, its fastest setup.
var bench = []BenchRow{
	{Label: "Open the list (cache warm)", Ours: 228, OursP90: "258", Theirs: 214, TheirP90: "227", Unit: "ms", Verdict: "7% slower"},
	{Label: "First visit, empty cache", Ours: 125, Theirs: 254, Unit: "ms", Verdict: "2× faster", Note: "347 KB vs 397 KB downloaded"},
	{Label: "Search, last keystroke to filtered rows", Ours: 371, OursP90: "399", Theirs: 773, TheirP90: "788", Unit: "ms", Verdict: "2.1× faster", Note: "includes default debounce: 250 ms vs 500 ms"},
	{Label: "Sort by name, click to reordered rows", Ours: 120, OursP90: "141", Theirs: 235, TheirP90: "250", Unit: "ms", Verdict: "2× faster"},
	{Label: "Open the edit form", Ours: 93, OursP90: "106", Theirs: 287, TheirP90: "319", Unit: "ms", Verdict: "3.1× faster"},
}

// Threat is one row of SECURITY.md, "What the admin panel does by default",
// shortened.
type Threat struct{ Threat, Default string }

var threats = []Threat{
	{"Anyone opening /admin", "Closed until the app sets CanAccess."},
	{"Password guessing", "Failed sign-ins limited per email and address, per address and per account; optional TOTP two-factor with single-use recovery codes."},
	{"Cross-site scripting", "Rich text cleaned on the server, Markdown escaped, a nonce CSP with no unsafe-inline or unsafe-eval."},
	{"Reaching records one may not", "Role matrix, then Can and Query, on every read and write."},
	{"Writing hidden columns", "Only form fields are written; only declared filters filter, only sortable columns sort."},
	{"Malicious uploads", "Type read from the file’s bytes; HTML, SVG and scripts refused; random stored names."},
	{"Cross-site requests", "CSRF token on every write."},
	{"CSV formula injection", "Exported cells starting with =, +, - or @ are escaped."},
}

// Tour is one tab of the panel tour: a real screenshot from the demo app
// (site/tools/capture.mjs) and what it shows, from admin/README.md.
type Tour struct {
	ID, Tab, Title, Body string
	Shot                 string // file stem in static/img: <stem>-light.webp, <stem>-dark.webp
	Alt                  string
	Points               []string
	Install              string // a plugin's go get line
	Docs                 string // a plugin's docs page slug
}

var tour = []Tour{
	{
		ID: "tables", Tab: "Tables", Shot: "list",
		Title: "A list your editors will live in",
		Body:  "Sorting, search, filters, tabs with counts and personal saved views, from one Table() method.",
		Alt:   "The demo’s company list: tabs with counts, filter chips, sortable columns, toggles in the rows",
		Points: []string{
			"Totals over all pages with .Sum() and .Avg()",
			"CSV import with a dry run: all rows or none",
			"CSV export of every page, trash with restore",
		},
	},
	{
		ID: "forms", Tab: "Forms", Shot: "form",
		Title: "Long forms that stay usable",
		Body:  "Split a form into tabs or a wizard, lay sections out in up to four columns, show a field only when another is on.",
		Alt:   "The demo’s company form with General, Contact and media, Service and Marketing tabs",
		Points: []string{
			"Repeater, KeyValue, galleries, rich text, Markdown",
			"Searchable BelongsTo and BelongsToMany pickers",
			"A save on an outdated record answers 409 and asks",
		},
	},
	{
		ID: "records", Tab: "Records", Shot: "detail",
		Title: "Records you can edit where you read them",
		Body:  "Detail pages group values in cards. A pencil beside each value opens its form input in place.",
		Alt:   "The demo’s company detail page: General, Contact and service, and Marketing sections in cards",
		Points: []string{
			"Related records listed under the parent",
			"New and Edit open in a dialog over the page",
			"Same validation, permissions and activity log",
		},
	},
	{
		ID: "roles", Tab: "Roles", Shot: "roles",
		Title: "Permissions in the package, not a plugin",
		Body:  "A role × resource × operation matrix, edited in the panel by the super role.",
		Alt:   "The roles page: a matrix of resources against view, create, edit, delete and actions",
		Points: []string{
			"Checked before each resource’s own Can",
			"A user without a role may do nothing",
			"Workspaces: Tenancy narrows every model with the column",
		},
	},
	{
		ID: "dashboard", Tab: "Dashboard", Shot: "dashboard",
		Title: "Your own pages and components",
		Body:  "Stat, line and bar widgets on the dashboard; custom pages built from widgets, tables, Markdown and forms.",
		Alt:   "The demo’s dashboard: company counts, new companies per day, companies by city and category",
		Points: []string{
			"Register your own React field, column or widget",
			"Notifications with an unread count",
			"Ctrl+K search, light and dark, seven interface languages",
		},
	},
}

// Code snippets. heroCode is an excerpt of demo-app/panel/resources.go;
// installCode and bootCode follow admin/README.md, "Install".

var heroCode = `type Companies struct{ admin.Base[models.Company] }

func (Companies) Table() []column.Column {
	return []column.Column{
		column.Image("logo").Label(""),
		column.Text("name").Label("Company name").Sortable().Searchable(),
		column.BelongsTo("category_id", "categories").Label("Category"),
		column.Text("city").Label("City").Sortable().Searchable(),
		column.Toggle("published").Label("Published"),
		column.Number("employees").Label("Employees").Sortable().Sum().Avg(),
	}
}`

func installCode() string {
	return "go get " + modulePath() + "/admin@latest\ngo run " + modulePath() + "/admin/cmd/install"
}

var newAppCode = `laravel new myapp --go
cd myapp`

var bootCode = `go run . migrate                  # the tables
go run . admin:make-user          # your account, allowed in ADMIN_EMAILS
go run . serve                    # http://127.0.0.1:8000/admin`

var demoCode = "git clone " + RepoURL + "\n" + `cd tungsten/demo-app && cp .env.example .env
go run . key:generate             # sessions need an app key
go run . migrate:fresh --seed     # admin@example.com / password
go run . serve                    # http://127.0.0.1:8000/admin`

// cspHeaders are the panel's response headers as SECURITY.md describes them.
var cspHeaders = `Content-Security-Policy: script-src 'self' 'nonce-…'; style-src 'self' 'nonce-…';
  object-src 'none'; base-uri 'none'; frame-ancestors 'self'; form-action 'self'
X-Content-Type-Options: nosniff
X-Frame-Options: SAMEORIGIN
Referrer-Policy: same-origin
Cache-Control: no-store                      # on every API answer`

// parityRun is the sample session from parity/README.md.
var parityRun = `$ parity run
PASS  Home page (scenarios/home.yaml)
  reset both apps (2.4s)
  ok    1. GET /  [200]
FAIL  Log in and publish a post (scenarios/posts.yaml)
  reset both apps (2.3s)
  ok    1. GET /login  [200]
  ok    2. POST /login  [302]
  diff  3. POST /posts
        location: old "/posts", new "/posts?created=1"
  diff  4. GET /api/posts
        json $.data[0].title: old "First post", new "Second post"

2 scenarios, 1 failed; 5 steps, 2 with differences`

func parityInstall() string {
	return "go install " + parityModulePath() + "/cmd/parity@latest\nparity init                        # parity.yaml and scenarios/home.yaml\nparity discover --php ../old-app   # a GET step for every PHP route\nparity run --junit parity.xml"
}

// plugins are the official plugins, one tab each, from their READMEs;
// screenshots from the demo app (ONLY=plugins node site/tools/capture.mjs).
var plugins = []Tour{
	{
		ID: "plugin-queue", Tab: "Queue monitor", Shot: "plugin-queue",
		Title: "Your jobs and your scheduler, in sight",
		Body:  "Jobs waiting, delayed and running, the ones that failed with a Retry button, jobs and failures per hour, and whether the scheduler still runs.",
		Alt:   "The queue page: pending, delayed, running and failed jobs, the scheduler's last run, jobs and failures per hour",
		Points: []string{
			"Failed jobs listed with their error, retried or deleted from the panel",
			"Each scheduled task's runs: when, how long, and whether it failed",
		},
		Install: "go get github.com/tungstengo/tungsten/plugins/queue",
		Docs:    "queue-monitor",
	},
	{
		ID: "plugin-health", Tab: "System health", Shot: "plugin-health",
		Title: "Is everything the app depends on working?",
		Body:  "The database, cache, disk, queue, scheduler and production settings, checked when the page opens, with memory, uptime and the running build beside them.",
		Alt:   "The system health page: six checks passing, memory, uptime, goroutines and the running app's build",
		Points: []string{
			"Each check says what it found and how long it took",
			"Checks an app has no use for can be left out",
		},
		Install: "go get github.com/tungstengo/tungsten/plugins/health",
		Docs:    "system-health",
	},
	{
		ID: "plugin-logs", Tab: "Log viewer", Shot: "plugin-logs",
		Title: "Warnings and errors, without a log server",
		Body:  "What the app logs from its server and its workers, kept in its own database, searchable and filtered by level.",
		Alt:   "The log viewer: warnings and errors with their message and time, an Errors tab and a level filter",
		Points: []string{
			"Warnings and up by default, kept 14 days",
			"Its own tab for errors, and the full record on each entry",
		},
		Install: "go get github.com/tungstengo/tungsten/plugins/logs",
		Docs:    "log-viewer",
	},
	{
		ID: "plugin-backups", Tab: "Backups", Shot: "plugin-backups",
		Title: "A copy of the database, every day",
		Body:  "SQLite with VACUUM INTO, PostgreSQL and MySQL with their own dump tools, gzipped onto a disk of your choice, the last seven kept and listed to download.",
		Alt:   "The backups page: the last backup, how many are kept, a Back up now form and the list to download",
		Points: []string{
			"Every day at a time you pick, and on demand",
			"Only the super role may make or download them",
		},
		Install: "go get github.com/tungstengo/tungsten/plugins/backup",
		Docs:    "backups",
	},
	{
		ID: "plugin-impersonate", Tab: "Impersonation", Shot: "plugin-impersonate",
		Title: "See the app as one of your users",
		Body:  "\"Sign in as\" on your users list, a banner while it lasts, and one click back to your own account.",
		Alt:   "The panel signed in as Eddie Editor: a banner says so, with a Back to my account button",
		Points: []string{
			"Who may sign in as whom is yours to decide",
			"Every start and return is logged",
		},
		Install: "go get github.com/tungstengo/tungsten/plugins/impersonate",
		Docs:    "impersonation",
	},
	{
		ID: "plugin-calendar", Tab: "Calendar", Shot: "plugin-calendar",
		Title: "Any dated record, on a calendar",
		Body:  "Reservations, appointments or deliveries by month, by week or as a list, each a link to its record, coloured by its status.",
		Alt:   "The hotel's stays in December by month: guests' names on each day, coloured by status, with how many more each day holds",
		Points: []string{
			"Each user sees only what the resource's list shows them",
			"A day offers a new record with the date filled in",
		},
		Install: "go get github.com/tungstengo/tungsten/plugins/calendar",
		Docs:    "calendar",
	},
	{
		ID: "plugin-mcp", Tab: "AI assistants", Shot: "plugin-mcp",
		Title: "Ask Claude about your own records",
		Body:  "An MCP server in the panel: an assistant finds, counts and reads the records you open to it, as the user who connected it. It cannot write.",
		Alt:   "A new key for Claude on my laptop, shown once, with the address to give the assistant below it",
		Points: []string{
			"Each user makes their own key, and their assistant sees what they see",
			"Only the resources you name, and each call is logged",
		},
		Install: "go get github.com/tungstengo/tungsten/plugins/mcp",
		Docs:    "mcp",
	},
}
