// Package site is the dealership's public site: the cars on the lot with
// filters, a page for each car and a form to ask about it. It reads the
// same tables the panel writes, so a car staff put on sale in the panel is
// on the site at once, and a question sent from the site is under the
// staff's bell in the panel.
package site

import (
	"cmp"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/model"
	"go.laravel.com/rate"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"

	"gallery/models"
	"gallery/panel"
)

//go:embed views
var views embed.FS

// Views are the site's templates, for laravel.Options.Views.
var Views = must(fs.Sub(views, "views"))

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// Routes are the site's pages.
func Routes(route *routing.Router, _ *config.Config) {
	route.Get("/", home).Name("home")
	route.Get("/cars/{slug}", show).Name("cars.show")
	route.Post("/cars/{slug}/questions", ask).Name("cars.ask")
}

// card is a car as a list shows it.
type card struct {
	models.Car
	Make  string
	Cover admin.MediaItem
	Price string
	KM    string
	URL   string
}

type filters struct {
	Make int64  `json:"make"`
	Fuel string `json:"fuel"`
	Body string `json:"body"`
	Max  int64  `json:"max"` // euros
	Sort string `json:"sort"`
}

// price is a "Price up to" choice, in euros.
type price struct {
	Value int64
	Label string
}

var prices = func() []price {
	var out []price
	for _, v := range []int64{10000, 15000, 20000, 25000, 30000, 40000, 50000} {
		out = append(out, price{v, "€" + thousands(v)})
	}
	return out
}()

var sorts = []struct{ Value, Label string }{
	{"", "Newest first"}, {"price", "Price, low to high"}, {"-price", "Price, high to low"}, {"mileage", "Lowest mileage"},
}

func home(r *web.Request) *web.Response {
	f, _ := r.Query[filters]() // a filter that does not parse is left out
	q := model.Query[models.Car]().WhereEq("published", true)
	if f.Make > 0 {
		q = q.WhereEq("make_id", f.Make)
	}
	if f.Fuel != "" {
		q = q.WhereEq("fuel", f.Fuel)
	}
	if f.Body != "" {
		q = q.WhereEq("body", f.Body)
	}
	if f.Max > 0 {
		q = q.WhereLe("price", f.Max*100)
	}
	switch f.Sort {
	case "price":
		q = q.OrderBy("price")
	case "-price":
		q = q.OrderByDesc("price")
	case "mileage":
		q = q.OrderBy("mileage")
	default:
		q = q.OrderByDesc("created_at")
	}
	cars, err := q.Limit(120).Get(r)
	if err != nil {
		return web.Fail(err)
	}
	// Cars for sale first, then reserved, then sold, each in the order asked.
	rank := map[string]int{models.Available: 0, models.Reserved: 1, models.Sold: 2}
	slices.SortStableFunc(cars, func(a, b models.Car) int { return cmp.Compare(rank[a.Status], rank[b.Status]) })

	cards, err := cardsOf(r, cars)
	if err != nil {
		return web.Fail(err)
	}
	var featured []card
	for _, c := range cards {
		if c.Featured && c.Status == models.Available && len(featured) < 3 {
			featured = append(featured, c)
		}
	}
	makes, err := model.Query[models.Make]().OrderBy("name").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	filtered := f.Make > 0 || f.Fuel != "" || f.Body != "" || f.Max > 0
	return web.View("home", map[string]any{
		"Cars": cards, "Featured": featured, "Filtered": filtered, "Filters": f, "Makes": makes,
		"Fuels": []string{"Petrol", "Diesel", "Hybrid", "Electric"}, "Bodies": []string{"Hatchback", "Sedan", "Estate", "SUV", "Coupe", "Convertible"},
		"Sorts": sorts, "Prices": prices,
	})
}

func cardsOf(r *web.Request, cars []models.Car) ([]card, error) {
	ids := make([]int64, len(cars))
	for i, c := range cars {
		ids[i] = c.ID
	}
	photos, err := admin.MediaOfMany(r, "cars", ids, "photos")
	if err != nil {
		return nil, err
	}
	names, err := makeNames(r)
	if err != nil {
		return nil, err
	}
	out := make([]card, len(cars))
	for i, c := range cars {
		out[i] = card{Car: c, Make: names[c.MakeID], Price: euros(c.Price), KM: thousands(c.Mileage), URL: "/cars/" + c.Slug}
		if p := photos[strconv.FormatInt(c.ID, 10)]; len(p) > 0 {
			out[i].Cover = p[0]
		}
	}
	return out, nil
}

