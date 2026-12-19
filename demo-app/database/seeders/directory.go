package seeders

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/storage"

	"app/models"
)

// directory seeds a business directory: categories and a few hundred
// companies, the data the admin panel's demo lists. The random source is
// fixed, so every reset produces the same rows.
func directory(ctx context.Context) error {
	rng := rand.New(rand.NewPCG(2026, 12))
	now := date.Now(ctx)

	var categories []models.Category
	colors := []string{"#c2410c", "#a16207", "#475569", "#be185d", "#0e7490", "#4d7c0f", "#7c3aed", "#15803d"}
	for i, name := range []string{"Restaurant", "Café", "Auto repair", "Hair salon", "Dental clinic", "Real estate", "Grocery", "Pharmacy"} {
		c := models.Category{Name: name, Color: &colors[i]}
		if err := model.Create(ctx, &c); err != nil {
			return err
		}
		categories = append(categories, c)
	}

	var amenities []models.Amenity
	for _, name := range []string{"Wi-Fi", "Parking", "Card payments", "Wheelchair access", "Takeaway", "Outdoor seating", "Reservations", "Pet friendly", "Air conditioning", "Home delivery"} {
		a := models.Amenity{Name: name}
		if err := model.Create(ctx, &a); err != nil {
			return err
		}
		amenities = append(amenities, a)
	}

	cities := []string{"London", "Berlin", "Paris", "Madrid", "Amsterdam", "Vienna", "Lisbon", "Prague"}
	first := []string{"Golden", "Blue", "Harbour", "Oak", "Corner", "Sunrise", "Maple", "Union", "Silver", "Green", "Linden", "Crown"}
	suffix := map[string][]string{
		"Restaurant":    {"Kitchen", "Bistro", "Grill"},
		"Café":          {"Coffee", "Espresso Bar", "Bakery"},
		"Auto repair":   {"Motors", "Auto Care", "Garage"},
		"Hair salon":    {"Hair Studio", "Beauty Salon", "Barbers"},
		"Dental clinic": {"Dental Care", "Dental Clinic"},
		"Real estate":   {"Properties", "Estates"},
		"Grocery":       {"Market", "Deli", "Grocers"},
		"Pharmacy":      {"Pharmacy"},
	}

	// DEMO_COMPANIES raises the count, e.g. to measure the panel with
	// thousands of rows; a demo seeder may read the environment directly.
	count := 320
	if n, err := strconv.Atoi(os.Getenv("DEMO_COMPANIES")); err == nil && n > 0 {
		count = n
	}

	// Gaps between sign-ups widen going back in time, so the directory looks
	// like it is growing, with day-to-day noise.
	age := time.Duration(0)
	for i := range count {
		age += time.Duration(1+rng.IntN(6)+i*12/count*rng.IntN(3)) * time.Hour
		cat := categories[rng.IntN(len(categories))]
		company := models.Company{
			CategoryID: cat.ID,
			Name:       first[rng.IntN(len(first))] + " " + suffix[cat.Name][rng.IntN(len(suffix[cat.Name]))],
			City:       cities[rng.IntN(len(cities))],
			Published:  rng.IntN(4) != 0,
			CreatedAt:  now.Add(-age - time.Duration(rng.IntN(60))*time.Minute),
		}
		// Last changed when it was added: a zero time is NULL on MySQL,
		// which a time.Time cannot read back.
		company.UpdatedAt = company.CreatedAt
		company.Phone = fakePhone(company.City, rng.IntN(10000))
		// A few start in the trash, so the demo shows one.
		if i%64 == 63 {
			at := company.CreatedAt.Add(24 * time.Hour)
			company.DeletedAt = &at
		}
		slug := fmt.Sprintf("%s-%d", slugify(company.Name), i+1)
		company.Slug = &slug
		if pool := features[cat.Name]; len(pool) > 0 {
			var tags []string
			for _, f := range pool {
				if rng.IntN(2) == 0 {
					tags = append(tags, f)
				}
			}
			if len(tags) > 0 {
				joined := strings.Join(tags, ", ")
				company.Tags = &joined
			}
		}
		if level := []string{"$", "$$", "$$$"}[rng.IntN(3)]; cat.Name == "Restaurant" || cat.Name == "Café" {
			company.PriceLevel = &level
		}
		if cat.Name == "Restaurant" || cat.Name == "Grocery" || cat.Name == "Pharmacy" || cat.Name == "Café" {
			company.Delivery = rng.IntN(2) == 0
			if company.Delivery {
				km := int64(2 + rng.IntN(14))
				company.DeliveryKm = &km
			}
		}
		staff := int64(1 + rng.IntN(rng.IntN(60)+1))
		company.Employees = &staff
		if rng.IntN(3) != 0 {
			hours := weekHours(rng.IntN(3))
			company.Hours = &hours
		}
		orderDetails(i, &company)
		// Its own source, so the rest of the data stays as it was.
		if b := branchesFor(i, company.Name); b != "" {
			company.Branches = &b
		}
		if rng.IntN(5) == 0 {
			c := fmt.Sprintf("<h2>%d%% off this month</h2><p>Just for <strong>%s</strong> customers, on your first visit.</p><ul><li>Book ahead</li><li>Mention the code <em>DIRECTORY</em></li></ul>", 10+5*rng.IntN(5), company.Name)
			company.Campaign = &c
		}
		if rng.IntN(2) == 0 {
			d := fmt.Sprintf("## About us\n\n**%s** has served %s for %d years.\n\n- Weekdays 09:00–20:00\n- Saturdays 10:00–18:00", company.Name, company.City, 2+rng.IntN(25))
			company.Description = &d
		}
		// Two in three companies get a generated initials logo.
		if rng.IntN(3) != 0 {
			path := fmt.Sprintf("logos/%04d.svg", i+1)
			if err := storage.Use("public").Put(ctx, path, initialsLogo(company.Name, rng.IntN(len(logoColors)))); err != nil {
				return err
			}
			company.Logo = &path
		}
		if err := model.Create(ctx, &company); err != nil {
			return err
		}
		var links []db.Values
		for _, a := range amenities {
			if rng.IntN(4) == 0 {
				links = append(links, db.Values{"company_id": company.ID, "amenity_id": a.ID})
			}
		}
		if len(links) > 0 {
			if err := db.Table("amenity_company").Insert(ctx, links...); err != nil {
				return err
			}
		}
	}

	return nil
}

