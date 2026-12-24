package admin

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin/field"
)

// unread fails the test if the body is read at all.
type unread struct{ t *testing.T }

func (u unread) Read([]byte) (int, error) {
	u.t.Error("the body of an oversized request was read")
	return 0, io.EOF
}

// A request whose Content-Length is over the cap is refused before a byte
// of its body is read.
func TestOversizedUploadIsRefusedUnread(t *testing.T) {
	req := httptest.NewRequest("POST", "/admin/api/upload", strings.NewReader(""))
	req.Body = io.NopCloser(unread{t})
	req.ContentLength = 2 << 30
	tooBig, err := bindCapped(&web.Request{Request: req}, 1<<20, &struct{}{})
	if !tooBig || err != nil {
		t.Fatalf("tooBig = %v, err = %v", tooBig, err)
	}
}

// The route takes no more than the panel's fields need: what it takes is
// read for strangers too.
func TestUploadRoom(t *testing.T) {
	for name, c := range map[string]struct {
		form []field.Field
		want int64
	}{
		"no files":  {[]field.Field{field.Text("name")}, 0},
		"defaults":  {[]field.Field{field.File("logo"), field.Media("photos")}, 0},
		"16 MB":     {[]field.Field{field.File("scan").MaxKB(16 << 10)}, 16<<20 + multipartSlack},
		"the most":  {[]field.Field{field.File("scan").MaxKB(20 << 10), field.Media("film").MaxKB(200 << 10)}, 200<<20 + multipartSlack},
		"unlimited": {[]field.Field{field.File("scan").MaxKB(0)}, 64<<20 + multipartSlack},
	} {
		p := &Panel{cfg: Config{Resources: []Resource{editableItems{form: c.form}}}}
		if got := p.uploadRoom(); got != c.want {
			t.Errorf("%s: %d bytes, want %d", name, got, c.want)
		}
	}
}
