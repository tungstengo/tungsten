package admin_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/webtest"

	"github.com/tungstengo/tungsten/admin"
	"github.com/tungstengo/tungsten/admin/column"
	"github.com/tungstengo/tungsten/admin/field"
)

func TestUploadImage(t *testing.T) {
	client := newApp(t, allow)

	res := client.Upload("/admin/api/upload?resource=companies&field=logo", nil, webtest.FakeImage("file", "logo.png", 64, 64)).
		AssertCreated()

	path := jsonField(t, res, "path")
	if !strings.HasPrefix(path, "admin/companies/") || !strings.HasSuffix(path, ".png") {
		t.Fatalf("path = %q, want admin/companies/….png", path)
	}
	if strings.Contains(path, "logo") {
		t.Errorf("stored name %q reuses the browser's file name", path)
	}
	if url := jsonField(t, res, "url"); !strings.Contains(url, path) {
		t.Errorf("url %q does not point at %q", url, path)
	}
	client.Disk("public").AssertExists(path)
}

// scannedCompanies takes scans of any size up to the panel's own limit, and
// brochures of at most 20 MB.
type scannedCompanies struct{ admin.Base[Company] }

func (scannedCompanies) Meta() admin.Meta       { return admin.Meta{Slug: "companies"} }
func (scannedCompanies) Table() []column.Column { return []column.Column{column.Text("name")} }
func (scannedCompanies) Form() []field.Field {
	return []field.Field{field.Text("name"), field.File("logo").MaxKB(0), field.File("brochure").MaxKB(20 << 10)}
}

// Laravel for Go takes 16 MB in a request unless the route says otherwise.
func TestUploadsOver16MB(t *testing.T) {
	client := newAuthApp(t, func(c *admin.Config) { c.Resources = []admin.Resource{scannedCompanies{}} })
	pdf := func(mb int) webtest.File {
		return webtest.File{Field: "file", Name: "scan.pdf", Content: append([]byte("%PDF-1.4\n"), make([]byte, mb<<20)...)}
	}
	// Someone who may not use the panel is refused all the same.
	client.Upload("/admin/api/upload?resource=companies&field=logo", nil, pdf(18)).AssertUnauthorized()

	signIn(t, client, "admin@example.com")
	client.Upload("/admin/api/upload?resource=companies&field=logo", nil, pdf(24)).AssertCreated()
	client.Upload("/admin/api/upload?resource=companies&field=brochure", nil, pdf(18)).AssertCreated()
	// Each field still keeps to its own limit.
	client.Upload("/admin/api/upload?resource=companies&field=brochure", nil, pdf(24)).
		AssertUnprocessable().AssertJSONPath("errors.file.0.rule", "max_size").AssertJSONPath("errors.file.0.value", 20<<10)
}

