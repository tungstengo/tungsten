package panel

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/action"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
	"github.com/tungstengo/tungsten/admin/filter"

	"hotel/models"
	"hotel/reviews"
)

// This file is what guests write: reviews after a stay, questions before
// one. Both come from the site; the panel reads and answers them.

var (
	reviewStates = []field.Option{
		{Value: models.ReviewWaiting, Label: "To read"}, {Value: models.ReviewPublished, Label: "On the site"}, {Value: models.ReviewHidden, Label: "Hidden"},
	}
	stars = map[any]string{int64(1): "★☆☆☆☆", int64(2): "★★☆☆☆", int64(3): "★★★☆☆", int64(4): "★★★★☆", int64(5): "★★★★★"}
)

// Reviews are what guests wrote after their stay. The house reads each
// before the site shows it, and may answer under it.
type Reviews struct{ admin.Base[models.Review] }

func (Reviews) Meta() admin.Meta {
	return admin.Meta{Slug: "reviews", Label: "Reviews", Singular: "review", Icon: "star", Group: "Guests' words",
		DefaultSort: "-created_at", Search: []string{"title", "text", "signed"}}
}

func (Reviews) Table() []column.Column {
	return []column.Column{
		column.Badge("rating").Label("Mark").Map(stars).Tones(map[any]string{int64(1): "danger", int64(2): "danger", int64(3): "warning", int64(4): "positive", int64(5): "positive"}).Sortable(),
		column.Text("title").Label("Title").Searchable(),
		column.Text("signed").Label("Signed"),
		column.Badge("state").Label("State").Map(labels(reviewStates)).Tones(map[any]string{
			models.ReviewWaiting: "warning", models.ReviewPublished: "positive", models.ReviewHidden: "neutral",
		}),
		column.Boolean("reply").Label("Answered"),
		column.BelongsTo("reservation_id", "reservations").Label("Stay").Display("reference").HiddenByDefault(),
		column.Text("text").Label("What they wrote").HiddenByDefault(),
		column.Date("created_at").Label("Written").Since().Sortable(),
	}
}

// Form shows the review. The answer is written with "Answer".
func (Reviews) Form() []field.Field {
	return []field.Field{
		field.Section("What the guest wrote").Columns(3),
		field.Text("signed").Label("Signed").ReadOnly(),
		field.Select("rating").Label("Mark").Options(ratingOptions()).ReadOnly(),
		field.BelongsTo("reservation_id", "reservations").Label("Stay").Display("reference").ReadOnly(),
		field.Text("title").Label("Title").ReadOnly(),
		field.Textarea("text").Label("Review").ReadOnly(),
		field.Section("The house's answer"),
		field.Textarea("reply").Label("Answer").ReadOnly(),
	}
}

func ratingOptions() []field.Option {
	out := make([]field.Option, 5)
	for i := range out {
		out[i] = field.Option{Value: int64(i + 1), Label: stars[int64(i+1)]}
	}
	return out
}

func (Reviews) Tabs() []admin.Tab {
	return []admin.Tab{
		admin.NewTab("waiting", "To read").Where("state", models.ReviewWaiting),
		admin.NewTab("published", "On the site").Where("state", models.ReviewPublished),
		admin.NewTab("low", "Three stars or fewer").WhereLe("rating", 3),
		admin.NewTab("hidden", "Hidden").Where("state", models.ReviewHidden),
	}
}

func (Reviews) Filters() []filter.Filter {
	return []filter.Filter{
		filter.Select("rating").Label("Mark").Options(ratingOptions()),
		filter.DateRange("created_at").Label("Written"),
	}
}

func (Reviews) Actions() []action.Action {
	return []action.Action{
		action.Bulk("publish", "Show on the site").AlsoRow().Icon("globe").When("state", models.ReviewWaiting, models.ReviewHidden).Handle(onReviews("On the site.", reviews.Publish)),
		action.Bulk("hide", "Hide").AlsoRow().Icon("lock").When("state", models.ReviewWaiting, models.ReviewPublished).Handle(onReviews("Hidden from the site.", reviews.Hide)),
		action.Row("answer", "Answer").Icon("message").FromRecord().Form(
			field.Text("title").Label("They wrote").ReadOnly(),
			field.Textarea("text").Label("Review").ReadOnly(),
			field.Textarea("reply").Label("Your answer").Max(1500).Help("Shown under the review on the site, signed by the house. Leave empty to take an answer away."),
		).Handle(answer),
	}
}

// onReviews runs fn on the chosen reviews.
func onReviews(done string, fn func(ctx context.Context, ids ...int64) error) action.Handler {
	return func(r *web.Request, in action.Input) (action.Result, error) {
		ids := make([]int64, 0, len(in.IDs))
		for _, id := range in.IDs {
			n, err := strconv.ParseInt(fmt.Sprint(id), 10, 64)
			if err != nil {
				return action.Result{}, err
			}
			ids = append(ids, n)
		}
		return action.Message("%s", done), fn(r, ids...)
	}
}

