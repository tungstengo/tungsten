package admin

import (
	"slices"
	"testing"

	"github.com/tungstengo/tungsten/admin/field"
)

// What is ticked is what is stored, also where one option is called what
// another one's value is. A file may name an option by its label.
func TestATickedOptionIsTheOneStored(t *testing.T) {
	floors := fieldDef(field.CheckboxList("floors").Options([]field.Option{{Value: "1", Label: "2"}, {Value: "2", Label: "3"}, {Value: "3", Label: "Roof"}}))
	for _, c := range []struct{ sent, want []string }{
		{[]string{"2"}, []string{"2"}},
		{[]string{"3", "1"}, []string{"3", "1"}},
		{[]string{"roof"}, []string{"3"}},
	} {
		list, errs := checkedList(slices.Clone(c.sent)), fieldErrors{}
		checkTicked(floors, list, errs)
		if len(errs) > 0 || !slices.Equal(list, c.want) {
			t.Errorf("%v is stored as %v (%v), want %v", c.sent, list, errs, c.want)
		}
	}
	errs := fieldErrors{}
	if checkTicked(floors, checkedList{"4"}, errs); len(errs) == 0 {
		t.Error("an option that is not there is taken")
	}
}