func TestUploadRejects(t *testing.T) {
	client := newApp(t, allow)

	// A PDF renamed .png is still a PDF: the type comes from the bytes.
	pdf := webtest.File{Field: "file", Name: "logo.png", Content: []byte("%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\ntrailer << /Root 1 0 R >>\n%%EOF\n")}
	client.Upload("/admin/api/upload?resource=companies&field=logo", nil, pdf).
		AssertUnprocessable().AssertJSONPath("errors.file.0.rule", "image")

	// And bytes of no known kind are refused anywhere: the list of file
	// types is a list of what is allowed, not of what is not.
	client.Upload("/admin/api/upload?resource=companies&field=brochure", nil, webtest.FakeFile("file", "notes.pdf", 1)).
		AssertUnprocessable().AssertJSONPath("errors.file.0.rule", "file_type")
	rss := webtest.File{Field: "file", Name: "feed.pdf", Content: []byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>x</title></channel></rss>`)}
	client.Upload("/admin/api/upload?resource=companies&field=brochure", nil, rss).
		AssertUnprocessable().AssertJSONPath("errors.file.0.rule", "file_type")

	client.Upload("/admin/api/upload?resource=companies&field=brochure", nil, webtest.FakeFile("file", "big.pdf", 6)).
		AssertUnprocessable().AssertJSONPath("errors.file.0.rule", "max_size").AssertJSONPath("errors.file.0.value", 1)
	// A body far over the limit is refused before it is read, the same way.
	client.Upload("/admin/api/upload?resource=companies&field=brochure", nil, webtest.FakeFile("file", "huge.pdf", 512)).
		AssertUnprocessable().AssertJSONPath("errors.file.0.rule", "max_size").AssertJSONPath("errors.file.0.value", 1)

	client.Upload("/admin/api/upload?resource=companies&field=logo", nil).
		AssertUnprocessable().AssertJSONPath("errors.file.0.rule", "required")

	client.Upload("/admin/api/upload?resource=companies&field=name", nil, webtest.FakeImage("file", "a.png", 8, 8)).AssertNotFound()
	client.Upload("/admin/api/upload?resource=nope&field=logo", nil, webtest.FakeImage("file", "a.png", 8, 8)).AssertNotFound()
	newApp(t, nil).Upload("/admin/api/upload?resource=companies&field=logo", nil, webtest.FakeImage("file", "a.png", 8, 8)).AssertUnauthorized()
}

func TestUploadRejectsActiveContent(t *testing.T) {
	client := newApp(t, allow)
	html := webtest.File{Field: "file", Name: "brochure.pdf", Content: []byte("<!DOCTYPE html><html><body><script>alert(1)</script></body></html>")}
	client.Upload("/admin/api/upload?resource=companies&field=brochure", nil, html).
		AssertUnprocessable().AssertJSONPath("errors.file.0.rule", "file_type")
	svg := webtest.File{Field: "file", Name: "logo.png", Content: []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)}
	client.Upload("/admin/api/upload?resource=companies&field=logo", nil, svg).
		AssertUnprocessable().AssertJSONPath("errors.file.0.rule", "file_type")
}

func TestFilePathsInForms(t *testing.T) {
	client := newApp(t, allow)
	uploaded := client.Upload("/admin/api/upload?resource=companies&field=logo", nil, webtest.FakeImage("file", "logo.png", 16, 16)).
		AssertCreated()
	path := jsonField(t, uploaded, "path")

	client.PostJSON("/admin/api/r/companies", map[string]any{"name": "Mavi", "city": "Bursa", "logo": path}).AssertCreated()
	client.AssertDatabaseHas("companies", db.Values{"name": "Mavi", "logo": path})

	client.GetJSON("/admin/api/r/companies/1").AssertOK().
		AssertJSONPath("data.logo", path).
		AssertJSONPath("urls.logo", "http://example.com/storage/"+path)

	// The path holds dots, so read the label map directly rather than by dot path.
	list := client.GetJSON("/admin/api/r/companies").AssertOK()
	var page struct {
		Labels map[string]map[string]string `json:"labels"`
	}
	if err := json.Unmarshal([]byte(list.Body), &page); err != nil {
		t.Fatal(err)
	}
	if got := page.Labels["logo"][path]; got != "http://example.com/storage/"+path {
		t.Errorf("list image url = %q", got)
	}

	for _, bad := range []string{"../.env", "/etc/passwd", `admin\..\x`, "a/../../b"} {
		client.PatchJSON("/admin/api/r/companies/1", map[string]any{"logo": bad}).
			AssertUnprocessable().AssertJSONPath("errors.logo.0.rule", "file_path")
	}
}

func jsonField(t *testing.T, res *webtest.Response, key string) string {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal([]byte(res.Body), &body); err != nil {
		t.Fatalf("response is not JSON: %v\n%s", err, res.Body)
	}
	s, _ := body[key].(string)
	return s
}

// One user may not fill the disk by uploading in a loop.
func TestUploadsAreRateLimited(t *testing.T) {
	// The clock stands still, so the minute cannot turn in the middle.
	client := newApp(t, allow).Freeze()
	upload := func() *webtest.Response {
		return client.Upload("/admin/api/upload?resource=companies&field=logo", nil, webtest.FakeImage("file", "logo.png", 4, 4))
	}
	for range 60 {
		upload().AssertCreated()
	}
	upload().AssertTooManyRequests()
	client.Travel(time.Minute)
	upload().AssertCreated()
}
