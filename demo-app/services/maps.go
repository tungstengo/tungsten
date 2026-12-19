package services

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
)

// Maps finds where a company is.
type Maps interface {
	Locate(ctx context.Context, city, name string) (lat, lng float64, err error)
}

// ErrMapsTimeout is a lookup the maps service did not answer in time.
var ErrMapsTimeout = errors.New("maps service did not answer in time")

// StandInMaps stands in for a maps provider the demo does not call: it
// answers from the city alone and, like a real service now and then, times
// out on about one lookup in three, so the queue monitor has retries and
// failures to show.
type StandInMaps struct{}

var centres = map[string][2]float64{
	"Amsterdam": {52.3676, 4.9041}, "Berlin": {52.52, 13.405}, "Lisbon": {38.7223, -9.1393},
	"London": {51.5072, -0.1276}, "Madrid": {40.4168, -3.7038}, "Paris": {48.8566, 2.3522},
	"Prague": {50.0755, 14.4378}, "Vienna": {48.2082, 16.3738},
}

func (StandInMaps) Locate(ctx context.Context, city, name string) (float64, float64, error) {
	if rand.IntN(3) == 0 {
		return 0, 0, ErrMapsTimeout
	}
	c, ok := centres[city]
	if !ok {
		return 0, 0, fmt.Errorf("maps service knows no city %q", city)
	}
	return c[0], c[1], nil
}
