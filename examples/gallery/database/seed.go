package database

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"github.com/tungstengo/tungsten/admin"

	"gallery/models"
)

// Seeders fill a fresh database: `go run . migrate:fresh --seed`.
var Seeders = []laravel.Seeder{{Name: "gallery", Run: seed}}

// line is one model a make sells: its body style and a typical price in
// euros when nearly new.
type line struct {
	name, body string
	price      int64
	// fuels are those the line is sold with: no diesel roadster, no
	// electric Clio.
	fuels []string
}

// The fuels a line comes with.
var (
	petrol       = []string{"Petrol"}
	petrolDiesel = []string{"Petrol", "Petrol", "Diesel"}
	petrolHybrid = []string{"Petrol", "Hybrid"}
	dieselHybrid = []string{"Diesel", "Hybrid"}
	anyButEV     = []string{"Petrol", "Petrol", "Diesel", "Hybrid"}
)

// catalogue is what the lot carries: each make and its lines.
var catalogue = []struct {
	make, country string
	models        []line
}{
	{"Toyota", "Japan", []line{{"Corolla", "Hatchback", 21000, petrolHybrid}, {"RAV4", "SUV", 33000, []string{"Hybrid"}}, {"Camry", "Sedan", 29000, []string{"Hybrid"}}}},
	{"Volkswagen", "Germany", []line{{"Golf", "Hatchback", 23000, anyButEV}, {"Passat", "Estate", 30000, petrolDiesel}, {"Tiguan", "SUV", 34000, petrolDiesel}, {"ID.3", "Hatchback", 33000, []string{"Electric"}}}},
	{"Volvo", "Sweden", []line{{"V60", "Estate", 38000, dieselHybrid}, {"XC60", "SUV", 45000, dieselHybrid}}},
	{"BMW", "Germany", []line{{"3 Series", "Sedan", 41000, anyButEV}, {"X3", "SUV", 48000, petrolDiesel}, {"M240i", "Coupe", 52000, petrol}}},
	{"Renault", "France", []line{{"Clio", "Hatchback", 16000, petrolHybrid}, {"Mégane E-Tech", "Hatchback", 34000, []string{"Electric"}}}},
	{"Ford", "United States", []line{{"Focus", "Estate", 20000, petrolDiesel}, {"Kuga", "SUV", 29000, petrolHybrid}, {"Mustang", "Coupe", 46000, petrol}}},
	{"Hyundai", "South Korea", []line{{"i30", "Hatchback", 19000, petrolDiesel}, {"Tucson", "SUV", 30000, petrolHybrid}, {"Kona Electric", "SUV", 35000, []string{"Electric"}}}},
	{"Skoda", "Czechia", []line{{"Octavia", "Estate", 24000, petrolDiesel}, {"Kodiaq", "SUV", 36000, petrolDiesel}}},
	{"Peugeot", "France", []line{{"308", "Hatchback", 22000, anyButEV}, {"3008", "SUV", 31000, anyButEV}}},
	{"Mazda", "Japan", []line{{"MX-5", "Convertible", 30000, petrol}, {"CX-5", "SUV", 32000, petrolDiesel}}},
}

var (
	colors = []string{"White", "Black", "Silver", "Grey", "Blue", "Red", "Green", "Beige"}
)

func seed(ctx context.Context) error {
	rng := rand.New(rand.NewPCG(7, 11))
	password, err := hash.Make(ctx, "password")
	if err != nil {
		return err
	}
	for _, u := range []models.User{
		{Name: "Dana Dealer", Email: "dealer@example.com", Password: password},
		{Name: "Sam Sales", Email: "sales@example.com", Password: password},
	} {
		if err := model.Create(ctx, &u); err != nil {
			return err
		}
	}

	now := time.Now()
	n := 0
	var cars []models.Car
	for _, entry := range catalogue {
		mk := models.Make{Name: entry.make, Country: entry.country}
		if err := model.Create(ctx, &mk); err != nil {
			return err
		}
		for _, m := range entry.models {
			for range 2 + rng.IntN(3) {
				n++
				year := int64(2016 + rng.IntN(10))
				age := now.Year() - int(year)
				mileage := int64(age*12000+rng.IntN(15000)) / 100 * 100
				// Older and further-driven cars cost less; prices end in 90.
				price := m.price * int64(100-age*6-rng.IntN(8)) / 100
				price = price/100*100 - 10
				gearbox := "Automatic"
				if rng.IntN(3) == 0 && m.body != "SUV" {
					gearbox = "Manual"
				}
				fuel := m.fuels[rng.IntN(len(m.fuels))]
				if fuel == "Electric" {
					gearbox = "Automatic"
				}
				status, published := models.Available, true
				switch r := rng.IntN(20); {
				case r < 3:
					status = models.Reserved
				case r < 6:
					status = models.Sold
				case r == 6:
					published = false // still being prepared
				}
				paint := colors[(n*5+age)%len(colors)]
				added := now.Add(-time.Duration(rng.IntN(90*24)) * time.Hour)
				description := fmt.Sprintf("One owner, full service history. %s with a %s gearbox, %s paint and %s km on the clock.\n\n- Two keys\n- Winter tyres included\n- Warranty: 12 months",
					fuel, strings.ToLower(gearbox), strings.ToLower(paint), formatKM(mileage))
				car := models.Car{
					MakeID: mk.ID, Model: m.name, Year: year, Mileage: mileage, Price: price * 100,
					Fuel: fuel, Gearbox: gearbox, Body: m.body, Color: paint,
					Status: status, Published: published, Featured: status == models.Available && n%7 == 0,
					Description: &description, CreatedAt: added, UpdatedAt: added,
				}
				car.Slug = slug(fmt.Sprintf("%d %s %s %d", year, entry.make, m.name, n))
				if status == models.Sold {
					sold := added.Add(time.Duration(rng.IntN(20*24)) * time.Hour)
					if sold.After(now) {
						sold = now
					}
					car.SoldAt = &sold
				}
				if err := model.Create(ctx, &car); err != nil {
					return err
				}
				cars = append(cars, car)
			}
		}
	}
	if err := seedPhotos(ctx, cars); err != nil {
		return err
	}
	return seedInquiries(ctx, rng, cars)
}

