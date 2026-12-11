package database

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/model"

	"shop/models"
)

// Seeders fill a fresh shop: two members of staff (password "password",
// local test accounts only), a catalogue, customers and 120 days of orders.
// A fixed seed gives every install the same shop.
var Seeders = []laravel.Seeder{{Name: "shop", Run: seed}}

var catalogue = map[string][]string{
	"Coffee":      {"House Espresso Beans", "Single-Origin Ethiopia", "Decaf Colombia", "Cold Brew Pack", "Espresso Blend Dark", "Guatemala Filter"},
	"Tea":         {"Earl Grey Loose", "Sencha Green", "Rooibos Vanilla", "Chamomile Calm", "Masala Chai", "Jasmine Pearls"},
	"Brewing":     {"Pour-Over Dripper", "Paper Filters (100)", "Gooseneck Kettle", "Hand Grinder", "French Press 1 L", "Milk Frother"},
	"Mugs & Cups": {"Stoneware Mug", "Double-Wall Glass", "Travel Tumbler", "Espresso Cups (2)", "Latte Bowl"},
	"Snacks":      {"Almond Biscotti", "Dark Chocolate 70%", "Oat Cookies", "Salted Caramels", "Shortbread Tin"},
}

var cities = []string{"London", "Berlin", "Paris", "Madrid", "Amsterdam", "Vienna", "Prague", "Lisbon"}

