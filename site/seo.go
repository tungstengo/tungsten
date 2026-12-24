package main

// What search engines and link previews read: a description for each docs
// page, and the JSON-LD (schema.org) that says what a page is. JSON-LD only
// repeats what the page itself shows; there are no ratings or reviews in it
// because there are none.

// homeDescription is the home page's line in search results.
const homeDescription = "Open-source admin panel for Laravel for Go. Describe a model in Go and get lists, forms, roles and two-factor sign-in at /admin, in one binary."

// docDescriptions says what each docs page is about, in the 70 to 160
// characters a search result or a link preview shows.
var docDescriptions = map[string]string{
	"introduction":          "What Tungsten is: an admin panel package for Laravel for Go that turns a few lines of Go per model into lists, forms, roles and exports at /admin.",
	"installation":          "Install the Tungsten admin panel in a Laravel for Go app with one command, or by hand. Works with SQLite, PostgreSQL and MySQL, and needs no Node.",
	"events":                "Events of the Tungsten admin panel: admin.RecordChanged after every write, with what changed, and how it relates to Laravel for Go's model events.",
	"calendar":              "The calendar plugin for the Tungsten admin panel: any resource's dated records by month, week or list, as each user may see them.",
	"mcp":                   "Let Claude and other AI assistants read your Laravel for Go admin panel over MCP: read-only, with a key per user, and only what that user may see.",
	"help":                  "Where to ask about Tungsten or report a problem, and how to have its makers set up your admin panel or build pages and plugins for it.",
	"quick-start":           "A complete admin CRUD in Go on one page: the migration, the model, the resource, who may do what, and tests, every file whole, to copy or give to your AI agent.",
	"first-resource":        "Build your first admin resource in Go by hand, one method at a time: the model, the list, the create and edit form, and registering it.",
	"ai-agents":             "Build Laravel for Go admin screens with Claude, Codex or Cursor: the agent skill the installer adds, why mistakes show up early, and how to ask well.",
	"access":                "Decide who may open your Laravel for Go admin panel: the CanAccess function, the sign-in page, how long a session lasts, and running a public demo.",
	"coming-from-filament":  "A map from Filament to Tungsten for Laravel developers moving to Go: resources, tables, forms, filters, actions and policies, written both ways.",
	"troubleshooting":       "Fixes for the problems people meet first with the Tungsten admin panel: missing tables, a locked panel, expired sessions and database connections.",
	"resources":             "A resource is one model's admin screens. How to name it, choose which rows a user sees and what they may do, hide columns, and generate one.",
	"tables":                "Build admin lists in Go: column types and options, editing in the row, totals, CSV and Excel exports, and keeping lists fast on large tables.",
	"forms":                 "Build create and edit forms in Go: field types, validation rules, layout, conditional fields and uploads. Only the columns you name are written.",
	"filters-and-tabs":      "Narrow an admin list with filters, tabs that show counts, and search, and bring records in from a CSV file with Tungsten for Laravel for Go.",
	"actions":               "Add bulk, row and header actions to your admin lists in Go: ask for input, report the result, and decide who may run each one.",
	"detail-and-relations":  "Give each record a page with its values, related records and history. Covers HasMany, BelongsTo and many-to-many relations in Laravel for Go.",
	"dashboard":             "Put numbers and charts on the admin panel's home page: ready-made widgets, widgets of your own in Go, and how they behave under tenancy.",
	"user-dashboards":       "Let every user build and share dashboards from the lists they may see, without you writing a widget: what they can build and how access is kept.",
	"media":                 "Attach files and pictures to any record without adding a column: collections, alt text, smaller copies of images, and what keeps uploads safe.",
	"languages":             "Show the Tungsten admin panel in seven languages, and your own labels too: collect them with one command and translate them in one JSON file.",
	"tags-and-translations": "Add plain or shared tags to records and translate fields into several languages in the Tungsten admin panel for Laravel for Go.",
	"pages-and-settings":    "Go beyond resources: your own admin pages, app-wide settings, the notification bell, the activity log, saved views and the user's profile.",
	"branding":              "Give the admin panel your app's name, logo and colour from Go or the environment, without a build step.",
	"themes":                "The admin panel's three themes, light and dark mode and density, and how to write a theme of your own or ship one as a plugin.",
	"security":              "What the admin panel protects by default: two-factor sign-in, login limits, a strict content policy, safe uploads and checks on every read and write.",
	"roles":                 "Add a permission matrix to your Laravel for Go admin panel, role by resource by operation, that admins edit on a Roles page without a deploy.",
	"tenancy":               "Split one admin panel between teams, shops or branches: how the tenant is picked, what is narrowed to it, and what your own code must do.",
	"plugins":               "The official Tungsten plugins, how to add one with go get and one line, and how to write a plugin or a theme pack of your own.",
	"queue-monitor":         "See your Laravel for Go queue and scheduler in the admin panel: waiting and failed jobs, why they failed, jobs per hour, and the last scheduler run.",
	"system-health":         "A health page for Laravel for Go apps: checks the database, cache, disk, queue, scheduler and production settings each time it opens.",
	"log-viewer":            "Read your Laravel for Go app's warnings and errors, from the web server and the queue workers, in the admin panel instead of on the server.",
	"backups":               "Back up your Laravel for Go app's database to a disk every day and on demand, keep the last few, download them, and restore one by hand.",
	"impersonation":         "Let support staff sign in as a user to see what they see, then return to their own account in one click. How it works and who may use it.",
	"performance":           "How fast the Tungsten admin panel is and why: measured results, large tables, the indexes your lists need, and what your own widgets cost.",
	"production":            "Deploy the admin panel with your Laravel for Go app: build, migrations, environment, the scheduler, several servers, HTTPS and a checklist.",
	"custom-components":     "Draw your own inputs, table cells and widgets with React in the Tungsten admin panel, from one plain JavaScript file and with no build step.",
	"upgrading":             "Move a Laravel for Go app to a newer Tungsten release: the commands for every upgrade, and what an app made with an alpha has to check before 0.1.",
	"versions":              "Which Tungsten release works with which Laravel for Go, Go and database versions, what a release promises, the road to 0.1 and the known limits.",
	"parity":                "parity checks a Laravel PHP to Go or Rust port: it sends the same requests to both apps and reports every difference, down to the database rows.",
	"parity-scenarios":      "Write parity scenarios in YAML: how requests are sent, what is compared and what is not, running them in CI, and a worked example.",
}

