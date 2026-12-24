package impersonate

import (
	"testing"
	"time"
)

type stamps struct{ DeletedAt *time.Time }

type audit struct {
	DeletedAt *time.Time `db:"audited_at"`
}

// The column is found as Laravel for Go names it: by the field, by its db
// tag, or inside an embedded struct.
func TestInTrash(t *testing.T) {
	now := time.Now()
	for name, c := range map[string]struct {
		user any
		want bool
	}{
		"no such column": {&struct{ Name string }{"Ada"}, false},
		"not deleted":    {&struct{ DeletedAt *time.Time }{}, false},
		"deleted":        {&struct{ DeletedAt *time.Time }{&now}, true},
		"by its tag": {&struct {
			Gone *time.Time `db:"deleted_at,readonly"`
		}{&now}, true},
		"embedded":               {&struct{ stamps }{stamps{&now}}, true},
		"embedded, not deleted":  {&struct{ stamps }{}, false},
		"an embedded nil":        {&struct{ *stamps }{}, false},
		"another column's field": {&struct{ audit }{audit{&now}}, false},
		"not a struct":           {new(string), false},
	} {
		if got := inTrash(c.user); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
