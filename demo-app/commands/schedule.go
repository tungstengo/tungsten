package commands

import (
	"context"

	"go.laravel.com/model"
	"go.laravel.com/queue"
	"go.laravel.com/schedule"

	"app/jobs"
	"app/models"
)

func Schedule(ctx context.Context, s *schedule.Schedule) {
	s.Command("inspire").Hourly()
	s.Call("refresh-listings", RefreshListings).EveryMinute()
}

// RefreshListings queues a little work every minute, so the panel's queue
// monitor and log viewer have something to show: one company's listing is
// checked for what it lacks, and two are pinned on the map.
func RefreshListings(ctx context.Context) error {
	companies, err := model.Query[models.Company]().WhereEq("published", true).InRandomOrder().Limit(3).Get(ctx)
	if err != nil {
		return err
	}
	for i, c := range companies {
		if i == 0 {
			_, err = queue.Dispatch(ctx, jobs.CheckListing{Company: c})
		} else {
			_, err = queue.Dispatch(ctx, jobs.PinOnMap{Company: c})
		}
		if err != nil {
			return err
		}
	}
	return nil
}
