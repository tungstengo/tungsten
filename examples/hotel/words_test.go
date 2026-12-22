package main

import (
	"fmt"
	"net/url"
	"strings"
	"sync"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"hotel/booking"
	"hotel/models"
	"hotel/reviews"
)

// unreviewed is a stay of the house in this state that has no review yet.
func unreviewed(t *testing.T, client *laraveltest.Client, house int64, status string) models.Reservation {
	t.Helper()
	res, err := model.Query[models.Reservation]().WhereEq("hotel_id", house).WhereEq("status", status).
		WhereRaw("NOT EXISTS (SELECT 1 FROM reviews WHERE reviews.reservation_id = reservations.id)").OrderByDesc("departure").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return res
}

var written = url.Values{"rating": {"4"}, "title": {"The foghorn sang us to sleep"}, "text": {"Two nights by the harbour and a soup we still talk about."}, "signed": {"Kim"}}

// A guest writes about the stay once it is over, once, and the site shows it
// only when the house has read it. Its answer shows under it.
func TestAGuestWritesAfterTheStay(t *testing.T) {
	client := newHotel(t)
	ctx := client.Context()
	house := houseCalled(t, client, "pilot-station")

	coming := unreviewed(t, client, house.ID, models.Confirmed)
	client.Get("/stay/" + coming.Token).AssertOK().AssertDontSee("How was it?")
	client.From("/stay/"+coming.Token).Post("/stay/"+coming.Token+"/review", written).AssertRedirect("/stay/" + coming.Token).AssertInvalid("review")
	client.AssertDatabaseMissing("reviews", db.Values{"reservation_id": coming.ID})

	left := unreviewed(t, client, house.ID, models.Departed)
	page := "/stay/" + left.Token
	client.Get(page).AssertOK().AssertSee("How was it?")
	bad := url.Values{"rating": {"9"}, "title": {""}, "text": {"Short."}, "signed": {"Kim"}}
	client.From(page).Post(page+"/review", bad).AssertRedirect(page).AssertInvalid("rating", "title", "text")
	client.From(page).Post(page+"/review", written).AssertRedirect(page + "#review")
	client.Get(page).AssertOK().AssertDontSee("How was it?").AssertSee("The foghorn sang us to sleep").AssertSee("reads every review")
	client.From(page).Post(page+"/review", written).AssertRedirect(page).AssertInvalid("review")
	n, err := db.Table("reviews").WhereEq("reservation_id", left.ID).Count(ctx)
	if err != nil || n != 1 {
		t.Fatalf("%d reviews of the stay (%v), want 1", n, err)
	}
	review, err := model.Query[models.Review]().WhereEq("reservation_id", left.ID).First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if review.State != models.ReviewWaiting || review.Rating != 4 || review.HotelID != house.ID {
		t.Fatalf("the review is kept as %+v", review)
	}
	client.Get("/houses/pilot-station").AssertOK().AssertDontSee("The foghorn sang us to sleep")

	// The desk reads it; the manager shows it and answers.
	desk, boss := as(t, client, "desk@example.com"), as(t, client, "manager@example.com")
	desk.GetJSON(fmt.Sprintf("/admin/api/view/reviews/%d", review.ID)).AssertOK()
	press(desk, "reviews", "publish", review.ID, nil).AssertForbidden()
	press(desk, "reviews", "answer", review.ID, map[string]any{"reply": "Thank you."}).AssertForbidden()
	// Not even when the Roles page, by mistake, lets the desk run them.
	if err := db.Table("admin_permissions").Insert(ctx, db.Values{"role": models.Desk, "resource": "reviews", "op": "action"}); err != nil {
		t.Fatal(err)
	}
	press(desk, "reviews", "publish", review.ID, nil).AssertForbidden().AssertSee("manager answers")
	boss.PatchJSON(fmt.Sprintf("/admin/api/r/reviews/%d", review.ID), map[string]any{"text": "It was perfect."}).AssertForbidden()
	boss.DeleteJSON(fmt.Sprintf("/admin/api/r/reviews/%d", review.ID)).AssertForbidden()
	// The answer's form shows the review, and later the answer given.
	values := fmt.Sprintf("/admin/api/r/reviews/actions/answer/values/%d", review.ID)
	boss.GetJSON(values).AssertOK().AssertJSONPath("values.title", "The foghorn sang us to sleep").AssertJSONPath("values.reply", nil)
	desk.GetJSON(values).AssertForbidden()
	as(t, client, "press@example.com").GetJSON(values).AssertNotFound()
	press(boss, "reviews", "answer", review.ID, map[string]any{"reply": "Thank you, Kim. We will tell the cook.", "text": "Changed by the house"}).AssertOK()
	boss.GetJSON(values).AssertOK().AssertJSONPath("values.reply", "Thank you, Kim. We will tell the cook.").AssertJSONPath("values.text", written.Get("text"))
	press(boss, "reviews", "publish", review.ID, nil).AssertOK()
	client.Get("/houses/pilot-station").AssertOK().AssertSee("The foghorn sang us to sleep").AssertSee("We will tell the cook.")
	client.Get(page).AssertOK().AssertSee("the house's page")

	// Hidden, it leaves the site and is kept; shown again, it keeps its day.
	first, err := model.Find[models.Review](ctx, review.ID)
	if err != nil {
		t.Fatal(err)
	}
	press(boss, "reviews", "hide", review.ID, nil).AssertOK()
	client.Get("/houses/pilot-station").AssertOK().AssertDontSee("The foghorn sang us to sleep")
	press(boss, "reviews", "publish", review.ID, nil).AssertOK()
	again, err := model.Find[models.Review](ctx, review.ID)
	if err != nil {
		t.Fatal(err)
	}
	if first.PublishedAt == nil || again.PublishedAt == nil || !first.PublishedAt.Equal(*again.PublishedAt) {
		t.Errorf("shown on %v, then on %v", first.PublishedAt, again.PublishedAt)
	}
	// Another house's manager cannot reach it.
	other := as(t, client, "press@example.com")
	press(other, "reviews", "hide", review.ID, nil).AssertNotFound()
	client.AssertDatabaseHas("reviews", db.Values{"id": review.ID, "state": models.ReviewPublished})
}

