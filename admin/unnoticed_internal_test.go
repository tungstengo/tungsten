package admin

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"unicode/utf16"

	"go.laravel.com/vite"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

// As unnoticed_test.go, from inside the package.

func TestAPanelMakesOnlyTheTablesItUses(t *testing.T) {
	names := func(cfg Config) (out []string) {
		for _, m := range (&Panel{cfg: cfg}).migrations() {
			out = append(out, m.Name)
		}
		return out
	}
	if got := names(Config{}); len(got) != 0 {
		t.Errorf("a bare panel makes %v", got)
	}
	if got := names(Config{Settings: []field.Field{field.Text("name")}}); len(got) != 1 || got[0] != SettingsMigration {
		t.Errorf("one with settings makes %v", got)
	}
}

func TestAHeadingIsUnclearOnlyTwice(t *testing.T) {
	list := listHeadings{shared: []string{"Name"}}
	if list.unclear([]string{"Name", "City"}, 0) {
		t.Error("a heading that is there once is unclear")
	}
	if !list.unclear([]string{"Name", "NAME"}, 0) || list.unclear([]string{"City", "City"}, 0) {
		t.Error("a heading two columns share is unclear when it is there twice, and no other")
	}
}

func TestLowerASCII(t *testing.T) {
	if got := lowerASCII("AMZamz@[`{09.İ\u212a"); got != "amzamz@[`{09.İ\u212a" {
		t.Errorf("lowerASCII = %q", got)
	}
}

func TestARelationTakesItsResourcesLabel(t *testing.T) {
	p := &Panel{bySlug: map[string]Resource{"items": labelledItems{}}}
	res := relatedItems{relations: []Relation{HasMany("items", "name"), HasMany("items", "name").Label("Its things")}}
	if got := relationsOf(p, res); got[0].Label != "Goods" || got[1].Label != "Its things" {
		t.Errorf("the relations are %q and %q", got[0].Label, got[1].Label)
	}
}

type labelledItems struct{ Base[item] }

func (labelledItems) Meta() Meta { return Meta{Slug: "items", Label: "Goods"} }
func (labelledItems) Table() []column.Column {
	return []column.Column{column.Money("price").Currency("TRY")}
}

func TestTheCurrencyOfAColumn(t *testing.T) {
	if got := currencyOfColumn(labelledItems{}, "price"); got != "TRY" {
		t.Errorf("price is in %q", got)
	}
	if got := currencyOfColumn(labelledItems{}, "name"); got != "" {
		t.Errorf("name is in %q", got)
	}
}

// Bold in bold is no link in a link: nothing in it opens again.
func TestBoldInBoldIsNotTangled(t *testing.T) {
	if n := reopenedBy("<b>a</b><b>b<b>c<b>d</b></b></b>"); n != 0 {
		t.Errorf("%d tags open again", n)
	}
	if reopenedBy(`<a href="/a"><a href="/b">x</a>`) == 0 {
		t.Error("a link in a link opens nothing again")
	}
}

func TestADefaultLocaleIsNotNeeded(t *testing.T) {
	if got := (&Panel{}).defaultLocale(); got != "" {
		t.Errorf("a panel in one language has the content language %q", got)
	}
	if got := (&Panel{cfg: Config{ContentLocales: []string{"tr", "en"}}}).defaultLocale(); got != "tr" {
		t.Errorf("the default is %q", got)
	}
}

// A change nobody may read of is no change with nothing in it.
func TestAChangeWithNothingToShow(t *testing.T) {
	hide := func(string, json.RawMessage) json.RawMessage { return nil }
	for action, changes := range map[string]string{activityUpdated: `{"a":{"from":1,"to":2}}`, "created": `{"a":1}`} {
		if got := eachLogged(action, json.RawMessage(changes), hide); got != nil {
			t.Errorf("%s: %s", action, got)
		}
	}
}

func TestPairsHaveAnEnd(t *testing.T) {
	pairs := func(n int) any {
		out := make([]any, n)
		for i := range out {
			out[i] = map[string]any{"key": strings.Repeat("k", i+1), "value": "v"}
		}
		return out
	}
	if _, rule := keyValues(pairs(maxListItems)); rule != "" {
		t.Errorf("%d pairs break the rule %q", maxListItems, rule)
	}
	if _, rule := keyValues(pairs(maxListItems + 1)); rule != "max_items" {
		t.Errorf("one more breaks %q", rule)
	}
}

