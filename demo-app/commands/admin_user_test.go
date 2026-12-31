package commands

import (
	"os"
	"path/filepath"
	"testing"
)

// The file is what the panel's installer writes into an app (its template is
// admin/internal/install/makeuser.go.tmpl), so this holds for those too. An
// address added after a note was part of the note: the command said that it
// was added, and it was not let in.
func TestAddAdminEmail(t *testing.T) {
	for was, want := range map[string]string{
		"":                                 "ADMIN_EMAILS=bo@example.com\n",
		"APP_NAME=Shop":                    "APP_NAME=Shop\nADMIN_EMAILS=bo@example.com\n",
		"ADMIN_EMAILS=\nA=1\n":             "ADMIN_EMAILS=bo@example.com\nA=1\n",
		"ADMIN_EMAILS=ada@example.com\n":   "ADMIN_EMAILS=ada@example.com,bo@example.com\n",
		"ADMIN_EMAILS=\"ada@example.com\"": "ADMIN_EMAILS=ada@example.com,bo@example.com",
		"ADMIN_EMAILS=ada@example.com # the owner\nA=1":     "ADMIN_EMAILS=ada@example.com,bo@example.com # the owner\nA=1",
		"ADMIN_EMAILS=\"ada@example.com\" # the owner":      "ADMIN_EMAILS=ada@example.com,bo@example.com # the owner",
		"ADMIN_EMAILS= # nobody yet":                        "ADMIN_EMAILS=bo@example.com # nobody yet",
		"ADMIN_EMAILS=ada@example.com # not bo@example.com": "ADMIN_EMAILS=ada@example.com,bo@example.com # not bo@example.com",
	} {
		path := filepath.Join(t.TempDir(), ".env")
		if err := os.WriteFile(path, []byte(was), 0o644); err != nil {
			t.Fatal(err)
		}
		if added, err := addAdminEmail(path, "bo@example.com"); err != nil || !added {
			t.Errorf("%q: added = %v, %v", was, added, err)
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%q became %q, not %q", was, got, want)
		}
		// Asked again, it is there already.
		if added, err := addAdminEmail(path, "bo@example.com"); err != nil || added {
			t.Errorf("%q: added twice (%v)", want, err)
		}
	}
}
