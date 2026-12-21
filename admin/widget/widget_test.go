package widget_test

import (
	"testing"
	"time"

	"github.com/tungstengo/tungsten/admin/widget"
)

func TestWidgetSpecs(t *testing.T) {
	s := widget.TableCount("Companies", "companies").Description("All time").Currency("eur").CacheFor(time.Minute).DownIsGood().Half().Spec()
	if s.Description != "All time" || s.Currency != "EUR" || s.Cache != time.Minute || !s.DownIsGood || !s.Half || s.Label != "Companies" {
		t.Errorf("stat: %+v", s)
	}
}
