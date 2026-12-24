package admin

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// Notifications are short messages for one panel user, shown under the bell
// in the panel's header: "Ayşe imported 120 companies", "Your export is
// ready". Send them with Notify from anywhere in the app (a job, a listener,
// an action); Config.Notifications must be on.
const notificationsTable = "admin_notifications"

// NotificationsMigration names the notifications table's migration.
const NotificationsMigration = "2026_12_06_000002_create_admin_notifications_table"

func createNotificationsTable(ctx context.Context) error {
	return schema.Create(ctx, notificationsTable, func(table *schema.Blueprint) {
		table.ID()
		table.String("user_id")
		table.String("title")
		table.Text("body").Nullable()
		table.String("url").Nullable()
		table.String("level").Default("info")
		table.Timestamp("read_at").Nullable()
		table.Timestamp("created_at")
		table.Index("user_id", "read_at")
	})
}

// Notification is one message. Level is "info" (default), "success",
// "warning" or "danger"; URL, if set, is where clicking it goes: a panel
// path such as "/admin/r/companies/12" or a full URL.
type Notification struct {
	Title string
	Body  string
	URL   string
	Level string
}

// Notify stores a notification for the user with the given id (as auth.ID
// gives it). It joins the caller's transaction, if any.
//
//	admin.Notify(ctx, owner.ID, admin.Notification{Title: "New review", URL: "/admin/r/reviews/9"})
func Notify(ctx context.Context, userID any, n Notification) error {
	level := n.Level
	switch level {
	case "":
		level = "info"
	case "info", "success", "warning", "danger":
	default:
		return fmt.Errorf("admin: notification level %q is not info, success, warning or danger", n.Level)
	}
	if n.Title == "" {
		return fmt.Errorf("admin: a notification needs a title")
	}
	if !safeLink(n.URL) {
		return fmt.Errorf("admin: notification URL %q is neither a path on this site nor an http(s) address", n.URL)
	}
	return db.Table(notificationsTable).Insert(ctx, db.Values{
		"user_id":    fmt.Sprint(userID),
		"title":      n.Title,
		"body":       nilIfEmpty(n.Body),
		"url":        nilIfEmpty(n.URL),
		"level":      level,
		"read_at":    nil,
		"created_at": date.Now(ctx),
	})
}

type notificationRow struct {
	ID        int64      `db:"id" json:"id"`
	Title     string     `db:"title" json:"title"`
	Body      *string    `db:"body" json:"body"`
	URL       *string    `db:"url" json:"url"`
	Level     string     `db:"level" json:"level"`
	ReadAt    *time.Time `db:"read_at" json:"read_at"`
	CreatedAt time.Time  `db:"created_at" json:"created_at"`
}

const notificationsShown = 20

// notifications answers GET {path}/api/notifications: the signed-in user's
// latest notifications and how many are unread.
func (p *Panel) notifications(r *web.Request) *web.Response {
	id, resp := p.notificationUser(r)
	if resp != nil {
		return resp
	}
	rows, err := db.Table(notificationsTable).WhereEq("user_id", id).
		OrderByDesc("created_at").OrderByDesc("id").Limit(notificationsShown).
		Get[notificationRow](r)
	if err != nil {
		return web.Fail(err)
	}
	unread, err := db.Table(notificationsTable).WhereEq("user_id", id).WhereNull("read_at").Count(r)
	if err != nil {
		return web.Fail(err)
	}
	if rows == nil {
		rows = []notificationRow{}
	}
	// Links are checked again on the way out: a row written straight to
	// the table, or before Notify checked them, keeps its text but loses
	// a link the bell must not open.
	for i := range rows {
		if rows[i].URL != nil && !safeLink(*rows[i].URL) {
			rows[i].URL = nil
		}
	}
	return lg.JSON(map[string]any{"data": rows, "unread": unread})
}

// readNotifications answers POST {path}/api/notifications/read with
// {"ids": [1, 2]} or {"all": true}: marks the user's own notifications
// read. Other users' ids are ignored.
func (p *Panel) readNotifications(r *web.Request) *web.Response {
	id, resp := p.notificationUser(r)
	if resp != nil {
		return resp
	}
	var body struct {
		IDs []int64 `json:"ids"`
		All bool    `json:"all"`
	}
	if err := r.BindInto(&body); err != nil {
		return web.Fail(err)
	}
	q := db.Table(notificationsTable).WhereEq("user_id", id).WhereNull("read_at")
	switch {
	case body.All:
	case len(body.IDs) > 0:
		q = q.WhereIn("id", body.IDs)
	default:
		return lg.JSON(map[string]any{"read": 0})
	}
	n, err := q.Update(r, db.Values{"read_at": date.Now(r)})
	if err != nil {
		return web.Fail(err)
	}
	return lg.JSON(map[string]any{"read": n})
}

func (p *Panel) notificationUser(r *web.Request) (string, *web.Response) {
	if !p.cfg.Notifications {
		return "", web.Abort(http.StatusNotFound)
	}
	return p.notificationUserID(r)
}

// notificationUserID is the signed-in user's id; features kept per user
// (notifications, saved views) need one.
func (p *Panel) notificationUserID(r *web.Request) (string, *web.Response) {
	id := auth.ID(r)
	if id == "" {
		return "", web.Abort(http.StatusUnauthorized)
	}
	return id, nil
}

// safeLink reports whether a notification may link to u: nothing, a path
// on this site ("/admin/r/orders/9", not "//elsewhere"), or an http or https
// address. The bell opens it on a click, so a javascript: or data: link
// stored from user input never runs.
func safeLink(u string) bool {
	switch {
	case u == "":
		return true
	case strings.HasPrefix(u, "/"):
		return sitePath(u) != ""
	}
	parsed, err := url.Parse(u)
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}
