package admin_test

import (
	"encoding/json"
	"testing"

	"go.laravel.com/db"
)

func TestEditConflict(t *testing.T) {
	client := newApp(t, allow)
	seed(t, client, 1)

	var record struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal([]byte(client.GetJSON("/admin/api/r/companies/1").AssertOK().Body), &record); err != nil {
		t.Fatal(err)
	}
	version := record.Version
	if version == "" {
		t.Fatal("no version for a model with updated_at")
	}

	// Someone else saves first...
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"name": "Theirs", "_version": version}).AssertOK()

	// …so a save made on the old version is refused, and nothing changes.
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"name": "Mine", "_version": version}).
		AssertStatus(409).AssertJSONPath("message", "This record was changed after you opened it.")
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "name": "Theirs"})

	// Choosing to overwrite sends no version.
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"name": "Mine"}).AssertOK()
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "name": "Mine"})
}

func TestRadioCanBeCleared(t *testing.T) {
	client := newApp(t, allow)
	seed(t, client, 1)

	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"tier": "pro"}).AssertOK()
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "tier": "pro"})
	client.PatchJSON("/admin/api/r/companies/1", map[string]any{"tier": nil}).AssertOK()
	client.AssertDatabaseHas("companies", db.Values{"id": 1, "tier": nil})
}