// The house's mark is the average of what is shown, and nothing else.
func TestTheHousesMark(t *testing.T) {
	client := newHotel(t)
	ctx := client.Context()
	house := houseCalled(t, client, "weather-house")
	shown, mark, err := reviews.Shown(ctx, house.ID, 6)
	if err != nil {
		t.Fatal(err)
	}
	type sum struct {
		N   int64 `db:"n"`
		Sum int64 `db:"s"`
	}
	rows, err := db.Table("reviews").WhereEq("hotel_id", house.ID).WhereEq("state", models.ReviewPublished).SelectRaw("count(*) as n, sum(rating) as s").Get[sum](ctx)
	if err != nil || len(rows) != 1 || rows[0].N == 0 {
		t.Fatalf("published reviews: %v, %v", rows, err)
	}
	if want := float64(rows[0].Sum) / float64(rows[0].N); mark.Count != rows[0].N || mark.Average < want-0.05 || mark.Average > want+0.05 {
		t.Errorf("mark %+v, want %d reviews averaging %.2f", mark, rows[0].N, want)
	}
	if len(shown) != 6 {
		t.Fatalf("%d reviews shown, want 6", len(shown))
	}
	for i, r := range shown {
		if r.State != models.ReviewPublished || r.HotelID != house.ID || i > 0 && r.PublishedAt.After(*shown[i-1].PublishedAt) {
			t.Errorf("shown %d: %+v", i, r)
		}
	}
	// What the house has not shown, or has hidden, is not on its page.
	for i, state := range []string{models.ReviewWaiting, models.ReviewHidden} {
		left := unreviewed(t, client, house.ID, models.Departed)
		r := models.Review{HotelID: house.ID, ReservationID: left.ID, Signed: "Kim", Rating: 1, Title: fmt.Sprintf("Not for the page %d", i), Text: "Words the house has not let out.", State: state}
		if err := model.Create(ctx, &r); err != nil {
			t.Fatal(err)
		}
	}
	client.Get("/houses/weather-house").AssertOK().AssertSee(fmt.Sprintf("%.1f", mark.Average)).AssertDontSee("Not for the page")
	if _, again, err := reviews.Shown(ctx, house.ID, 6); err != nil || again != mark {
		t.Errorf("the mark moved to %+v (%v) with reviews that are not shown", again, err)
	}
}

// Two sends of one review at once keep one.
func TestOneReviewAStay(t *testing.T) {
	client := newHotel(t)
	ctx := client.Context()
	left := unreviewed(t, client, houseCalled(t, client, "night-press").ID, models.Departed)
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = reviews.Write(ctx, left, reviews.Words{Signed: "Kim", Rating: 5, Title: "Ink", Text: "Ink on the walls, and a quiet night."})
		})
	}
	wg.Wait()
	kept := 0
	for _, err := range errs {
		switch err {
		case nil:
			kept++
		case reviews.ErrWritten:
		default:
			t.Errorf("a send failed: %v", err)
		}
	}
	n, err := db.Table("reviews").WhereEq("reservation_id", left.ID).Count(ctx)
	if kept != 1 || err != nil || n != 1 {
		t.Errorf("%d sends kept, %d rows (%v), want 1", kept, n, err)
	}
	// A year on, it is too late.
	old := unreviewed(t, client, left.HotelID, models.Departed)
	old.Departure = date.Today(ctx).AddDays(-reviews.Window - 1)
	if _, err := reviews.Write(ctx, old, reviews.Words{Signed: "Kim", Rating: 5, Title: "Late", Text: "A year and a day after."}); err != reviews.ErrTooLate {
		t.Errorf("a review a year late: %v", err)
	}
}

