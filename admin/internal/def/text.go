package def

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Humanize turns a column name into a header: "created_at" → "Created at".
func Humanize(name string) string {
	s := strings.TrimSuffix(name, "_id")
	s = strings.ReplaceAll(s, "_", " ")
	if s == "" {
		return name
	}
	first, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(first)) + s[size:]
}

// MinorDigits is how many digits a currency has after the point: 2 for
// most, 0 for currencies such as JPY, 3 for such as KWD. An amount in
// minor units is the amount times 10^MinorDigits.
func MinorDigits(currency string) int {
	switch strings.ToUpper(currency) {
	case "BIF", "CLP", "DJF", "GNF", "ISK", "JPY", "KMF", "KRW", "PYG", "RWF", "UGX", "UYI", "VND", "VUV", "XAF", "XOF", "XPF":
		return 0
	case "BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND":
		return 3
	}
	return 2
}
