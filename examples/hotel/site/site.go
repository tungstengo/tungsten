// Package site is the hotels' public site: the four houses, their rooms
// with what is free on the guest's dates, booking, and a page for each
// stay. It reads what the panel writes and sells through the same booking
// package.
package site

import (
	"cmp"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"

	"hotel/booking"
	"hotel/models"
	"hotel/reviews"
)

//go:embed views assets
var files embed.FS

// Views are the site's templates, for laravel.Options.Views.
var Views = must(fs.Sub(files, "views"))

var assets = must(fs.Sub(files, "assets"))

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// Funcs are what the views call besides the framework's own.
func Funcs() template.FuncMap {
	return template.FuncMap{"asset": asset, "euros": euros, "paragraphs": paragraphs, "plural": plural, "stars": starsOf,
		// demo is true on the hosted demo, where a strip above every page
		// says that visitors share it and it resets.
		"demo": func() bool { return os.Getenv("DEMO") == "true" }}
}

// version changes when any of the site's files does, so browsers may keep
// a file for good at its address.
var version = func() string {
	sum := sha256.New()
	must(0, fs.WalkDir(assets, ".", func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			sum.Write(must(fs.ReadFile(assets, path)))
		}
		return err
	}))
	return hex.EncodeToString(sum.Sum(nil))[:10]
}()

func asset(name string) string { return "/assets/" + name + "?v=" + version }

// Routes are the site's pages.
func Routes(route *routing.Router, _ *config.Config) {
	serve := http.StripPrefix("/assets/", http.FileServerFS(assets))
	route.Handle("/assets/{file}", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("v") == version {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		serve.ServeHTTP(w, r)
	}))
	route.Get("/", home).Name("home")
	route.Get("/rooms", rooms).Name("rooms")
	route.Get("/houses/{house}", house).Name("house")
	route.Get("/houses/{house}/rooms", rooms).Name("house.rooms")
	route.Get("/houses/{house}/rooms/{slug}", room).Name("rooms.show")
	route.Post("/houses/{house}/rooms/{slug}/book", book).Name("rooms.book")
	route.Get("/stay/{token}", stay).Name("stay")
	route.Post("/stay/{token}/cancel", cancel).Name("stay.cancel")
	route.Post("/stay/{token}/review", review).Name("stay.review")
	route.Post("/houses/{house}/ask", ask).Name("house.ask")
}

// search is the stay a visitor has in mind, carried from page to page in
// the address.
type search struct {
	Arrival, Departure date.Date
	Guests             int64
	// What a room's own page asks besides.
	Plan   int64
	Extras []int64
	Code   string
	// Asked is whether the visitor chose the dates; otherwise they are only
	// the form's suggestion.
	Asked bool
	// Problem says what is wrong with the dates.
	Problem string
	First   date.Date // the first day a stay may begin
	Last    date.Date
	// House is the address of the house whose rooms the form looks for, ""
	// for all of them.
	House string
}

// Action is where the form looks.
func (s search) Action() string {
	if s.House == "" {
		return "/rooms"
	}
	return "/houses/" + s.House + "/rooms"
}

func (s search) Nights() int { return s.Arrival.DaysUntil(s.Departure) }

// Dates is the stay as people say it: "26 to 29 December".
func (s search) Dates() string {
	from := "2 January"
	if s.Arrival.Month == s.Departure.Month {
		from = "2"
	}
	return s.Arrival.Format(from) + " to " + s.Departure.Format("2 January")
}

// Query is the search as an address's query, with its question mark.
func (s search) Query() string {
	if !s.Asked {
		return ""
	}
	return "?" + url.Values{"arrival": {s.Arrival.String()}, "departure": {s.Departure.String()}, "guests": {strconv.FormatInt(s.Guests, 10)}}.Encode()
}

// GuestChoices are the numbers of guests the form offers.
func (s search) GuestChoices() []int64 { return []int64{1, 2, 3} }

