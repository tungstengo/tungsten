package lg

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strings"

	"go.laravel.com/web"
)

// JSON is web.JSON for an answer that may hold what is in the database.
// SQLite keeps any bytes as a text, so a visitor who types some that are not
// text into a form of the app leaves a record that web.JSON refuses to
// encode, and with it every answer that names the record. Here such bytes
// become the sign for them, U+FFFD, as in a browser.
func JSON(value any) *web.Response { return web.JSON(anyBytes{value}) }

// anyBytes encodes its value as the framework would, bytes that are not
// text aside.
type anyBytes struct{ value any }

func (a anyBytes) MarshalJSONTo(enc *jsontext.Encoder) error {
	return json.MarshalEncode(enc, a.value, jsontext.AllowInvalidUTF8(true))
}

// Text is s with the sign for bytes that are not text in their place.
func Text(s string) string { return strings.ToValidUTF8(s, "\uFFFD") }
