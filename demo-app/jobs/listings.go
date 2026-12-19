package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"go.laravel.com/queue"

	"app/models"
	"app/services"
)

// CheckListing looks for what a company's listing lacks and warns about it,
// which the panel's log viewer then lists.
type CheckListing struct {
	Company models.Company `queue:"model"`
}

func (j CheckListing) Handle(ctx context.Context) error {
	c := j.Company
	var missing []string
	if strings.TrimSpace(c.Phone) == "" {
		missing = append(missing, "phone")
	}
	for name, v := range map[string]*string{"logo": c.Logo, "description": c.Description, "opening hours": c.Hours} {
		if v == nil || strings.TrimSpace(*v) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) == 0 {
		slog.InfoContext(ctx, "Listing complete", "company_id", c.ID)
		return nil
	}
	slices.Sort(missing)
	slog.WarnContext(ctx, "Listing incomplete", "company", c.Name, "company_id", c.ID, "city", c.City, "missing", strings.Join(missing, ", "))
	return nil
}

// PinOnMap asks the maps service where a company is. The service sometimes
// times out: the job tries twice, and what fails twice is a failed job.
type PinOnMap struct {
	Company models.Company `queue:"model"`
}

func (PinOnMap) JobOptions() queue.Options {
	return queue.Options{Tries: 2, Backoff: []time.Duration{15 * time.Second}, Timeout: 30 * time.Second}
}

func (j PinOnMap) Handle(ctx context.Context) error {
	lat, lng, err := services.From(ctx).Maps.Locate(ctx, j.Company.City, j.Company.Name)
	if err != nil {
		return fmt.Errorf("pin %q on the map: %w", j.Company.Name, err)
	}
	slog.InfoContext(ctx, "Pinned on the map", "company_id", j.Company.ID, "lat", lat, "lng", lng)
	return nil
}
