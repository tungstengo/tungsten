package admin

import (
	"strings"
	"testing"

	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

type hours struct {
	ID    int64
	Hours string
}

type cappedHours struct {
	Base[hours]
	field field.Field
}

func (cappedHours) Meta() Meta             { return Meta{Slug: "shops"} }
func (cappedHours) Table() []column.Column { return []column.Column{column.Text("hours")} }
func (c cappedHours) Form() []field.Field  { return []field.Field{c.field} }

// Max on a KeyValue bounds nothing: the app is told to use MaxItems, rather
// than take any number of pairs it meant to cap.
func TestKeyValueTakesMaxItemsNotMax(t *testing.T) {
	check := func(f field.Field) error {
		return (&Panel{cfg: Config{Resources: []Resource{cappedHours{field: f}}}}).checkForms()
	}
	if err := check(field.KeyValue("hours").Max(7)); err == nil || !strings.Contains(err.Error(), "MaxItems") {
		t.Errorf("Max on a KeyValue passed: %v", err)
	}
	if err := check(field.KeyValue("hours").MaxItems(7)); err != nil {
		t.Errorf("MaxItems on a KeyValue was refused: %v", err)
	}
}
