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
// 2026-12-11, median of 15, 90th percentile in brackets, against Filament
// on Octane, its fastest setup.
var bench = []BenchRow{
	{Label: "Open the list (cache warm)", Ours: 148, OursP90: "165", Theirs: 159, TheirP90: "264", Unit: "ms", Verdict: "1.1× faster"},
	{Label: "First visit, empty cache", Ours: 78, Theirs: 191, Unit: "ms", Verdict: "2.4× faster", Note: "282 KB vs 368 KB downloaded"},
	{Label: "Search, last keystroke to filtered rows", Ours: 315, OursP90: "325", Theirs: 704, TheirP90: "715", Unit: "ms", Verdict: "2.2× faster", Note: "includes default debounce: 250 ms vs 500 ms"},
	{Label: "Sort by name, click to reordered rows", Ours: 53, OursP90: "66", Theirs: 169, TheirP90: "190", Unit: "ms", Verdict: "3.2× faster"},
	{Label: "Open the edit form", Ours: 54, OursP90: "76", Theirs: 199, TheirP90: "214", Unit: "ms", Verdict: "3.7× faster"},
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
			"Ctrl+K search, light and dark, English and Turkish",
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
	return "go run " + modulePath() + "/admin/cmd/install@latest"
}

var bootCode = `# .env
ADMIN_EMAILS=you@example.com

go run . migrate                  # the panel's tables`

var demoCode = `cd demo-app && cp .env.example .env
go run . migrate:fresh --seed     # admin@example.com / password
go run .                          # http://127.0.0.1:8000/admin`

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
  ok    1. POST /login  [302]
  diff  2. POST /posts
        location: old "/posts", new "/posts?created=1"
  diff  3. GET /api/posts
        json $.data[0].title: old "First post", new "Second post"

2 scenarios, 1 failed; 4 steps, 2 with differences`

func parityInstall() string {
	return "go install " + parityModulePath() + "/cmd/parity@latest\nparity init                        # parity.yaml and scenarios/home.yaml\nparity discover --php ../old-app   # a GET step for every PHP route\nparity run --junit parity.xml"
}
