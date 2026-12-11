package admin

import (
	"context"
	"testing"
)

func TestTagPoolsAndSlugs(t *testing.T) {
	for in, want := range map[string]string{"Vegan": "vegan", "  Gift   idea ": "gift-idea", "Çay & Kahve": "çay-kahve", "İstanbul": "istanbul", "ISTANBUL": "istanbul", "--": ""} {
		if got := tagSlug(in); got != want {
			t.Errorf("tagSlug(%q) = %q, want %q", in, got, want)
		}
	}
	// Each tenant has a pool of its own, so suggestions never cross.
	base := context.Background()
	london := context.WithValue(base, tenantKey{}, &tenantScope{current: Tenant{ID: "london"}})
	paris := context.WithValue(base, tenantKey{}, &tenantScope{current: Tenant{ID: "paris"}})
	if tagType(base, "topics") != "topics" || tagType(london, "topics") == tagType(paris, "topics") {
		t.Errorf("pools: %q %q %q", tagType(base, "topics"), tagType(london, "topics"), tagType(paris, "topics"))
	}
}
