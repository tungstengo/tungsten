package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"hotel/booking"
	"hotel/models"
)

// The resources that hold each house's own rows.
var ofAHouse = []string{"reservations", "guests", "ordered", "seasons", "rate-plans", "offers", "extras", "room-types", "rooms", "dishes", "ways", "payments", "invoices", "cleanings", "faults", "reviews", "inquiries"}

// noForm are the resources that nobody edits by hand.
var noForm = []string{"ordered", "payments", "invoices", "cleanings", "faults"}

func as(t *testing.T, client *laraveltest.Client, email string) *laraveltest.Client {
	t.Helper()
	u, err := model.Query[models.User]().WhereEq("email", email).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return client.ActingAs(&u)
}

func houseCalled(t *testing.T, client *laraveltest.Client, slug string) models.Hotel {
	t.Helper()
	h, err := model.Query[models.Hotel]().WhereEq("slug", slug).First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// table is where a resource's rows are.
func table(resource string) string {
	switch resource {
	case "ordered":
		return "reservation_extras"
	}
	return strings.ReplaceAll(resource, "-", "_")
}

// someID is a row of the house's in the resource's table.
func someID(t *testing.T, client *laraveltest.Client, resource string, house int64) int64 {
	t.Helper()
	ids, err := db.Table(table(resource)).WhereEq("hotel_id", house).OrderBy("id").Limit(1).Pluck[int64](client.Context(), "id")
	if err != nil || len(ids) == 0 {
		t.Fatalf("no %s in house %d: %v", resource, house, err)
	}
	return ids[0]
}

// A manager sees every row of their own house and none of another's: not in
// a list or its count, not by id, not in an export, and can neither change
// nor delete one, or run an action on it.
func TestAManagerSeesOneHouse(t *testing.T) {
	client := newHotel(t)
	mine, other := houseCalled(t, client, "pilot-station"), houseCalled(t, client, "night-press")
	boss := as(t, client, "manager@example.com")
	boss.GetJSON("/admin/api/schema").AssertOK().AssertJSONCount("tenants", 1)
	for _, res := range ofAHouse {
		n, err := db.Table(table(res)).WhereEq("hotel_id", mine.ID).Count(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		before, err := db.Table(table(res)).Count(client.Context())
		if err != nil || before <= n {
			t.Fatalf("%s: %d rows in all and %d here (%v): nothing to keep apart", res, before, n, err)
		}
		boss.GetJSON("/admin/api/r/"+res).AssertOK().AssertJSONPath("total", n)
		theirs := fmt.Sprintf("/admin/api/r/%s/%d", res, someID(t, client, res, other.ID))
		if r := boss.GetJSON(theirs); r.Status != 404 && (r.Status != 405 || !slices.Contains(noForm, res)) {
			t.Errorf("%s: opening a row of another house answers %d", res, r.Status)
		}
		boss.GetJSON(strings.Replace(theirs, "/r/", "/view/", 1)).AssertNotFound()
		if r := boss.PatchJSON(theirs, map[string]any{"name": "Taken over"}); r.Status != 404 && r.Status != 405 {
			t.Errorf("%s: changing a row of another house answers %d", res, r.Status)
		}
		if r := boss.DeleteJSON(theirs); r.Status != 404 && r.Status != 403 && r.Status != 405 {
			t.Errorf("%s: deleting a row of another house answers %d", res, r.Status)
		}
		if after, err := db.Table(table(res)).Count(client.Context()); err != nil || after != before {
			t.Errorf("%s: %d rows are %d now (%v)", res, before, after, err)
		}
	}
	for _, action := range []string{"check_in", "check_out", "cancel", "add_extra", "pay", "refund", "move"} {
		boss.PostJSON("/admin/api/r/reservations/actions/"+action, map[string]any{
			"ids": []any{someID(t, client, "reservations", other.ID)}, "values": map[string]any{"extra_id": someID(t, client, "extras", mine.ID)},
		}).AssertNotFound()
	}
	boss.PostJSON("/admin/api/r/cleanings/actions/finish", map[string]any{"ids": []any{someID(t, client, "cleanings", other.ID)}}).AssertNotFound()
	boss.PostJSON("/admin/api/r/faults/actions/repaired", map[string]any{"ids": []any{someID(t, client, "faults", other.ID)}}).AssertNotFound()
	for _, action := range []string{"publish", "hide", "answer"} {
		boss.PostJSON("/admin/api/r/reviews/actions/"+action, map[string]any{"ids": []any{someID(t, client, "reviews", other.ID)}, "values": map[string]any{"reply": "x"}}).AssertNotFound()
	}
	for _, action := range []string{"answered", "book"} {
		boss.PostJSON("/admin/api/r/inquiries/actions/"+action, map[string]any{"ids": []any{someID(t, client, "inquiries", other.ID)}, "values": map[string]any{"answer": "x"}}).AssertNotFound()
	}
	boss.PostJSON("/admin/api/r/rooms/actions/report", map[string]any{"ids": []any{someID(t, client, "rooms", other.ID)}, "values": map[string]any{"title": "x", "blocks": true}}).AssertNotFound()
	boss.PostJSON("/admin/api/r/faults/actions/report", map[string]any{"values": map[string]any{"title": "x", "blocks": true, "room_id": someID(t, client, "rooms", other.ID)}}).AssertStatus(422)
	// The house itself, by the resource that has no hotel_id.
	boss.GetJSON("/admin/api/r/hotels").AssertOK().AssertJSONPath("total", 1).AssertJSONPath("data.0.name", "The Pilot Station")
	boss.GetJSON(fmt.Sprintf("/admin/api/r/hotels/%d", other.ID)).AssertNotFound()
	boss.PatchJSON(fmt.Sprintf("/admin/api/r/hotels/%d", other.ID), map[string]any{"name": "Mine now"}).AssertNotFound()
	client.AssertDatabaseHas("hotels", db.Values{"id": other.ID, "name": "The Night Press"})
}

// Booking at the desk with a room, a rate or an extra of another house is
// refused by the form, whatever ids are sent.
func TestTheDeskSellsItsOwnRooms(t *testing.T) {
	client := newHotel(t)
	mine, other := houseCalled(t, client, "pilot-station"), houseCalled(t, client, "weather-house")
	desk := as(t, client, "desk@example.com")
	from, to := far(client, 2)
	ask := func(room, rate int64) map[string]any {
		return map[string]any{"values": map[string]any{"room_type_id": room, "rate_plan_id": rate, "guests": 2, "arrival": from.String(), "departure": to.String(),
			"name": "Kim Larsen", "email": "kim@example.com", "source": "phone"}}
	}
	const book = "/admin/api/r/reservations/actions/book"
	room, rate := someID(t, client, "room-types", mine.ID), someID(t, client, "rate-plans", mine.ID)
	desk.PostJSON(book, ask(someID(t, client, "room-types", other.ID), rate)).AssertStatus(422).AssertJSONCount("errors.room_type_id", 1)
	desk.PostJSON(book, ask(room, someID(t, client, "rate-plans", other.ID))).AssertStatus(422).AssertJSONCount("errors.rate_plan_id", 1)
	desk.PostJSON(book, ask(room, rate)).AssertOK()
	res, err := model.Query[models.Reservation]().OrderByDesc("id").First(client.Context())
	if err != nil || res.HotelID != mine.ID {
		t.Fatalf("booked in house %d (%v)", res.HotelID, err)
	}
	desk.PostJSON("/admin/api/r/reservations/actions/add_extra", map[string]any{"ids": []any{res.ID}, "values": map[string]any{"extra_id": someID(t, client, "extras", other.ID)}}).
		AssertStatus(422)
	// The site: a rate of another house in the form, and another's code.
	if _, err := booking.Book(client.Context(), booking.Request{RoomType: mustFind[models.RoomType](t, client, room), Arrival: from, Departure: to, Guests: 1,
		PlanID: someID(t, client, "rate-plans", other.ID), Name: "x", Email: "x@example.com"}); err != booking.ErrPlan {
		t.Errorf("a rate of another house: %v", err)
	}
	if _, err := booking.FindOffer(client.Context(), mine.ID, "LATE"); err != booking.ErrOffer {
		t.Errorf("a code of another house: %v", err)
	}
}

// Houses give out the same code, each its own; within one house a code is
// one offer's.
func TestACodeIsOneOfferInAHouse(t *testing.T) {
	client := newHotel(t)
	house := houseCalled(t, client, "pilot-station")
	boss := as(t, client, "manager@example.com")
	again, err := model.Query[models.Offer]().WhereEq("hotel_id", house.ID).WhereEq("code", "AGAIN").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/admin/api/r/offers/%d", again.ID)
	// The form sends the code along, changed or not.
	boss.PatchJSON(path, map[string]any{"code": "AGAIN", "percent": 12}).AssertOK()
	client.AssertDatabaseHas("offers", db.Values{"id": again.ID, "code": "AGAIN", "percent": 12})
	boss.PatchJSON(path, map[string]any{"code": "SEVEN"}).AssertStatus(422).AssertJSONPath("errors.code.0.rule", "unique")
	client.AssertDatabaseHas("offers", db.Values{"id": again.ID, "code": "AGAIN"})
	late := map[string]any{"name": "Late guests", "code": "LATE", "percent": 5, "first_day": "2030-01-01", "last_day": "2030-02-01", "min_nights": 1, "active": true}
	boss.PostJSON("/admin/api/r/offers", late).AssertCreated()
	client.AssertDatabaseHas("offers", db.Values{"hotel_id": house.ID, "code": "LATE"})
	boss.PostJSON("/admin/api/r/offers", late).AssertStatus(422).AssertJSONPath("errors.code.0.rule", "unique")
}

func mustFind[T any](t *testing.T, client *laraveltest.Client, id int64) T {
	t.Helper()
	m, err := model.Find[T](client.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// The dashboard's own queries keep to the house as well: the same numbers
// counted by hand.
func TestTheDashboardIsTheHouses(t *testing.T) {
	client := newHotel(t)
	today := date.Today(client.Context())
	director := as(t, client, "director@example.com")
	seen := map[string]bool{}
	for _, h := range []string{"pilot-station", "night-press", "weather-house", "candle-barn"} {
		house := houseCalled(t, client, h)
		director.PostJSON("/admin/api/tenant", map[string]any{"id": house.ID}).AssertSuccessful()
		taken, err := db.Table("room_nights").WhereEq("hotel_id", house.ID).WhereEq("night", today).Count(client.Context())
		if err != nil {
			t.Fatal(err)
		}
		director.GetJSON("/admin/api/widgets").AssertOK().AssertJSONPath("widgets.2.label", "Rooms taken tonight").AssertJSONPath("widgets.2.data.value", taken)
		seen[fmt.Sprint(taken)] = true
	}
	if len(seen) < 2 {
		t.Error("every house has as many guests: the test tells nothing apart")
	}
	// All four side by side, for the director alone.
	director.GetJSON("/admin/api/pages/group").AssertOK().AssertJSONCount("blocks.0.rows", 4)
	as(t, client, "manager@example.com").GetJSON("/admin/api/pages/group").AssertForbidden()
}

// Someone who works in two houses has those two to choose from; a house
// they do not work in is refused, and so is a person without any.
func TestWhoWorksWhere(t *testing.T) {
	client := newHotel(t)
	floats := as(t, client, "floats@example.com")
	floats.GetJSON("/admin/api/schema").AssertOK().AssertJSONCount("tenants", 2)
	press, candle := houseCalled(t, client, "night-press"), houseCalled(t, client, "candle-barn")
	floats.PostJSON("/admin/api/tenant", map[string]any{"id": press.ID}).AssertSuccessful()
	floats.GetJSON("/admin/api/r/rooms").AssertOK().AssertJSONPath("total", 42)
	if r := floats.PostJSON("/admin/api/tenant", map[string]any{"id": candle.ID}); r.Status < 400 {
		t.Errorf("a house they do not work in: %d", r.Status)
	}
	floats.GetJSON("/admin/api/r/rooms").AssertOK().AssertJSONPath("total", 42)

	nobody := models.User{Name: "New", Email: "new@example.com", Password: "x", Role: models.Manager}
	if err := model.Create(client.Context(), &nobody); err != nil {
		t.Fatal(err)
	}
	client.ActingAs(&nobody).GetJSON("/admin/api/r/rooms").AssertForbidden()
}

// What each role reaches, and what it does not.
func TestTheRoles(t *testing.T) {
	client := newHotel(t)
	house := houseCalled(t, client, "pilot-station")
	for email, can := range map[string]map[string]int{
		"desk@example.com":     {"reservations": 200, "guests": 200, "rooms": 200, "reviews": 200, "inquiries": 200, "seasons": 403, "offers": 403, "hotels": 403, "staff": 403, "houses": 403},
		"rooms@example.com":    {"rooms": 200, "cleanings": 200, "faults": 200, "payments": 403, "invoices": 403, "reservations": 403, "guests": 403, "ordered": 403, "seasons": 403, "staff": 403, "reviews": 403, "inquiries": 403},
		"manager@example.com":  {"reservations": 200, "seasons": 200, "offers": 200, "hotels": 200, "staff": 403, "houses": 403},
		"director@example.com": {"reservations": 200, "seasons": 200, "staff": 200, "houses": 200},
	} {
		who := as(t, client, email)
		for res, status := range can {
			if r := who.GetJSON("/admin/api/r/" + res); r.Status != status {
				t.Errorf("%s opens %s: %d, want %d", email, res, r.Status, status)
			}
		}
	}
	// The desk cannot set a price, nor housekeeping sell a room.
	desk, rooms := as(t, client, "desk@example.com"), as(t, client, "rooms@example.com")
	desk.PatchJSON(fmt.Sprintf("/admin/api/r/room-types/%d", someID(t, client, "room-types", house.ID)), map[string]any{"price": "1.00"}).AssertForbidden()
	rooms.PostJSON("/admin/api/r/reservations/actions/book", map[string]any{"values": map[string]any{}}).AssertForbidden()
	// Housekeeping's dashboard has the rooms and no money.
	if body := rooms.GetJSON("/admin/api/widgets").AssertOK().Body; strings.Contains(body, "Room revenue") || strings.Contains(body, "Arriving") || !strings.Contains(body, "Rooms taken tonight") {
		t.Errorf("housekeeping's dashboard: %s", body)
	}
	// Nobody gives themselves a role.
	manager := as(t, client, "manager@example.com")
	me, err := model.Query[models.User]().WhereEq("email", "manager@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	manager.PatchJSON(fmt.Sprintf("/admin/api/r/staff/%d", me.ID), map[string]any{"role": "director"}).AssertForbidden()
	client.AssertDatabaseHas("users", db.Values{"id": me.ID, "role": models.Manager})
	// Not even when the Roles page, by mistake, gives managers the staff.
	for _, op := range []string{"view", "update"} {
		if err := db.Table("admin_permissions").Insert(client.Context(), db.Values{"role": models.Manager, "resource": "staff", "op": op}); err != nil {
			t.Fatal(err)
		}
	}
	manager.GetJSON("/admin/api/r/staff").AssertForbidden()
	manager.PatchJSON(fmt.Sprintf("/admin/api/r/staff/%d", me.ID), map[string]any{"role": "director"}).AssertForbidden()
}

// The director puts someone to work in a house, and they are in.
func TestTheDirectorHires(t *testing.T) {
	client := newHotel(t)
	barn := houseCalled(t, client, "candle-barn")
	as(t, client, "director@example.com").PostJSON("/admin/api/r/staff", map[string]any{
		"name": "Nia Osei", "email": "nia@example.com", "password": "a long password", "role": models.Desk, "houses": []any{fmt.Sprint(barn.ID)},
	}).AssertCreated()
	as(t, client, "nia@example.com").GetJSON("/admin/api/r/rooms").AssertOK().AssertJSONPath("total", 18)
}

// The site: each house has its own page and rooms, and an address that
// crosses two houses finds nothing.
func TestTheHousesOnTheSite(t *testing.T) {
	client := newHotel(t)
	home := client.Get("/").AssertOK()
	for slug, room := range map[string]string{"pilot-station": "sea-room", "night-press": "proof-room", "weather-house": "under-the-roof", "candle-barn": "hay-loft"} {
		h := houseCalled(t, client, slug)
		home.AssertSee(h.Night).AssertSee("/houses/" + slug)
		client.Get("/houses/" + slug).AssertOK().AssertSee(h.Intro[:30]).AssertSee("/houses/" + slug + "/rooms/" + room).AssertSee("t-" + h.Theme)
		client.Get("/houses/" + slug + "/rooms/" + room).AssertOK().AssertSee("Book this room")
	}
	client.Get("/houses/pilot-station/rooms/hay-loft").AssertNotFound()
	client.Get("/houses/nowhere").AssertNotFound()
	client.Get("/houses/nowhere/rooms").AssertNotFound()
	from, to := far(client, 2)
	client.Get("/rooms" + asked(from, to)).AssertOK().AssertSee("The Hay Loft").AssertSee("The Press Hall").AssertSee("Observer")
}
