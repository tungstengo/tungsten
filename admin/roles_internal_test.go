package admin

import (
	"context"
	"testing"
)

// The matrix refuses what it has no row for, so a part of the panel that is
// not a resource cannot slip past it by accident; the panel's own forms
// say what they are (panelForm) and keep their own checks.
func TestMatrixRefusesWhatItDoesNotKnow(t *testing.T) {
	g := &grants{role: "editor", set: map[[2]string]bool{{"companies", "view"}: true}, resources: map[string]bool{"companies": true}}
	ctx := context.WithValue(context.Background(), grantsKey{}, g)

	if err := matrixAllows(ctx, "companies", OpView); err != nil {
		t.Errorf("a granted operation was refused: %v", err)
	}
	if matrixAllows(ctx, "companies", OpDelete) == nil {
		t.Error("an operation the role lacks was allowed")
	}
	if matrixAllows(ctx, "reports", OpView) == nil {
		t.Error("a slug outside the matrix was allowed")
	}

	super := &grants{role: "admin", super: true}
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