// searchFrom reads the search. Dates that do not parse count as not asked.
func searchFrom(r *web.Request) search {
	today := date.Today(r)
	s := search{Arrival: today.AddDays(1), Departure: today.AddDays(3), Guests: 2, First: today, Last: today.AddDays(booking.DaysAhead), House: r.PathValue("house")}
	q := r.URL.Query()
	if n, err := strconv.ParseInt(q.Get("guests"), 10, 64); err == nil && n >= 1 && n <= 3 {
		s.Guests = n
	}
	s.Plan, _ = strconv.ParseInt(q.Get("plan"), 10, 64)
	for _, v := range q["extras"] {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && !slices.Contains(s.Extras, id) {
			s.Extras = append(s.Extras, id)
		}
	}
	if code := strings.ToUpper(strings.TrimSpace(q.Get("code"))); len(code) <= 20 {
		s.Code = code
	}
	arrival, err1 := date.Parse(q.Get("arrival"))
	departure, err2 := date.Parse(q.Get("departure"))
	if err1 != nil || err2 != nil {
		return s
	}
	if err := booking.CheckStay(r, arrival, departure); err != nil {
		s.Problem = err.Error()
		return s
	}
	s.Arrival, s.Departure, s.Asked = arrival, departure, true
	return s
}

// offer is a room type as the site shows it.
type offer struct {
	models.RoomType
	House  string // its house's address
	Photos []admin.MediaItem
	Has    []string
	From   int64 // the lowest price of a night
	Free   int   // rooms free on the asked dates
	Price  booking.Price
	Why    string // why it cannot be booked as asked, apart from being taken
}

// Open tells whether the room can be booked as asked.
func (o offer) Open() bool { return o.Why == "" && o.Free > 0 }

func (o offer) Cover() admin.MediaItem {
	if len(o.Photos) == 0 {
		return admin.MediaItem{}
	}
	return o.Photos[0]
}

// Cap is the number of guests asked for, or as many as the room sleeps.
func (o offer) Cap(guests int64) int64 { return min(guests, o.Sleeps) }

// URL is the room's page.
func (o offer) URL() string { return "/houses/" + o.House + "/rooms/" + o.Slug }

// allHouses are the houses in their order.
func allHouses(r *web.Request) ([]models.Hotel, error) {
	return model.Query[models.Hotel]().OrderBy("position").Get(r)
}

// page is what every page of the site is given: the houses for the menu and
// the foot of the page, and the house it is about, if it is about one.
func page(r *web.Request, house *models.Hotel, also map[string]any) (map[string]any, error) {
	all, err := allHouses(r)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"Houses": all, "House": house, "Theme": "group"}
	if house != nil {
		out["Theme"] = house.Theme
	}
	maps.Copy(out, also)
	return out, nil
}

func view(r *web.Request, name string, house *models.Hotel, also map[string]any) *web.Response {
	data, err := page(r, house, also)
	if err != nil {
		return web.Fail(err)
	}
	return web.View(name, data)
}

// houseOf finds the house in the address, or answers 404.
func houseOf(r *web.Request) (*models.Hotel, *web.Response) {
	h, err := model.Query[models.Hotel]().WhereEq("slug", r.PathValue("house")).First(r)
	if err != nil {
		return nil, web.Fail(err)
	}
	return &h, nil
}

