package lg

import "testing"

// Table reads the model's table from its own query: a framework release
// that changes the query's shape must fail here, not in a join.
func TestSelectTable(t *testing.T) {
	for sql, want := range map[string]string{
		`select "companies".* from "companies"`:                               `"companies"`,
		`select "companies"."id", "companies"."from" from "companies"`:        `"companies"`,
		"select `companies`.`id`, `companies`.`name` from `companies`":        "`companies`",
		`SELECT "gifts"."id" FROM "gifts" WHERE "gifts"."deleted_at" IS NULL`: `"gifts"`,
	} {
		m := selectTable.FindStringSubmatch(sql)
		if m == nil || m[1] != want {
			t.Errorf("selectTable(%q) = %v, want %s", sql, m, want)
		}
	}
}
