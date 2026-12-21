package widget_test

import (
	"testing"
	"time"

	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/widget"
)

// specOf reads a widget's definition as the panel does.
func specOf(w widget.Widget) def.Widget {
	return def.Bridges.Widget.(func(widget.Widget) def.Widget)(w)
}

func TestWidgetSpecs(t *testing.T) {
	s := specOf(widget.TableCount("Companies", "companies").Description("All time").Currency("eur").CacheFor(time.Minute).DownIsGood().Half())
	if s.Description != "All time" || s.Currency != "EUR" || s.Cache != time.Minute || !s.DownIsGood || !s.Half || s.Label != "Companies" {
		t.Errorf("stat: %+v", s)
	}
}