// ld is a JSON-LD object. html/template writes it as JSON inside a
// <script type="application/ld+json">, escaped for it. Browsers do not run
// that type, so the content policy needs no exception for it.
type ld map[string]any

func ldRef(id string) ld { return ld{"@id": SiteURL + "/#" + id} }

// orgLD names the project on a page that is not the home page, where it is
// described in full.
func orgLD() ld {
	return ld{"@type": "Organization", "@id": SiteURL + "/#organization", "name": "Tungsten", "url": SiteURL + "/"}
}

// homeLD is the home page's graph: the project, the site, the panel and the
// install video.
func (s *site) homeLD() ld {
	return ld{
		"@context": "https://schema.org",
		"@graph": []ld{
			{
				"@type": "Organization", "@id": SiteURL + "/#organization",
				"name": "Tungsten", "url": SiteURL + "/",
				"logo":   ld{"@type": "ImageObject", "url": s.absolute("brand/icon-512.png"), "width": 512, "height": 512},
				"sameAs": []string{"https://github.com/tungstengo", YouTubeURL},
			},
			{
				"@type": "WebSite", "@id": SiteURL + "/#website",
				"name": "Tungsten", "alternateName": "Tungsten for Laravel for Go", "url": SiteURL + "/",
				"inLanguage": "en", "publisher": ldRef("organization"),
			},
			{
				"@type": "SoftwareApplication", "@id": SiteURL + "/#software",
				"name": "Tungsten", "description": homeDescription, "url": SiteURL + "/",
				"applicationCategory": "DeveloperApplication", "operatingSystem": "Linux, macOS, Windows",
				"softwareRequirements": "Go 1.27 or later, Laravel for Go v0.4",
				"license":              RepoURL + "/blob/main/LICENSE",
				"isAccessibleForFree":  true,
				"offers":               ld{"@type": "Offer", "price": "0", "priceCurrency": "USD"},
				"image":                s.absolute("img/og.png"),
				"screenshot":           s.absolute("img/list-light.webp"),
				"softwareHelp":         ld{"@type": "CreativeWork", "url": SiteURL + "/docs/introduction/"},
				"publisher":            ldRef("organization"),
			},
			{
				"@type": "SoftwareSourceCode", "@id": SiteURL + "/#source",
				"name": modulePath(), "codeRepository": RepoURL, "programmingLanguage": "Go",
				"license": RepoURL + "/blob/main/LICENSE", "targetProduct": ldRef("software"),
			},
			{
				"@type": "VideoObject", "@id": SiteURL + "/#install-video",
				"name":        "Installing the Tungsten admin panel in a Laravel for Go app",
				"description": "The install command, migrate and serve, then signing in, searching and editing a product. 45 seconds, no sound.",
				"contentUrl":  s.absolute("video/install.mp4"), "thumbnailUrl": s.absolute("img/install-poster.webp"),
				"uploadDate": "2026-12-15T00:00:00+03:00", "duration": "PT45S", "publisher": ldRef("organization"),
			},
		},
	}
}

// docLD is a docs page's graph: the article and where it sits in the site.
func (s *site) docLD(p *docPage, first string) ld {
	url := SiteURL + "/docs/" + p.Slug + "/"
	docs := SiteURL + "/docs/" + first + "/"
	crumbs := []ld{
		{"@type": "ListItem", "position": 1, "name": "Tungsten", "item": SiteURL + "/"},
		{"@type": "ListItem", "position": 2, "name": "Docs", "item": docs},
	}
	if url != docs {
		crumbs = append(crumbs, ld{"@type": "ListItem", "position": 3, "name": p.Title, "item": url})
	}
	return ld{
		"@context": "https://schema.org",
		"@graph": []ld{
			{
				"@type": "TechArticle", "@id": url + "#article",
				"headline": p.Title, "description": p.Description, "url": url, "mainEntityOfPage": url,
				"articleSection": p.Section, "inLanguage": "en", "image": s.absolute("img/og.png"),
				"author": orgLD(), "publisher": ldRef("organization"),
				"isPartOf": ld{"@type": "WebSite", "@id": SiteURL + "/#website", "name": "Tungsten", "url": SiteURL + "/"},
			},
			{"@type": "BreadcrumbList", "@id": url + "#breadcrumbs", "itemListElement": crumbs},
		},
	}
}

// absolute is a static file's full address, with its version.
func (s *site) absolute(p string) string {
	return SiteURL + "/static/" + p + "?v=" + s.version[p]
}
