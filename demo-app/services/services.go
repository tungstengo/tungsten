package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"
)

type Services struct {
	// Maps pins companies on the map (jobs.PinOnMap).
	Maps Maps
}

func New(env *config.Env, app *laravel.App) Services {
	return Services{Maps: StandInMaps{}}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
