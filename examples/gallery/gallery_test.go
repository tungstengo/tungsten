package main

import (
	"fmt"
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"gallery/models"
)

// newGallery is the whole app on the seeded lot, in memory.
func newGallery(t *testing.T) *laraveltest.Client {
	t.Helper()
	// Photos for a few cars only: making every car's thumbnails is most of
	// a full seed's time.
	t.Setenv("SEED_PHOTOS", "few")
	return laraveltest.New(t, Options(),
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:", "APP_KEY": "base64:MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY="}),
		laraveltest.FakeDisk("public"), laraveltest.RefreshDatabase, laraveltest.SeedOnce())
}

func dealer(t *testing.T, client *laraveltest.Client) *laraveltest.Client {
	t.Helper()
	u, err := model.Query[models.User]().WhereEq("email", "dealer@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return client.ActingAs(&u)
}

// car finds a seeded car on the site with the status.
func car(t *testing.T, client *laraveltest.Client, status string) models.Car {
	t.Helper()
	c, err := model.Query[models.Car]().WhereEq("status", status).WhereEq("published", true).OrderBy("id").First(client.Context())
	if err != nil {
		t.Fatalf("no %s car in the seed: %v", status, err)
	}
	return c
}

func TestTheSiteListsPublishedCarsOnly(t *testing.T) {
	client := newGallery(t)
	draft, err := model.Query[models.Car]().WhereEq("published", false).First(client.Context())
	if err != nil {
		t.Fatal("the seed has no car off the site")
	}
	sold := car(t, client, models.Sold)

	client.Get("/").AssertOK().
		AssertSee("Used cars, checked and guaranteed").
		AssertSee("/cars/" + sold.Slug).AssertSee("Sold").
		AssertDontSee("/cars/" + draft.Slug)
	client.Get("/cars/" + draft.Slug).AssertNotFound()
	client.Get("/cars/no-such-car").AssertNotFound()
}

func TestFiltersNarrowTheList(t *testing.T) {
	client := newGallery(t)
	electric := car(t, client, models.Available)
	if _, err := model.Query[models.Car]().WhereEq("id", electric.ID).Update(client.Context(), db.Values{"fuel": "Electric"}); err != nil {
		t.Fatal(err)
	}
	diesel, err := model.Query[models.Car]().WhereEq("fuel", "Diesel").WhereEq("published", true).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	client.Get("/?fuel=Electric").AssertOK().AssertSee("/cars/" + electric.Slug).AssertDontSee("/cars/" + diesel.Slug)
	// A filter that does not parse is left out rather than failing the page.
	client.Get("/?max=lots&make=x").AssertOK().AssertSee("/cars/" + diesel.Slug)
}

func TestACarsPage(t *testing.T) {
	client := newGallery(t)
	c := car(t, client, models.Available)
	client.Get("/cars/" + c.Slug).AssertOK().
		AssertSee(c.Model).AssertSee("Ask about this car").AssertSee(`name="_token"`)
	client.Get("/cars/" + car(t, client, models.Sold).Slug).AssertOK().
		AssertSee("This car has been sold.").AssertDontSee("Ask about this car")
}

func TestAQuestionReachesTheStaff(t *testing.T) {
	client := newGallery(t)
	c := car(t, client, models.Available)
	page := "/cars/" + c.Slug

	// Without an email address, the visitor is sent back with the error.
	client.From(page).Post(page+"/questions", url.Values{"name": {"Kim"}, "message": {"Still for sale?"}}).
		AssertRedirect(page).AssertInvalid("email")
	client.AssertDatabaseMissing("inquiries", db.Values{"name": "Kim"})

	client.From(page).Post(page+"/questions", url.Values{
		"name": {"Kim"}, "email": {"kim@example.com"}, "message": {"Still for sale?"},
	}).AssertRedirect(page).AssertSessionHas("status", "Thank you. We will answer within a working day.")
	client.AssertDatabaseHas("inquiries", db.Values{"car_id": c.ID, "email": "kim@example.com", "status": models.InquiryNew})

	// Every member of staff has it under the bell.
	dealer(t, client).GetJSON("/admin/api/notifications").AssertOK().
		AssertJSONPath("data.0.title", "Kim asks about the "+strconv.FormatInt(c.Year, 10)+" "+c.Model)

	// A sold car takes no more questions.
	sold := "/cars/" + car(t, client, models.Sold).Slug
	client.From(sold).Post(sold+"/questions", url.Values{"name": {"Kim"}, "email": {"kim@example.com"}, "message": {"?"}}).
		AssertRedirect(sold).AssertInvalid("message")
}

func TestThePanel(t *testing.T) {
	client := newGallery(t)
	client.Get("/admin").AssertRedirect("/admin/login?next=%2Fadmin")

	staff := dealer(t, client)
	staff.GetJSON("/admin/api/widgets").AssertOK().AssertJSONPath("widgets.0.label", "Cars for sale")
	staff.GetJSON("/admin/api/r/cars?tab=for_sale").AssertOK()

	// Marking a car sold records when, which the dashboard counts by.
	c := car(t, client, models.Available)
	staff.PostJSON("/admin/api/r/cars/actions/sold", map[string]any{"ids": []any{c.ID}}).AssertOK()
	sold, err := model.Find[models.Car](client.Context(), c.ID)
	if err != nil || sold.Status != models.Sold || sold.SoldAt == nil {
		t.Fatalf("after Mark as sold: %+v, %v", sold, err)
	}

	// Questions come from the site, never from the panel.
	staff.PostJSON("/admin/api/r/inquiries", map[string]any{"name": "x"}).AssertForbidden()
}

// The hosted demo (DEMO=true) says above every page that visitors share
// the content; the app itself says nothing of the kind.
func TestTheDemoStrip(t *testing.T) {
	client := newGallery(t)
	client.Get("/").AssertOK().AssertDontSee("A public demo of")
	t.Setenv("DEMO", "true")
	client.Get("/").AssertOK().AssertSee("A public demo of").AssertSee("resets every hour")
	client.Get("/cars/" + car(t, client, models.Available).Slug).AssertOK().AssertSee("A public demo of")
}

// A visitor sends three questions a minute, and on IPv6 a new address in the
// same network, which one connection has whole, does not make a new visitor.
func TestQuestionsAreLimitedPerVisitor(t *testing.T) {
	client := newGallery(t).Freeze()
	page := "/cars/" + car(t, client, models.Available).Slug
	ask := func(ip string) *webtest.Response {
		return client.WithIP(ip).From(page).Post(page+"/questions", url.Values{"name": {"Kim"}, "email": {"kim@example.com"}, "message": {"Still for sale?"}})
	}
	for i := range 3 {
		ask(fmt.Sprintf("2001:db8:0:1::%x", i+1)).AssertRedirect(page).AssertValid()
	}
	ask("2001:db8:0:1::4").AssertRedirect(page).AssertInvalidMessage("message", "several questions")
	ask("2001:db8:0:2::1").AssertRedirect(page).AssertValid()
}