// offers are a house's published room types, with what is free when the
// visitor has asked for dates.
func offers(r *web.Request, s search, hotel models.Hotel, slug string) ([]offer, error) {
	rates, err := booking.LoadRates(r, hotel.ID)
	if err != nil {
		return nil, err
	}
	q := model.Query[models.RoomType]().WhereEq("hotel_id", hotel.ID).WhereEq("published", true).OrderBy("position")
	if slug != "" {
		q = q.WhereEq("slug", slug)
	}
	types, err := q.Get(r)
	if err != nil || len(types) == 0 {
		return nil, err
	}
	ids := make([]int64, len(types))
	for i, t := range types {
		ids[i] = t.ID
	}
	photos, err := admin.MediaOfMany(r, "room-types", ids, "photos")
	if err != nil {
		return nil, err
	}
	type has struct {
		RoomTypeID int64  `db:"room_type_id"`
		Name       string `db:"name"`
	}
	rows, err := db.Table("amenity_room_type").Join("amenities", "amenities.id", "=", "amenity_room_type.amenity_id").
		WhereIn("room_type_id", ids).OrderBy("amenities.name").Select("room_type_id", "amenities.name").Get[has](r)
	if err != nil {
		return nil, err
	}
	names := map[int64][]string{}
	for _, row := range rows {
		names[row.RoomTypeID] = append(names[row.RoomTypeID], row.Name)
	}
	out := make([]offer, len(types))
	for i, t := range types {
		out[i] = offer{RoomType: t, House: hotel.Slug, Photos: photos[strconv.FormatInt(t.ID, 10)], Has: names[t.ID], From: rates.From(t)}
		if !s.Asked {
			continue
		}
		if out[i].Free, err = booking.Free(r, t.ID, s.Arrival, s.Departure); err != nil {
			return nil, err
		}
		if s.Guests > t.Sleeps {
			out[i].Why = fmt.Sprintf("Sleeps %d at most", t.Sleeps)
			continue
		}
		out[i].Price, err = rates.PriceOf(booking.Request{RoomType: t, Arrival: s.Arrival, Departure: s.Departure, Guests: s.Guests}, nil)
		if out[i].Why, err = refused(err); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// refused splits a refusal, whose words are for the guest, from a failure.
func refused(err error) (string, error) {
	var refusal booking.Refusal
	if errors.As(err, &refusal) {
		return refusal.Error(), nil
	}
	return "", err
}

// choice is a rate or an extra as the room's page offers it.
type choice struct {
	ID            int64
	Name, Summary string
	Cost          int64
	Per           string
	Picked        bool
}

// quote is what the room's page shows for the stay in the address: what
// can be chosen, and the total of what is.
type quote struct {
	Plans, Extras []choice
	Price         booking.Price
	Problem       string // why it cannot be booked
	CodeProblem   string
}

var perWords = map[string]string{models.PerStay: "once", models.PerNight: "a night", models.PerGuest: "a guest", models.PerGuestNight: "a guest, a night"}

func quoteFor(r *web.Request, s search, o offer) (quote, error) {
	rates, err := booking.LoadRates(r, o.HotelID)
	if err != nil {
		return quote{}, err
	}
	req := booking.Request{RoomType: o.RoomType, Arrival: s.Arrival, Departure: s.Departure, Guests: o.Cap(s.Guests), PlanID: s.Plan, ExtraIDs: s.Extras}
	var q quote
	code, err := booking.FindOffer(r, o.HotelID, s.Code)
	if q.CodeProblem, err = refused(err); err != nil {
		return q, err
	}
	q.Price, err = rates.PriceOf(req, code)
	if q.Problem, err = refused(err); err != nil {
		return q, err
	}
	if q.Problem != "" && code != nil { // is it only the code?
		if alone, err := rates.PriceOf(req, nil); err == nil {
			q.Price, q.CodeProblem, q.Problem = alone, q.Problem, ""
		}
	}
	for i, p := range rates.Plans {
		c := choice{ID: p.ID, Name: p.Name, Summary: p.Summary, Picked: p.ID == s.Plan || s.Plan == 0 && i == 0}
		one := req
		one.PlanID, one.ExtraIDs = p.ID, nil
		if price, err := rates.PriceOf(one, nil); err == nil {
			c.Cost = price.Room
		}
		q.Plans = append(q.Plans, c)
	}
	for _, e := range rates.Extras {
		q.Extras = append(q.Extras, choice{ID: e.ID, Name: e.Name, Summary: e.Summary, Cost: e.Price, Per: perWords[e.Per], Picked: slices.Contains(s.Extras, e.ID)})
	}
	if q.Problem == "" {
		q.Problem = s.Problem
	}
	if q.Problem == "" && s.Asked && o.Free == 0 {
		q.Problem = "Taken on these nights."
	}
	return q, nil
}

// scene is a house on the home page, and what its cheapest night costs.
type scene struct {
	models.Hotel
	From int64
}

func home(r *web.Request) *web.Response {
	all, err := allHouses(r)
	if err != nil {
		return web.Fail(err)
	}
	s := searchFrom(r)
	scenes := make([]scene, len(all))
	for i, h := range all {
		scenes[i] = scene{Hotel: h}
		rates, err := booking.LoadRates(r, h.ID)
		if err != nil {
			return web.Fail(err)
		}
		types, err := model.Query[models.RoomType]().WhereEq("hotel_id", h.ID).WhereEq("published", true).Get(r)
		if err != nil {
			return web.Fail(err)
		}
		for _, t := range types {
			if from := rates.From(t); scenes[i].From == 0 || from < scenes[i].From {
				scenes[i].From = from
			}
		}
	}
	return view(r, "home", nil, map[string]any{"Scenes": scenes, "Search": s})
}

func house(r *web.Request) *web.Response {
	h, fail := houseOf(r)
	if fail != nil {
		return fail
	}
	s := searchFrom(r)
	all, err := offers(r, s, *h, "")
	if err != nil {
		return web.Fail(err)
	}
	dishes, err := model.Query[models.Dish]().WhereEq("hotel_id", h.ID).OrderBy("position").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	ways, err := model.Query[models.Way]().WhereEq("hotel_id", h.ID).OrderBy("position").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	said, mark, err := reviews.Shown(r, h.ID, 6)
	if err != nil {
		return web.Fail(err)
	}
	return view(r, "house", h, map[string]any{"Search": s, "Rooms": all, "Dishes": dishes, "Ways": ways, "Reviews": said, "Mark": mark})
}

// floor is one house's part of the list of rooms.
type floor struct {
	models.Hotel
	Rooms []offer
}

// free is 1 for a house with something to book, 0 for one without. What can
// be booked is at the top of its rooms.
func (f floor) free() int {
	if len(f.Rooms) > 0 && f.Rooms[0].Open() {
		return 1
	}
	return 0
}

// rooms lists a house's rooms, or every house's: with dates asked, what can
// be booked comes first.
func rooms(r *web.Request) *web.Response {
	s := searchFrom(r)
	var one *models.Hotel
	houses, err := allHouses(r)
	if err != nil {
		return web.Fail(err)
	}
	if s.House != "" {
		h, fail := houseOf(r)
		if fail != nil {
			return fail
		}
		one, houses = h, []models.Hotel{*h}
	}
	floors := make([]floor, len(houses))
	for i, h := range houses {
		all, err := offers(r, s, h, "")
		if err != nil {
			return web.Fail(err)
		}
		if s.Asked {
			all = append(slices.DeleteFunc(slices.Clone(all), func(o offer) bool { return !o.Open() }),
				slices.DeleteFunc(slices.Clone(all), offer.Open)...)
		}
		floors[i] = floor{h, all}
	}
	if s.Asked { // the houses with a room free first
		slices.SortStableFunc(floors, func(a, b floor) int { return cmp.Compare(b.free(), a.free()) })
	}
	return view(r, "rooms", one, map[string]any{"Search": s, "Floors": floors})
}

// published finds a room type by its address, or answers 404.
func published(r *web.Request, s search, hotel models.Hotel) (offer, *web.Response) {
	found, err := offers(r, s, hotel, r.PathValue("slug"))
	if err != nil {
		return offer{}, web.Fail(err)
	}
	if len(found) == 0 {
		return offer{}, web.Abort(http.StatusNotFound)
	}
	return found[0], nil
}

func room(r *web.Request) *web.Response {
	hotel, fail := houseOf(r)
	if fail != nil {
		return fail
	}
	s := searchFrom(r)
	// Here the suggested dates are priced and checked like chosen ones.
	s.Asked = s.Asked || s.Problem == ""
	o, fail := published(r, s, *hotel)
	if fail != nil {
		return fail
	}
	q, err := quoteFor(r, s, o)
	if err != nil {
		return web.Fail(err)
	}
	return view(r, "room", hotel, map[string]any{"Search": s, "Room": o, "Quote": q})
}

// Booking is what a guest fills in.
type Booking struct {
	Arrival   string  `json:"arrival"`
	Departure string  `json:"departure"`
	Guests    int64   `json:"guests"`
	Plan      int64   `json:"plan"`
	Extras    []int64 `json:"extras"`
	Code      *string `json:"code"`
	Seen      int64   `json:"seen"`
	Name      string  `json:"name"`
	Email     string  `json:"email"`
	Phone     *string `json:"phone"`
	Note      *string `json:"note"`
}

func (b *Booking) Rules() validation.Rules {
	return validation.For(b,
		rule.Field(&b.Arrival, rule.Required, rule.Date),
		rule.Field(&b.Departure, rule.Required, rule.Date),
		rule.Field(&b.Guests, rule.Required),
		rule.Field(&b.Plan, rule.Required),
		rule.Field(&b.Seen, rule.Required),
		rule.Field(&b.Code, rule.Max(20)),
		rule.Field(&b.Extras, rule.Max(20)),
		rule.Field(&b.Name, rule.Required, rule.Max(80)),
		rule.Field(&b.Email, rule.Required, rule.Email, rule.Max(120)),
		rule.Field(&b.Phone, rule.Max(40)),
		rule.Field(&b.Note, rule.Max(600)),
	)
}

// bookLimit keeps one visitor from filling the house by hand or by script.
var bookLimit = rate.PerMinute(5)

func book(r *web.Request) *web.Response {
	hotel, fail := houseOf(r)
	if fail != nil {
		return fail
	}
	o, fail := published(r, searchFrom(r), *hotel)
	if fail != nil {
		return fail
	}
	form, err := r.Validate[Booking]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := rate.Attempt(r, "book:"+r.IPNetwork(), bookLimit); err != nil {
		return web.Back().WithInput().WithError("stay", "You have tried several times just now. Please wait a minute, or call us.")
	}
	arrival, err1 := date.Parse(form.Arrival)
	departure, err2 := date.Parse(form.Departure)
	if err := errors.Join(err1, err2); err != nil {
		return web.Back().WithInput().WithError("stay", booking.ErrDates.Error())
	}
	code := ""
	if form.Code != nil {
		code = *form.Code
	}
	res, err := booking.Book(r, booking.Request{
		PlanID: form.Plan, ExtraIDs: form.Extras, Code: code, Seen: form.Seen,
		RoomType: o.RoomType, Arrival: arrival, Departure: departure, Guests: form.Guests, Source: models.FromSite,
		Name: form.Name, Email: form.Email, Phone: form.Phone, Note: form.Note,
	})
	var refusal booking.Refusal
	if errors.As(err, &refusal) {
		return web.Back().WithInput().WithError("stay", refusal.Error())
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.Redirect("/stay/" + res.Token)
}

// theirs finds a stay by the secret in its address, which only the guest
// who booked has.
func theirs(r *web.Request) (models.Reservation, *web.Response) {
	res, err := model.Query[models.Reservation]().WhereEq("token", r.PathValue("token")).First(r)
	if err != nil {
		return res, web.Fail(err)
	}
	return res, nil
}

// mayCancel: until the day before, on the guest's own page, if the rate
// allows it. The desk may always.
func mayCancel(r *web.Request, res models.Reservation, plan models.RatePlan) bool {
	return res.Status == models.Confirmed && res.Arrival.After(date.Today(r)) && plan.Refundable
}

func stay(r *web.Request) *web.Response {
	res, fail := theirs(r)
	if fail != nil {
		return fail
	}
	hotel, err := model.Find[models.Hotel](r, res.HotelID)
	if err != nil {
		return web.Fail(err)
	}
	guest, err := model.Find[models.Guest](r, res.GuestID)
	if err != nil {
		return web.Fail(err)
	}
	kind, err := model.Find[models.RoomType](r, res.RoomTypeID)
	if err != nil {
		return web.Fail(err)
	}
	plan, err := model.Find[models.RatePlan](r, res.RatePlanID)
	if err != nil {
		return web.Fail(err)
	}
	extras, err := model.Query[models.ReservationExtra]().WhereEq("reservation_id", res.ID).OrderBy("id").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	invoices, err := model.Query[models.Invoice]().WhereEq("reservation_id", res.ID).Limit(1).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	var invoice *models.Invoice
	if len(invoices) > 0 {
		invoice = &invoices[0]
	}
	photos, err := admin.MediaOf(r, "room-types", kind.ID, "photos")
	if err != nil {
		return web.Fail(err)
	}
	written, err := reviews.Of(r, res.ID)
	if err != nil {
		return web.Fail(err)
	}
	// The address is the key to the stay: no other site is told of it.
	return view(r, "stay", &hotel, map[string]any{
		"Review": written, "MayReview": written == nil && reviews.MayWrite(r, res) == nil, "FirstName": strings.Fields(guest.Name + " ")[0],
		"Stay": res, "Guest": guest, "Room": offer{RoomType: kind, Photos: photos},
		"Plan": plan, "Extras": extras, "Invoice": invoice, "MayCancel": mayCancel(r, res, plan), "Coming": res.Status == models.Confirmed, "Cancelled": res.Status == models.Cancelled,
	}).WithHeader("Referrer-Policy", "no-referrer").WithHeader("Cache-Control", "no-store").WithHeader("X-Robots-Tag", "noindex")
}

func cancel(r *web.Request) *web.Response {
	res, fail := theirs(r)
	if fail != nil {
		return fail
	}
	plan, err := model.Find[models.RatePlan](r, res.RatePlanID)
	if err != nil {
		return web.Fail(err)
	}
	if !plan.Refundable {
		return web.Redirect("/stay/"+res.Token).WithError("stay", booking.ErrFinal.Error())
	}
	if !mayCancel(r, res, plan) {
		return web.Redirect("/stay/"+res.Token).WithError("stay", "This stay can no longer be cancelled here. Please call us.")
	}
	if err := booking.Cancel(r, res.ID); err != nil {
		var refusal booking.Refusal
		if errors.As(err, &refusal) {
			return web.Redirect("/stay/"+res.Token).WithError("stay", refusal.Error())
		}
		return web.Fail(err)
	}
	return web.Redirect("/stay/" + res.Token)
}

// Review is what a guest writes after the stay.
type Review struct {
	Rating int64  `json:"rating"`
	Title  string `json:"title"`
	Text   string `json:"text"`
	Signed string `json:"signed"`
}

func (f *Review) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Rating, rule.Required, rule.Between[int64](1, 5)),
		rule.Field(&f.Title, rule.Required, rule.Max(90)),
		rule.Field(&f.Text, rule.Required, rule.Min(20), rule.Max(2000)),
		rule.Field(&f.Signed, rule.Required, rule.Max(60)),
	)
}