// A question from a house's page reaches that house's desk, which books a
// room for whoever asked.
func TestAQuestionReachesTheDesk(t *testing.T) {
	client := newHotel(t)
	house := houseCalled(t, client, "pilot-station")
	page := "/houses/pilot-station"
	client.From(page).Post(page+"/ask", url.Values{"name": {"Ada Byrne"}, "email": {"not an email"}, "message": {"Hi"}}).
		AssertRedirect(page).AssertInvalid("email", "message")
	client.From(page).Post(page+"/ask", url.Values{"name": {"Ada Byrne"}, "email": {"ada@example.com"}, "dates": {"A week in June"}, "message": {"Can we bring a dog?"}}).
		AssertRedirect(page+"#ask").AssertSessionHas("asked", "Ada Byrne")
	q, err := model.Query[models.Inquiry]().WhereEq("email", "ada@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if q.HotelID != house.ID || q.State != models.InquiryNew {
		t.Fatalf("the question is kept as %+v", q)
	}
	desk := as(t, client, "desk@example.com")
	desk.GetJSON("/admin/api/r/inquiries?tab=new").AssertOK().AssertSee("ada@example.com")
	as(t, client, "press@example.com").GetJSON("/admin/api/r/inquiries").AssertOK().AssertDontSee("ada@example.com")
	desk.PatchJSON(fmt.Sprintf("/admin/api/r/inquiries/%d", q.ID), map[string]any{"message": "Changed"}).AssertForbidden()
	press(desk, "inquiries", "answered", q.ID, map[string]any{}).AssertStatus(422)
	press(desk, "inquiries", "answered", q.ID, map[string]any{"answer": "Yes, dogs are welcome."}).AssertOK()
	client.AssertDatabaseHas("inquiries", db.Values{"id": q.ID, "state": models.InquiryAnswered, "answer": "Yes, dogs are welcome."})
	press(desk, "inquiries", "book", q.ID, nil).AssertOK().AssertJSONPathWhere[string]("redirect", func(s string) bool {
		return strings.HasPrefix(s, "/admin/r/reservations?") && strings.Contains(s, "action=book") && strings.Contains(s, "action.email=ada%40example.com")
	})
}

// The forms of the site count a visitor, not an address: on IPv6 one
// connection has a whole network of those.
func TestTheFormsAreLimitedPerVisitor(t *testing.T) {
	client := newHotel(t).Freeze()
	from := func(network, i int) *laraveltest.Client {
		return client.WithIP(fmt.Sprintf("2001:db8:0:%x::%x", network, i+1))
	}
	house := "/houses/pilot-station"
	question := url.Values{"name": {"Ada Byrne"}, "email": {"ada@example.com"}, "message": {"Can we bring a dog?"}}
	for i := range 3 {
		from(1, i).From(house).Post(house+"/ask", question).AssertRedirect(house + "#ask").AssertValid()
	}
	from(1, 3).From(house).Post(house+"/ask", question).AssertInvalidMessage("ask", "several")
	from(2, 0).From(house).Post(house+"/ask", question).AssertValid()

	// A review counts with the questions.
	stay := "/stay/" + unreviewed(t, client, houseCalled(t, client, "pilot-station").ID, models.Departed).Token
	from(1, 4).From(stay).Post(stay+"/review", written).AssertInvalidMessage("review", "several")
	from(3, 0).From(stay).Post(stay+"/review", written).AssertValid()

	// Five tries at a booking, here for dates that make no stay.
	room := house + "/rooms/pilots-suite"
	arrival, departure := far(client, 3)
	page := room + asked(arrival, departure)
	wrong := form(t, client, page, url.Values{"departure": {arrival.String()}})
	for i := range 5 {
		from(4, i).From(page).Post(room+"/book", wrong).AssertInvalidMessage("stay", booking.ErrDates.Error())
	}
	from(4, 5).From(page).Post(room+"/book", form(t, client, page, nil)).AssertInvalidMessage("stay", "several times")
	from(5, 0).From(page).Post(room+"/book", form(t, client, page, nil)).AssertOK().AssertSee("The room is yours")
}