func seed(ctx context.Context) error {
	r := rand.New(rand.NewPCG(2026, 12))

	for _, u := range []struct{ name, email, role string }{
		{"Maya Manager", "manager@example.com", models.RoleManager},
		{"Cal Clerk", "clerk@example.com", models.RoleClerk},
	} {
		password, err := hash.Make(ctx, "password")
		if err != nil {
			return err
		}
		if err := model.Create(ctx, &models.User{Name: u.name, Email: u.email, Password: password, Role: u.role}); err != nil {
			return err
		}
	}

	var products []models.Product
	categoryNames := map[int64]string{}
	names := []string{"Coffee", "Tea", "Brewing", "Mugs & Cups", "Snacks"}
	for _, cat := range names {
		c := models.Category{Name: cat}
		if err := model.Create(ctx, &c); err != nil {
			return err
		}
		categoryNames[c.ID] = cat
		for i, name := range catalogue[cat] {
			p := models.Product{
				CategoryID: c.ID,
				Name:       name,
				SKU:        fmt.Sprintf("%s-%03d", strings.ToUpper(cat[:3]), i+1),
				Price:      int64(390 + r.IntN(40)*50 + 9*(r.IntN(2))), // 3.90 to 23.49
				Stock:      int64(r.IntN(80)),
				Status:     models.ProductActive,
				Featured:   r.IntN(5) == 0,
			}
			if cat == "Brewing" {
				p.Price *= 3
			}
			switch {
			case i == len(catalogue[cat])-1 && cat != "Coffee":
				p.Status = models.ProductDraft
			case r.IntN(12) == 0:
				p.Status = models.ProductArchived
			}
			if p.Stock < 8 && r.IntN(2) == 0 {
				p.Stock = int64(r.IntN(5)) // some running low
			}
			// Names and descriptions are Translatable: English, and Turkish
			// where the catalogue has it.
			nameEN, descEN := name, fmt.Sprintf("Our **%s**, picked for everyday use.", name)
			p.Name, p.Description = bilingual(nameEN, turkish[name]), new(bilingual(descEN, turkishDescription(turkish[name])))
			if err := model.Create(ctx, &p); err != nil {
				return err
			}
			p.Name = nameEN // the photos' alt text below reads it
			products = append(products, p)
		}
	}

	// Photos are for looking at; a test run has no one to look, and they
	// are most of the seed's time.
	if config.From(ctx).App.Env != config.Testing {
		if err := seedPhotos(ctx, products, categoryNames); err != nil {
			return err
		}
	}

	first := []string{"Ada", "Ben", "Chloe", "Dario", "Elif", "Finn", "Greta", "Hugo", "Ines", "Jonas", "Kaya", "Liam", "Mila", "Noah", "Olga", "Pablo", "Rosa", "Sami", "Tara", "Umut"}
	last := []string{"Novak", "Schmidt", "Martin", "Garcia", "de Vries", "Huber", "Svoboda", "Silva", "Yilmaz", "Rossi"}
	var customers []models.Customer
	for i := range 240 {
		name := first[r.IntN(len(first))] + " " + last[r.IntN(len(last))]
		c := models.Customer{
			Name:       name,
			Email:      fmt.Sprintf("%s.%d@example.com", strings.ToLower(strings.ReplaceAll(name, " ", ".")), i+1),
			City:       cities[r.IntN(len(cities))],
			Newsletter: r.IntN(3) == 0,
		}
		if r.IntN(2) == 0 {
			phone := fmt.Sprintf("+44 20 555 %04d", r.IntN(10000))
			c.Phone = &phone
		}
		customers = append(customers, c)
	}
	if err := model.CreateMany(ctx, customers); err != nil {
		return err
	}
	customers, err := model.Query[models.Customer]().OrderBy("id").Get(ctx)
	if err != nil {
		return err
	}

	for _, c := range []models.Coupon{
		{Code: "WELCOME10", Percent: 10, Active: true},
		{Code: "BREW20", Percent: 20, MinOrder: new(int64(5000)), Active: true, ValidUntil: new(time.Now().AddDate(0, 1, 0).Truncate(24 * time.Hour))},
		{Code: "SUMMER15", Percent: 15, Active: false, ValidUntil: new(time.Now().AddDate(0, -3, 0).Truncate(24 * time.Hour))},
	} {
		if err := model.Create(ctx, &c); err != nil {
			return err
		}
	}

	// Orders, oldest first: a few a day, more at weekends and lately.
	return db.Transaction(ctx, func(ctx context.Context) error {
		now := time.Now()
		number := 1000
		for d := 120; d >= 0; d-- {
			day := now.AddDate(0, 0, -d)
			perDay := 4 + r.IntN(6) + (120-d)/30
			if wd := day.Weekday(); wd == time.Saturday || wd == time.Sunday {
				perDay += 4
			}
			for range perDay {
				placed := time.Date(day.Year(), day.Month(), day.Day(), 8+r.IntN(13), r.IntN(60), 0, 0, time.Local)
				if placed.After(now) {
					continue
				}
				number++
				if err := seedOrder(ctx, r, number, placed, d, customers, products); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func seedOrder(ctx context.Context, r *rand.Rand, number int, placed time.Time, daysAgo int, customers []models.Customer, products []models.Product) error {
	c := customers[r.IntN(len(customers))]
	status := models.OrderDelivered
	switch {
	case daysAgo == 0:
		status = []string{models.OrderPending, models.OrderPaid, models.OrderPaid}[r.IntN(3)]
	case daysAgo <= 2:
		status = []string{models.OrderPaid, models.OrderShipped, models.OrderShipped}[r.IntN(3)]
	case daysAgo <= 5:
		status = []string{models.OrderShipped, models.OrderDelivered}[r.IntN(2)]
	case r.IntN(40) == 0:
		status = models.OrderRefunded
	case r.IntN(30) == 0:
		status = models.OrderCancelled
	}
	address, _ := json.Marshal([]map[string]string{{"key": "Street", "value": fmt.Sprintf("%d Market Street", 1+r.IntN(200))}, {"key": "City", "value": c.City}})
	o := models.Order{
		Number:        fmt.Sprintf("SO-%d", number),
		CustomerID:    c.ID,
		Status:        status,
		PaymentMethod: []string{"card", "card", "paypal", "bank_transfer"}[r.IntN(4)],
		Address:       new(string(address)),
		PlacedAt:      placed,
	}
	if status == models.OrderShipped || status == models.OrderDelivered {
		o.ShippedAt = new(placed.Add(time.Duration(20+r.IntN(30)) * time.Hour))
	}
	if r.IntN(8) == 0 {
		o.Coupon = new("WELCOME10")
	}
	if err := model.Create(ctx, &o); err != nil {
		return err
	}
	var onSale []models.Product
	for _, p := range products {
		if p.Status == models.ProductActive {
			onSale = append(onSale, p)
		}
	}
	var total int64
	for _, i := range r.Perm(len(onSale))[:1+r.IntN(4)] {
		p := onSale[i]
		item := models.OrderItem{OrderID: o.ID, ProductID: p.ID, Quantity: int64(1 + r.IntN(3)), UnitPrice: p.Price}
		if err := model.Create(ctx, &item); err != nil {
			return err
		}
		total += item.Quantity * item.UnitPrice
	}
	if o.Coupon != nil {
		total -= total / 10
	}
	_, err := model.Query[models.Order]().WhereEq("id", o.ID).Update(ctx, db.Values{"total": total})
	return err
}

// turkish names the catalogue's products in Turkish.
var turkish = map[string]string{
	"House Espresso Beans": "Ev Espresso Çekirdeği", "Single-Origin Ethiopia": "Tek Köken Etiyopya", "Decaf Colombia": "Kafeinsiz Kolombiya",
	"Cold Brew Pack": "Soğuk Demleme Paketi", "Espresso Blend Dark": "Koyu Espresso Harmanı", "Guatemala Filter": "Guatemala Filtre",
	"Earl Grey Loose": "Dökme Earl Grey", "Sencha Green": "Sencha Yeşil Çay", "Rooibos Vanilla": "Vanilyalı Rooibos",
	"Chamomile Calm": "Papatya", "Masala Chai": "Masala Çay", "Jasmine Pearls": "Yasemin İncileri",
	"Pour-Over Dripper": "Demleme Hunisi", "Paper Filters (100)": "Kâğıt Filtre (100)", "Gooseneck Kettle": "Kuğu Boyunlu Kettle",
	"Hand Grinder": "El Değirmeni", "French Press 1 L": "French Press 1 L", "Milk Frother": "Süt Köpürtücü",
	"Stoneware Mug": "Taş Kupa", "Double-Wall Glass": "Çift Cidarlı Bardak", "Travel Tumbler": "Seyahat Termosu",
	"Espresso Cups (2)": "Espresso Fincanı (2)", "Latte Bowl": "Latte Kâsesi",
	"Almond Biscotti": "Bademli Biscotti", "Dark Chocolate 70%": "Bitter Çikolata %70", "Oat Cookies": "Yulaflı Kurabiye",
	"Salted Caramels": "Tuzlu Karamel", "Shortbread Tin": "Kutu Tereyağlı Kurabiye",
}

func turkishDescription(name string) string {
	if name == "" {
		return ""
	}
	return fmt.Sprintf("Günlük kullanım için seçilmiş **%s**.", name)
}

// bilingual is a Translatable value with English and, when given, Turkish.
func bilingual(en, tr string) string {
	v := map[string]string{"en": en}
	if tr != "" {
		v["tr"] = tr
	}
	b, _ := json.Marshal(v)
	return string(b)
}
