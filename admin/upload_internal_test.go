package admin

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"go.laravel.com/web"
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
