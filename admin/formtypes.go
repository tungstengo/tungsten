package admin

import (
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/tungstengo/tungsten/admin/internal/def"
)

// minorUnits is a checked Money value: the amount times 10^digits, as the
// integer column stores it.
type minorUnits int64

// moneyOf reads a Money value. A number is minor units already (what the
// panel's form and the JSON API send); a string is an amount as a person
// writes it, "12.50", "12,5" or "1.234,50", read without floating point.
func moneyOf(spec def.Field, raw any) (any, string) {
	switch v := raw.(type) {
	case float64:
		if v != math.Trunc(v) || math.Abs(v) > 1<<53 {
			return nil, "integer"
		}
		return minorUnits(v), ""
	case int:
		return minorUnits(v), ""
	case int64:
		return minorUnits(v), ""
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return nil, ""
		}
		n, ok := parseAmount(s, spec.MinorDigits())
		if !ok {
			return nil, "money"
		}
		return n, ""
	}
	return nil, "money"
}

// parseAmount turns "1,234.50" into 123450 for two digits. Of "," and ".",
// the last one is the decimal point when both appear; one alone is a
// thousands separator only when it groups the digits in threes ("1.234",
// "12,345,678") and, appearing once, the currency does not have three
// decimals. Anything else that is not a plain decimal ("12.50.00",
// "1,23.45", ",500") is refused rather than guessed.
func parseAmount(s string, digits int) (minorUnits, bool) {
	s = strings.NewReplacer(" ", "", " ", "", "_", "", "'", "").Replace(s)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(strings.TrimPrefix(s, "-"), "+")

	whole, frac := s, ""
	dot, comma := strings.LastIndex(s, "."), strings.LastIndex(s, ",")
	point := max(dot, comma)
	if dot >= 0 && comma >= 0 {
		sep := ","
		if comma > dot {
			sep = "."
		}
		if strings.Contains(s[:point], sep) && !grouped(s[:point], sep) {
			return 0, false
		}
		whole, frac = strings.ReplaceAll(s[:point], sep, ""), s[point+1:]
	} else if point >= 0 {
		sep := s[point : point+1]
		many := strings.Count(s, sep) > 1
		switch {
		case grouped(s, sep) && (many || digits != 3):
			whole = strings.ReplaceAll(s, sep, "")
		case many:
			return 0, false
		default:
			whole, frac = s[:point], s[point+1:]
		}
	}
	if whole == "" && frac == "" || len(frac) > digits || !allDigits(whole) || !allDigits(frac) {
		return 0, false
	}
	frac += strings.Repeat("0", digits-len(frac))
	n, err := strconv.ParseInt(whole+frac, 10, 64)
	if err != nil || n > 1<<53 {
		return 0, false
	}
	if neg {
		n = -n
	}
	return minorUnits(n), true
}

var (
	groupedDots   = regexp.MustCompile(`^[1-9]\d{0,2}(?:\.\d{3})+$`)
	groupedCommas = regexp.MustCompile(`^[1-9]\d{0,2}(?:,\d{3})+$`)
)

// grouped reports whether s is digits in groups of three split by sep,
// the first group of one to three without a leading zero.
func grouped(s, sep string) bool {
	if sep == "." {
		return groupedDots.MatchString(s)
	}
	return groupedCommas.MatchString(s)
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// amount is a minor-units value in whole units, for Min and Max.
func (m minorUnits) amount(digits int) float64 {
	return float64(m) / math.Pow10(digits)
}

var timePattern = regexp.MustCompile(`^([01]?\d|2[0-3])[:.]([0-5]\d)(?::([0-5]\d))?$`)

// timeOf reads a Time value, "9:30", "09.30" or "09:30:15", as "09:30"
// (seconds kept when given).
func timeOf(raw any) (any, string) {
	s, ok := raw.(string)
	if !ok {
		return nil, "time"
	}
	if s = strings.TrimSpace(s); s == "" {
		return nil, ""
	}
	m := timePattern.FindStringSubmatch(s)
	if m == nil {
		return nil, "time"
	}
	out := pad2(m[1]) + ":" + m[2]
	if m[3] != "" {
		out += ":" + m[3]
	}
	return out, ""
}

func pad2(s string) string {
	if len(s) == 1 {
		return "0" + s
	}
	return s
}

// checkedList is a CheckboxList's values, stored as a JSON array.
type checkedList []string

// checkedOf reads a CheckboxList value: a list, its JSON text, or "a, b"
// (a CSV cell). No values is nil, an empty column.
func checkedOf(raw any, most int) (any, string) {
	var items []any
	switch v := raw.(type) {
	case []any:
		items = v
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return nil, ""
		}
		if strings.HasPrefix(s, "[") {
			if err := json.Unmarshal([]byte(s), &items); err != nil {
				return nil, "in"
			}
		} else {
			for _, part := range strings.Split(s, ",") {
				items = append(items, part)
			}
		}
	default:
		return nil, "in"
	}
	picked := make([]string, 0, len(items))
	for _, item := range items {
		var s string
		switch v := item.(type) {
		case string:
			s = v
		case float64:
			s = strconv.FormatFloat(v, 'f', -1, 64)
		case bool:
			s = strconv.FormatBool(v)
		default:
			return nil, "in"
		}
		picked = append(picked, s)
	}
	out := checkedList(distinct(picked))
	if len(out) > most {
		return nil, "max_items"
	}
	if len(out) == 0 {
		return nil, ""
	}
	return out, ""
}
