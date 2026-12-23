package admin

import (
	"context"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
)

// The matrix refuses what it has no row for, so a part of the panel that is
// not a resource cannot slip past it by accident; the panel's own forms
// say what they are (panelForm) and keep their own checks.
func TestMatrixRefusesWhatItDoesNotKnow(t *testing.T) {
	g := &grants{set: map[[2]string]bool{{"companies", "view"}: true}, resources: map[string]bool{"companies": true}}
	// A refusal is in the language of the user, which only an app knows.
	app := laraveltest.New(t, laravel.Options{}, laraveltest.Env(map[string]string{"DATABASE_URL": ""})).Context()
	ctx := context.WithValue(app, grantsKey{}, g)

	if err := matrixAllows(ctx, "companies", OpView); err != nil {
		t.Errorf("a granted operation was refused: %v", err)
	}
	if matrixAllows(ctx, "companies", OpDelete) == nil {
		t.Error("an operation the role lacks was allowed")
	}
	if matrixAllows(ctx, "reports", OpView) == nil {
		t.Error("a slug outside the matrix was allowed")
	}

	super := &grants{super: true}
	if err := matrixAllows(context.WithValue(context.Background(), grantsKey{}, super), "reports", OpView); err != nil {
		t.Errorf("the super role was refused: %v", err)
	}
	if err := matrixAllows(context.Background(), "reports", OpView); err != nil {
		t.Errorf("without a matrix, a slug was refused: %v", err)
	}

	var form Resource = formOnly[settingsModel]{slug: "settings"}
	if _, own := form.(panelForm); !own {
		t.Error("the panel's own form is not marked as one")
	}
}

// The error for a wrong grant names every operation there is.
func TestAWrongGrantNamesTheOperations(t *testing.T) {
	p := &Panel{cfg: Config{Roles: &Roles{Of: func(*web.Request) []string { return nil }, List: []Role{{Name: "editor", Grant: []string{"*:edit"}}}}}}
	err := p.checkRoles()
	if err == nil {
		t.Fatal("a grant of an unknown operation was taken")
	}
	for _, op := range matrixOps {
		if !strings.Contains(err.Error(), string(op)) {
			t.Errorf("%q does not name %s", err, op)
		}
	}
}
