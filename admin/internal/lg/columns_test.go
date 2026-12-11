package lg

import "testing"

func TestSnakeCase(t *testing.T) {
	for in, want := range map[string]string{
		"ID":          "id",
		"UserID":      "user_id",
		"CreatedAt":   "created_at",
		"GitHubToken": "git_hub_token",
		"HTMLBody":    "html_body",
		"Address2":    "address2",
	} {
		if got := SnakeCase(in); got != want {
			t.Errorf("SnakeCase(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValues(t *testing.T) {
	note := "hi"
	type model struct {
		ID       int64
		Name     string
		IsAdmin  bool    `db:"admin"`
		Password string  `db:"-"`
		Note     *string `db:"note,default"`
		Missing  *string
		Author   *struct{} `model:"belongs_to"`
	}

	got := Values(&model{ID: 1, Name: "Ada", IsAdmin: true, Password: "x", Note: &note},
		[]string{"id", "name", "admin", "password", "note", "missing", "author"})

	want := map[string]any{"id": int64(1), "name": "Ada", "admin": true, "note": "hi", "missing": nil}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
}

func TestEscapeLike(t *testing.T) {
	if got := EscapeLike("50%_off!"); got != "50!%!_off!!" {
		t.Fatalf("EscapeLike = %q", got)
	}
}
