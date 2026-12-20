package install

import (
	"bytes"
	"go/format"
	"os"
	"testing"
)

// The demo app carries admin:make-user as the installer writes it, so CI
// compiles the template's output with the rest of the demo; this keeps the
// two the same.
func TestTheDemoCarriesTheMakeUserTemplate(t *testing.T) {
	var b bytes.Buffer
	if err := makeUserTemplate.Execute(&b, map[string]any{"Module": "app", "Name": true}); err != nil {
		t.Fatal(err)
	}
	want, err := format.Source(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../../demo-app/commands/admin_user.go")
	if os.IsNotExist(err) {
		t.Skip("no demo-app beside the module (a copy from the module proxy)")
	}
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
		t.Error("demo-app/commands/admin_user.go is not what the installer writes: delete it and run the installer in demo-app (go run ../admin/cmd/install), keeping only that file and the line in commands/commands.go")
	}
}