func makeNames(r *web.Request) (map[int64]string, error) {
	makes, err := model.Query[models.Make]().Get(r)
	names := make(map[int64]string, len(makes))
	for _, m := range makes {
		names[m.ID] = m.Name
	}
	return names, err
}

// published finds a car on the site by its address, or answers 404.
func published(r *web.Request) (models.Car, *web.Response) {
	car, err := model.Query[models.Car]().WhereEq("slug", r.PathValue("slug")).WhereEq("published", true).First(r)
	if err != nil {
		return car, web.Fail(err)
	}
	return car, nil
}

func show(r *web.Request) *web.Response {
	car, fail := published(r)
	if fail != nil {
		return fail
	}
	photos, err := admin.MediaOf(r, "cars", car.ID, "photos")
	if err != nil {
		return web.Fail(err)
	}
	cards, err := cardsOf(r, []models.Car{car})
	if err != nil {
		return web.Fail(err)
	}
	return web.View("car", map[string]any{
		"Car": cards[0], "Photos": photos, "Description": paragraphs(car.Description),
		"Title": fmt.Sprintf("%d %s %s", car.Year, cards[0].Make, car.Model),
	})
}

// Question is what a visitor sends about a car.
type Question struct {
	Name    string  `json:"name"`
	Email   string  `json:"email"`
	Phone   *string `json:"phone"`
	Message string  `json:"message"`
}

func (q *Question) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Name, rule.Required, rule.Max(80)),
		rule.Field(&q.Email, rule.Required, rule.Email, rule.Max(120)),
		rule.Field(&q.Phone, rule.Max(30)),
		rule.Field(&q.Message, rule.Required, rule.Max(2000)),
	)
}

// askLimit keeps one visitor to a few questions a minute.
var askLimit = rate.PerMinute(3)

func ask(r *web.Request) *web.Response {
	car, fail := published(r)
	if fail != nil {
		return fail
	}
	if car.Status == models.Sold {
		return web.Back().WithError("message", "This car has been sold.")
	}
	form, err := r.Validate[Question]()
	if err != nil {
		return web.Fail(err)
	}
	if _, err := rate.Attempt(r, "ask:"+r.IPNetwork(), askLimit); err != nil {
		return web.Back().WithInput().WithError("message", "You have sent several questions just now. Please wait a minute.")
	}
	q := models.Inquiry{CarID: car.ID, Name: form.Name, Email: form.Email, Phone: form.Phone, Message: form.Message, Status: models.InquiryNew}
	if err := model.Create(r, &q); err != nil {
		return web.Fail(err)
	}
	if err := panel.NotifyStaff(r, q, car); err != nil {
		return web.Fail(err)
	}
	return web.Back().With("status", "Thank you. We will answer within a working day.")
}

// paragraphs turns a description into HTML: blank lines between
// paragraphs, "- " for a list. Every piece of text is escaped.
func paragraphs(text *string) template.HTML {
	if text == nil {
		return ""
	}
	var b strings.Builder
	for _, block := range strings.Split(strings.ReplaceAll(*text, "\r\n", "\n"), "\n\n") {
		lines := strings.Split(strings.TrimSpace(block), "\n")
		if len(lines) == 0 || lines[0] == "" {
			continue
		}
		if strings.HasPrefix(lines[0], "- ") {
			b.WriteString("<ul>")
			for _, l := range lines {
				b.WriteString("<li>" + template.HTMLEscapeString(strings.TrimPrefix(l, "- ")) + "</li>")
			}
			b.WriteString("</ul>")
			continue
		}
		b.WriteString("<p>" + template.HTMLEscapeString(strings.Join(lines, " ")) + "</p>")
	}
	return template.HTML(b.String())
}

// euros writes cents as "€18,490".
func euros(cents int64) string { return "€" + thousands(cents/100) }

func thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
