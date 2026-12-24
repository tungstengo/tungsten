package admin

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tungstengo/tungsten/admin/internal/def"
)

// readers turn a JSON value into a field's Go value, one for each type of
// field that is not plain text. Each returns nil for an empty value, and
// the name of a rule when the value has the wrong shape.
var readers = map[string]func(spec def.Field, raw any) (any, string){
	"toggle":        func(_ def.Field, raw any) (any, string) { return toggleOf(raw) },
	"number":        func(_ def.Field, raw any) (any, string) { return numberOf(raw) },
	"date":          func(_ def.Field, raw any) (any, string) { return dateOf(raw) },
	"datetime":      func(_ def.Field, raw any) (any, string) { return momentOf(raw) },
	"time":          func(_ def.Field, raw any) (any, string) { return timeOf(raw) },
	"money":         moneyOf,
	"key_value":     func(_ def.Field, raw any) (any, string) { return keyValues(raw) },
	"checkbox_list": func(spec def.Field, raw any) (any, string) { return checkedOf(raw, mostItems(spec)) },
	"file":          fileOf,
	"rich_text":     func(_ def.Field, raw any) (any, string) { return richTextOf(raw) },
	"tags":          func(spec def.Field, raw any) (any, string) { return tagsOf(raw, mostItems(spec)) },
	"belongs_to":    func(_ def.Field, raw any) (any, string) { return belongsToOf(raw) },
}

// normalize converts a JSON value to the field's Go value; nil means empty.
// It returns a rule name when the value has the wrong shape.
func normalize(spec def.Field, raw any) (any, string) {
	if raw == nil {
		if spec.Type == "toggle" {
			return false, ""
		}
		return nil, ""
	}
	if read, ok := readers[spec.Type]; ok {
		return read(spec, raw)
	}
	return textOf(spec, raw)
}

// textOf reads what is kept as text: text, textarea, email, password,
// select, hidden. A password keeps the spaces around it.
func textOf(spec def.Field, raw any) (any, string) {
	var s string
	switch v := raw.(type) {
	case string:
		s = v
	case float64:
		s = strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		s = strconv.FormatBool(v)
	default:
		return nil, "string"
	}
	if spec.Type != "password" {
		s = strings.TrimSpace(s)
	}
	if s == "" {
		return nil, ""
	}
	return s, ""
}

func toggleOf(raw any) (any, string) {
	switch v := raw.(type) {
	case bool:
		return v, ""
	case string:
		switch strings.ToLower(v) {
		case "1", "true", "on", "yes":
			return true, ""
		case "0", "false", "off", "no", "":
			return false, ""
		}
	case float64:
		return v != 0, ""
	}
	return nil, "boolean"
}

func numberOf(raw any) (any, string) {
	switch v := raw.(type) {
	case float64:
		return v, ""
	// A Default written in Go, such as Default(1), is an int.
	case int:
		return float64(v), ""
	case int64:
		return float64(v), ""
	case float32:
		return float64(v), ""
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return nil, ""
		}
		n, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", "."), 64)
		if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
			return nil, "number"
		}
		return n, ""
	}
	return nil, "number"
}

// dateLayouts are the ways a date may be written: as browsers and APIs send
// it, and as a spreadsheet's CSV does.
var dateLayouts = []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02", "2006-01-02 15:04", "02.01.2006"}

func dateOf(raw any) (any, string) {
	s, ok := raw.(string)
	if !ok {
		return nil, "date"
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, ""
	}
	for _, layout := range dateLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t, ""
		}
	}
	return nil, "date"
}

// momentOf reads a date and time. The panel's form sends a moment; a time
// without a zone, from a program, is UTC.
func momentOf(raw any) (any, string) {
	v, rule := dateOf(raw)
	if t, ok := v.(time.Time); ok {
		return t.UTC(), rule
	}
	return v, rule
}

func fileOf(spec def.Field, raw any) (any, string) {
	if spec.Multiple {
		return fileListOf(raw)
	}
	s, ok := raw.(string)
	if !ok {
		return nil, "string"
	}
	if s = strings.TrimSpace(s); s == "" {
		return nil, ""
	}
	return s, ""
}

func richTextOf(raw any) (any, string) {
	s, ok := raw.(string)
	if !ok {
		return nil, "string"
	}
	if clean := sanitizeHTML(s); clean != "" {
		return clean, ""
	}
	return nil, ""
}

// tagsOf reads a list of at most most tags, or one text with commas between
// them.
func tagsOf(raw any, most int) (any, string) {
	var tags []string
	switch v := raw.(type) {
	case []any:
		for _, t := range v {
			s, ok := t.(string)
			if !ok {
				return nil, "string"
			}
			tags = append(tags, s)
		}
	case string:
		tags = strings.Split(v, ",")
	default:
		return nil, "string"
	}
	tags = distinct(tags)
	if len(tags) > most {
		return nil, "max_items"
	}
	for _, t := range tags {
		if utf8.RuneCountInString(t) > maxTagLength {
			return nil, "max_length"
		}
	}
	return joinTags(tags), ""
}

// belongsToOf reads the id of another record, as text.
func belongsToOf(raw any) (any, string) {
	switch v := raw.(type) {
	case float64:
		if v != math.Trunc(v) {
			return nil, "exists"
		}
		return strconv.FormatInt(int64(v), 10), ""
	case string:
		if strings.TrimSpace(v) == "" {
			return nil, ""
		}
		return strings.TrimSpace(v), ""
	}
	return nil, "exists"
}