// weekHours is a company's opening hours as the KeyValue field stores them:
// weekdays, then a shorter Saturday, and Sunday closed or open.
func weekHours(kind int) string {
	open := []string{"09:00–18:00", "08:30–19:30", "10:00–22:00"}[kind]
	var pairs []string
	for _, day := range []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday"} {
		pairs = append(pairs, fmt.Sprintf(`{"key":%q,"value":%q}`, day, open))
	}
	pairs = append(pairs, `{"key":"Saturday","value":"10:00–16:00"}`)
	if kind == 2 {
		pairs = append(pairs, `{"key":"Sunday","value":"12:00–20:00"}`)
	} else {
		pairs = append(pairs, `{"key":"Sunday","value":"Closed"}`)
	}
	return "[" + strings.Join(pairs, ",") + "]"
}

var features = map[string][]string{
	"Restaurant":  {"takeaway", "terrace", "parking", "vegetarian menu", "reservations"},
	"Café":        {"wifi", "terrace", "power outlets", "vegan", "pet friendly"},
	"Auto repair": {"spare parts", "tyres", "bodywork", "appointments"},
	"Hair salon":  {"appointments", "women", "men", "skincare"},
	"Grocery":     {"24/7", "home delivery", "organic"},
	"Pharmacy":    {"late night", "skincare"},
}

func slugify(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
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

var logoColors = [][2]string{
	{"#e8ecfc", "#3b5bdb"}, {"#e3f2e8", "#237a4b"}, {"#fbf0dc", "#94590a"},
	{"#fdecea", "#b42318"}, {"#efe9fb", "#6741d9"}, {"#e3f4f6", "#0c7085"},
}

// initialsLogo draws a square SVG with the first letters of a name's first
// two words, in one of logoColors.
func initialsLogo(name string, color int) []byte {
	var initials []rune
	for _, word := range strings.Fields(name) {
		if r := []rune(word); len(r) > 0 && len(initials) < 2 {
			initials = append(initials, unicode.ToUpper(r[0]))
		}
	}
	c := logoColors[color]
	return fmt.Appendf(nil, `<svg xmlns="http://www.w3.org/2000/svg" width="96" height="96" viewBox="0 0 96 96">`+
		`<rect width="96" height="96" rx="20" fill="%s"/>`+
		`<text x="48" y="60" text-anchor="middle" font-family="IBM Plex Sans,Segoe UI,Arial,sans-serif" font-size="36" font-weight="600" fill="%s">%s</text></svg>`,
		c[0], c[1], string(initials))
}

// dialCodes are each city's country and area code. Seeded numbers use the
// 555 exchange, so they read as obviously fake.
var dialCodes = map[string]string{
	"Amsterdam": "+31 20", "Berlin": "+49 30", "Lisbon": "+351 21", "London": "+44 20",
	"Madrid": "+34 91", "Paris": "+33 1", "Prague": "+420 2", "Vienna": "+43 1",
}

func fakePhone(city string, line int) string {
	return fmt.Sprintf("%s 555 %04d", dialCodes[city], line)
}

// branchesFor gives one company in four one to three branches, as the
// panel's Repeater stores them.
func branchesFor(i int, name string) string {
	r := rand.New(rand.NewPCG(74, uint64(i)))
	if r.IntN(4) != 0 {
		return ""
	}
	cities := []string{"London", "Berlin", "Paris", "Madrid", "Amsterdam", "Vienna"}
	type branch struct {
		Name   string `json:"name"`
		City   string `json:"city"`
		Phone  string `json:"phone,omitempty"`
		Sunday bool   `json:"sunday"`
	}
	var list []branch
	for n := range 1 + r.IntN(3) {
		city := cities[r.IntN(len(cities))]
		list = append(list, branch{
			Name:   fmt.Sprintf("%s – %s", name, []string{"Downtown", "Riverside", "Old Town"}[n]),
			City:   city,
			Phone:  fakePhone(city, r.IntN(10000)),
			Sunday: r.IntN(2) == 0,
		})
	}
	out, _ := json.Marshal(list)
	return string(out)
}

// orderDetails fills the order fields from the company's number alone, so
// the rest of the seeded data stays as it was.
func orderDetails(i int, c *models.Company) {
	if i%3 != 0 {
		minimum := int64(500 + (i%8)*250) // 5.00 to 22.50
		c.MinOrder = &minimum
	}
	opens := fmt.Sprintf("%02d:%02d", 7+i%4, (i%2)*30)
	c.OpensAt = &opens
	methods := [][]string{{"card", "cash"}, {"card", "contactless"}, {"card", "cash", "contactless"}, {"invoice"}}[i%4]
	text, _ := json.Marshal(methods)
	payments := string(text)
	c.Payments = &payments
}