// Excel counts a character past U+FFFF as two.
func TestACellOfEmoji(t *testing.T) {
	got := cellText(strings.Repeat("😀", maxCellText))
	if n := len(utf16.Encode([]rune(got))); n > maxCellText || n < maxCellText-1 || !strings.HasSuffix(got, "😀…") {
		t.Errorf("the cell holds %d of %d", n, maxCellText)
	}
	for name, want := range map[string]string{"Items": "Items", "": "Sheet1", strings.Repeat("ş", 31): strings.Repeat("ş", 31), strings.Repeat("ş", 32): strings.Repeat("ş", 31)} {
		if got := sheetTitle(name); got != want {
			t.Errorf("the sheet of %q is %q", name, got)
		}
	}
}

func TestAPhotosOrientationIsFound(t *testing.T) {
	tag := func(id, value byte) []byte { return []byte{0x01, id, 0, 3, 0, 0, 0, 1, 0, value, 0, 0} }
	photo := func(magic byte, tags ...[]byte) []byte {
		exif := append([]byte("Exif\x00\x00"), 'M', 'M', 0, magic, 0, 0, 0, 8, 0, byte(len(tags)))
		exif = append(exif, bytes.Join(tags, nil)...)
		// Fill bytes may stand before a marker.
		jpg := append([]byte{0xff, 0xd8, 0xff, 0xff, 0xff, 0xe1, 0, byte(len(exif) + 2)}, exif...)
		return append(jpg, 0xff, 0xd9)
	}
	for name, c := range map[string]struct {
		raw  []byte
		want int
	}{
		"alone":           {photo(42, tag(0x12, 6)), 6},
		"after another":   {photo(42, tag(0x0f, 3), tag(0x12, 8)), 8},
		"not there":       {photo(42, tag(0x0f, 3)), 1},
		"not a TIFF file": {photo(43, tag(0x12, 6)), 1},
	} {
		if got := jpegOrientation(c.raw); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}

func TestAnAmountHasAllItsDigits(t *testing.T) {
	for _, c := range []struct {
		units  int64
		digits int
		want   string
	}{{0, 2, "0.00"}, {5, 2, "0.05"}, {50, 2, "0.50"}, {-50, 2, "-0.50"}, {1250, 2, "12.50"}, {500, 3, "0.500"}, {50, 0, "50"}} {
		if got := amountText(c.units, c.digits); got != c.want {
			t.Errorf("%d with %d digits is %q, want %q", c.units, c.digits, got, c.want)
		}
	}
}

func TestThePanelsIcon(t *testing.T) {
	for want, cfg := range map[string]Config{`fill="#1c1b19"`: {}, `fill="#9a5b00"`: {Color: "#9a5b00"}, ">Ş</text>": {Brand: "« şirket »"}} {
		raw, err := url.PathUnescape(string((&Panel{cfg: cfg}).favicon()))
		if err != nil || !strings.Contains(raw, want) {
			t.Errorf("%+v has the icon %s, want %s", cfg.Color, raw, want)
		}
	}
}

// The app's own policy governs its pages: a nonce of the panel's would
// leave the panel's script out.
func TestTheAppsNonceIsTheOneUsed(t *testing.T) {
	r := &web.Request{Request: httptest.NewRequest("GET", "/", nil)}
	if got := nonceFor(r.WithContext(vite.WithCSPNonce(r.Context(), "of-the-app"))); got != "of-the-app" {
		t.Errorf("the nonce is %q", got)
	}
	if a, b := nonceFor(r), nonceFor(r); a == b || len(a) < 20 {
		t.Errorf("two requests have the nonces %q and %q", a, b)
	}
}

// A count that is done is no longer one to wait for.
func TestACountThatIsDoneIsForgotten(t *testing.T) {
	c := newCountCache()
	countFor(c, "ada", 1)
	_, _ = remembered(withCountCache(t.Context(), c, "ada"), "items", "count", "select 2", nil, func() (int, error) { return 0, errors.New("no") })
	if len(c.flights) != 0 {
		t.Errorf("%d counts are still under way", len(c.flights))
	}
}