// seedPhotos gives every car two photos through the panel's media library,
// as staff would upload them. SEED_PHOTOS=few gives them to the first four
// cars only, for a seed in a second or two, as the tests use.
func seedPhotos(ctx context.Context, cars []models.Car) error {
	disk := storage.Use("public")
	if os.Getenv("SEED_PHOTOS") == "few" {
		cars = cars[:min(4, len(cars))]
	}
	for _, c := range cars {
		for view := range 2 {
			path := fmt.Sprintf("seed/cars/%s-%d.png", c.Slug, view+1)
			if err := disk.Put(ctx, path, carPhoto(c.Body, c.Color, view)); err != nil {
				return err
			}
			alt := fmt.Sprintf("%d %s, %s", c.Year, c.Model, strings.ToLower(c.Color))
			if _, err := admin.AddMedia(ctx, admin.NewMedia{Resource: "cars", RecordID: c.ID, Collection: "photos", Disk: "public", Path: path, Alt: alt}); err != nil {
				return err
			}
		}
	}
	return nil
}

func seedInquiries(ctx context.Context, rng *rand.Rand, cars []models.Car) error {
	people := []struct{ name, email string }{
		{"Alex Morgan", "alex@example.com"}, {"Priya Shah", "priya@example.com"},
		{"Jonas Berg", "jonas@example.com"}, {"Lea Martin", "lea@example.com"},
		{"Omar Haddad", "omar@example.com"}, {"Mia Novak", "mia@example.com"},
		{"Tom Becker", "tom@example.com"}, {"Sara Lindqvist", "sara@example.com"},
		{"Diego Ruiz", "diego@example.com"}, {"Hannah Weiss", "hannah@example.com"},
		{"Kenji Sato", "kenji@example.com"}, {"Chloé Dubois", "chloe@example.com"},
		{"Liam O'Brien", "liam@example.com"}, {"Ana Costa", "ana@example.com"},
	}
	questions := []string{
		"Is the car still available? I could come by on Saturday.",
		"Would you take my 2014 Golf in part exchange?",
		"Has the cambelt been changed? Could I see the service book?",
		"What would the monthly payment be over 48 months?",
		"Can I book a test drive this week?",
		"Does it come with two keys and the spare wheel?",
		"Is the price negotiable if I pay in cash?",
		"Could you send a few more photos of the interior?",
		"Has it ever been in an accident?",
		"How long is left on the warranty?",
		"Do you deliver to Hamburg? I can't come in person.",
		"When was the last service done, and at what mileage?",
	}
	// Some days bring none, a few bring four: over the last four weeks,
	// the newest still to answer.
	for day := range 28 {
		for range []int{0, 0, 1, 1, 1, 2, 2, 3, 4}[rng.IntN(9)] {
			c := cars[rng.IntN(len(cars))]
			p := people[rng.IntN(len(people))]
			status := models.InquiryAnswered
			if day < 2 || (day < 5 && rng.IntN(2) == 0) {
				status = models.InquiryNew
			}
			at := time.Now().Add(-time.Duration(day*24+rng.IntN(10)) * time.Hour)
			q := models.Inquiry{CarID: c.ID, Name: p.name, Email: p.email, Message: questions[rng.IntN(len(questions))], Status: status, CreatedAt: at, UpdatedAt: at}
			if err := model.Create(ctx, &q); err != nil {
				return err
			}
		}
	}
	return nil
}

func formatKM(km int64) string {
	s := fmt.Sprint(km)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// slug is text for a URL: "2021 BMW 3 Series 4" → "2021-bmw-3-series-4".
func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.NewReplacer("é", "e", "ë", "e").Replace(s)) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}