// Can: a guest's words are theirs. The house answers, shows or hides them;
// it does not write or change them.
func (Reviews) Can(r *web.Request, op admin.Op, _ *models.Review) error {
	switch op {
	case admin.OpCreate, admin.OpImport:
		return auth.Deny("Reviews are written by guests, from their stay's page.")
	case admin.OpDelete:
		return auth.Deny("Hide it instead: the review is kept.")
	case admin.OpUpdate:
		return auth.Deny("A guest's words are theirs. Use “Answer” to reply under them.")
	case admin.OpAction:
		if !runsHouse(r) {
			return auth.Deny("The house's manager answers reviews.")
		}
	}
	return nil
}

func answer(r *web.Request, in action.Input) (action.Result, error) {
	id, err := one(in)
	if err != nil {
		return action.Result{}, err
	}
	if err := reviews.Reply(r, id, in.Values.String("reply")); err != nil {
		return action.Result{}, shown(err)
	}
	if in.Values.String("reply") == "" {
		return action.Message("The answer is taken away."), nil
	}
	return action.Message("Answered. It shows under the review once the review is on the site."), nil
}

// Inquiries are questions sent from a house's page.
type Inquiries struct{ admin.Base[models.Inquiry] }

func (Inquiries) Meta() admin.Meta {
	return admin.Meta{Slug: "inquiries", Label: "Questions", Singular: "question", Icon: "mail", Group: "Guests' words",
		DefaultSort: "-created_at", Search: []string{"name", "email", "message"}}
}

func (Inquiries) Table() []column.Column {
	return []column.Column{
		column.Text("name").Label("From").Searchable(),
		column.Text("email").Label("Email"),
		column.Text("dates").Label("Dates"),
		column.Text("message").Label("Question"),
		column.Badge("state").Label("State").Map(map[any]string{models.InquiryNew: "New", models.InquiryAnswered: "Answered"}).
			Tones(map[any]string{models.InquiryNew: "warning", models.InquiryAnswered: "positive"}),
		column.BelongsTo("user_id", "staff").Label("Answered by").Display("name").HiddenByDefault(),
		column.Date("created_at").Label("Sent").Since().Sortable(),
	}
}

func (Inquiries) Form() []field.Field {
	return []field.Field{
		field.Section("Their question").Columns(3),
		field.Text("name").Label("From").ReadOnly(),
		field.Email("email").Label("Email").ReadOnly(),
		field.Text("dates").Label("Dates").ReadOnly(),
		field.Textarea("message").Label("Question").ReadOnly(),
		field.Section("What you told them"),
		field.Textarea("answer").Label("Answer").ReadOnly(),
	}
}

func (Inquiries) Tabs() []admin.Tab {
	return []admin.Tab{
		admin.NewTab("new", "New").Where("state", models.InquiryNew),
		admin.NewTab("answered", "Answered").Where("state", models.InquiryAnswered),
	}
}

func (Inquiries) Actions() []action.Action {
	return []action.Action{
		action.Row("answered", "Answered").Icon("message-square").When("state", models.InquiryNew).FromRecord().Form(
			field.Textarea("message").Label("Their question").ReadOnly(),
			field.Textarea("answer").Label("What you told them").Required().Max(2000).Help("For whoever reads this next. Write to them by email or phone."),
		).Handle(answered),
		action.Row("book", "Book a room for them").Icon("calendar-check").Handle(bookFor),
	}
}

// Can: questions come from the site. Spam may be deleted.
func (Inquiries) Can(_ *web.Request, op admin.Op, _ *models.Inquiry) error {
	switch op {
	case admin.OpCreate, admin.OpImport:
		return auth.Deny("Questions come from the house's page on the site.")
	case admin.OpUpdate:
		return auth.Deny("Use “Answered” to say what you told them.")
	}
	return nil
}

func answered(r *web.Request, in action.Input) (action.Result, error) {
	id, err := one(in)
	if err != nil {
		return action.Result{}, err
	}
	answer := in.Values.String("answer")
	_, err = model.Query[models.Inquiry]().WhereEq("id", id).Update(r, map[string]any{
		"state": models.InquiryAnswered, "answer": answer, "user_id": me(r), "answered_at": date.Now(r), "updated_at": date.Now(r),
	})
	return action.Message("Marked as answered."), err
}

// bookFor opens "New booking" with their name and email in it.
func bookFor(r *web.Request, in action.Input) (action.Result, error) {
	id, err := one(in)
	if err != nil {
		return action.Result{}, err
	}
	q, err := model.Find[models.Inquiry](r, id)
	if err != nil {
		return action.Result{}, err
	}
	link := url.Values{"action": {"book"}, "action.name": {q.Name}, "action.email": {q.Email}}
	return action.Redirect("/admin/r/reservations?" + link.Encode()), nil
}