// wordsLimit keeps one visitor from filling a house's lists by script.
var wordsLimit = rate.PerMinute(3)

func review(r *web.Request) *web.Response {
	res, fail := theirs(r)
	if fail != nil {
		return fail
	}
	form, err := r.Validate[Review]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := rate.Attempt(r, "words:"+r.IPNetwork(), wordsLimit); err != nil {
		return web.Back().WithInput().WithError("review", "You have sent several just now. Please wait a minute.")
	}
	_, err = reviews.Write(r, res, reviews.Words{Signed: form.Signed, Rating: form.Rating, Title: form.Title, Text: form.Text})
	if why, err := refused(err); err != nil {
		return web.Fail(err)
	} else if why != "" {
		return web.Back().WithInput().WithError("review", why)
	}
	return web.Redirect("/stay/" + res.Token + "#review")
}

// Question is what a visitor asks from a house's page.
type Question struct {
	Name    string  `json:"name"`
	Email   string  `json:"email"`
	Dates   *string `json:"dates"`
	Message string  `json:"message"`
}

func (f *Question) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(80)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(120)),
		rule.Field(&f.Dates, rule.Max(80)),
		rule.Field(&f.Message, rule.Required, rule.Min(10), rule.Max(2000)),
	)
}

func ask(r *web.Request) *web.Response {
	h, fail := houseOf(r)
	if fail != nil {
		return fail
	}
	form, err := r.Validate[Question]()
	if err != nil {
		return web.Fail(err)
	}
	back := "/houses/" + h.Slug + "#ask"
	if _, err := rate.Attempt(r, "words:"+r.IPNetwork(), wordsLimit); err != nil {
		return web.Redirect(back).WithInput().WithError("ask", "You have sent several just now. Please wait a minute, or call us.")
	}
	q := models.Inquiry{HotelID: h.ID, Name: strings.TrimSpace(form.Name), Email: strings.TrimSpace(form.Email), Dates: form.Dates,
		Message: strings.TrimSpace(form.Message), State: models.InquiryNew}
	if err := model.Create(r, &q); err != nil {
		return web.Fail(err)
	}
	return web.Redirect(back).With("asked", q.Name)
}

// paragraphs turns text into HTML paragraphs, every piece escaped.
func paragraphs(text string) template.HTML {
	var b strings.Builder
	for _, block := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n") {
		if block = strings.TrimSpace(block); block != "" {
			b.WriteString("<p>" + template.HTMLEscapeString(block) + "</p>")
		}
	}
	return template.HTML(b.String())
}

// euros writes cents as "€1,450", with cents only when there are some.
func euros(cents int64) string {
	s := strconv.FormatInt(cents/100, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	if c := cents % 100; c != 0 {
		s += "." + strconv.FormatInt(100+c, 10)[1:]
	}
	return "€" + s
}

// plural takes any whole number, as views pass both int and int64.
func plural(n any, one, many string) string {
	if fmt.Sprint(n) == "1" {
		return one
	}
	return many
}

// starsOf draws a mark of 1 to 5 as five stars, the given ones filled.
func starsOf(n any) string {
	k, _ := strconv.Atoi(fmt.Sprint(n))
	k = min(max(k, 0), 5)
	return strings.Repeat("★", k) + strings.Repeat("☆", 5-k)
}
