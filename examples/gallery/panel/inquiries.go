package panel

import (
	"context"
	"fmt"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"

	"gallery/models"
)

var inquiryStatuses = []field.Option{
	{Value: models.InquiryNew, Label: "New"},
	{Value: models.InquiryAnswered, Label: "Answered"},
}

// Inquiries are the questions visitors send from a car's page on the
// public site. Staff answer by email or phone and mark them answered here.
type Inquiries struct{ admin.Base[models.Inquiry] }

func (Inquiries) Meta() admin.Meta {
	return admin.Meta{Slug: "inquiries", Label: "Questions", Singular: "question", Icon: "inbox", Group: "Customers",
		DefaultSort: "-created_at", Search: []string{"email", "message"}}
}

func (Inquiries) Table() []column.Column {
	return []column.Column{
		column.Text("name").Label("From").Searchable(),
		column.Text("email").Label("Email"),
		column.BelongsTo("car_id", "cars").Label("Car").Display("model"),
		column.Text("message").Label("Question"),
		column.Badge("status").Label("Status").Map(labels(inquiryStatuses)).Tones(map[any]string{
			models.InquiryNew: "accent", models.InquiryAnswered: "neutral",
		}),
		column.Date("created_at").Label("Sent").Since().Sortable(),
	}
}

// Form only changes the status: what the visitor wrote stays as sent.
func (Inquiries) Form() []field.Field {
	return []field.Field{
		field.Section("From the visitor").Columns(2),
		field.Text("name").Label("Name").ReadOnly(),
		field.Text("email").Label("Email").ReadOnly(),
		field.Text("phone").Label("Phone").ReadOnly(),
		field.BelongsTo("car_id", "cars").Label("Car").Display("model").ReadOnly(),
		field.Textarea("message").Label("Question").ReadOnly(),
		field.Section("Follow-up"),
		field.Select("status").Label("Status").Options(inquiryStatuses).Required(),
	}
}

func (Inquiries) Tabs() []admin.Tab {
	return []admin.Tab{
		admin.NewTab("new", "New").Where("status", models.InquiryNew),
		admin.NewTab("answered", "Answered").Where("status", models.InquiryAnswered),
	}
}

func (Inquiries) Filters() []filter.Filter {
	return []filter.Filter{
		filter.Select("status").Label("Status").Options(inquiryStatuses),
		filter.BelongsTo("car_id", "cars").Label("Car"),
		filter.DateRange("created_at").Label("Sent"),
	}
}

func (Inquiries) Actions() []action.Action {
	return []action.Action{
		action.Bulk("answered", "Mark as answered").AlsoRow().Icon("mail").Handle(func(r *web.Request, in action.Input) (action.Result, error) {
			n, err := model.Query[models.Inquiry]().WhereIn("id", in.IDs).Update(r, db.Values{"status": models.InquiryAnswered})
			return action.Message("%d %s marked as answered.", n, plural(n, "question", "questions")), err
		}),
	}
}

// Can: questions come from the site, so the panel never creates one.
func (Inquiries) Can(_ *web.Request, op admin.Op, _ *models.Inquiry) error {
	if op == admin.OpCreate || op == admin.OpImport {
		return auth.Deny("Questions come from the public site.")
	}
	return nil
}

// NotifyStaff puts a new question under every member of staff's bell. The
// public site calls it after it saves the question.
func NotifyStaff(ctx context.Context, q models.Inquiry, car models.Car) error {
	staff, err := model.Query[models.User]().Get(ctx)
	if err != nil {
		return err
	}
	for _, u := range staff {
		n := admin.Notification{
			Title: fmt.Sprintf("%s asks about the %d %s", q.Name, car.Year, car.Model),
			Body:  q.Message,
			URL:   fmt.Sprintf("/admin/r/inquiries/%d", q.ID),
		}
		if err := admin.Notify(ctx, u.ID, n); err != nil {
			return err
		}
	}
	return nil
}
