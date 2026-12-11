package admin_test

import (
	"strconv"
	"testing"
)

func TestSchemaHasDetailAndRelations(t *testing.T) {
	client := newApp(t, allow)

	client.GetJSON("/admin/api/schema").AssertOK().
		AssertJSONPath("resources.0.detail.0.name", "name").
		AssertJSONCount("resources.0.relations", 0).
		AssertJSONPath("resources.1.relations.0.resource", "companies").
		AssertJSONPath("resources.1.relations.0.foreign_key", "category_id").
		AssertJSONPath("resources.1.relations.0.label", "Companies")
}

func TestViewRecord(t *testing.T) {
	client := newApp(t, allow)
	cafe, _ := directory(t, client)

	client.GetJSON("/admin/api/view/companies/1").AssertOK().
		AssertJSONPath("data.name", "Ada Cafe").
		AssertJSONPath("data.category_id", cafe).
		AssertJSONPath("labels.category_id."+strconv.FormatInt(cafe, 10), "Cafe").
		AssertJSONPath("columns.0.name", "name").
		AssertDontSee("api_token")

	// Read-only resources have a detail page too...
	client.GetJSON("/admin/api/view/categories/"+strconv.FormatInt(cafe, 10)).AssertOK().AssertJSONPath("data.name", "Cafe")

	client.GetJSON("/admin/api/view/companies/999").AssertNotFound()
	client.GetJSON("/admin/api/view/nope/1").AssertNotFound()
	newApp(t, nil).GetJSON("/admin/api/view/companies/1").AssertUnauthorized()
}

func TestRelationList(t *testing.T) {
	client := newApp(t, allow)
	cafe, garage := directory(t, client)

	client.GetJSON("/admin/api/r/companies?parent=categories&parent_id="+strconv.FormatInt(cafe, 10)).AssertOK().
		AssertJSONPath("total", 3)
	client.GetJSON("/admin/api/r/companies?parent=categories&parent_id="+strconv.FormatInt(garage, 10)+"&filter%5Bpublished%5D=1").AssertOK().
		AssertJSONPath("total", 1)

	// Only declared relations, and only parents that exist...
	client.GetJSON("/admin/api/r/companies?parent=companies&parent_id=1").AssertNotFound()
	client.GetJSON("/admin/api/r/categories?parent=companies&parent_id=1").AssertNotFound()
	client.GetJSON("/admin/api/r/companies?parent=categories&parent_id=999").AssertNotFound()
	client.GetJSON("/admin/api/r/companies?parent=nope&parent_id=1").AssertNotFound()
}
