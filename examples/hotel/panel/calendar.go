package panel

import (
	"github.com/tungstengo/tungsten/plugins/calendar"

	"hotel/models"
)

// Calendar is the stays by arrival and departure, in the tones of the
// reservations list: a manager sees only their own house's, as on the list.
func Calendar() *calendar.Plugin {
	return calendar.New().Label("Calendar").
		Show("reservations", "arrival").Until("departure").Title("guest_id").
		Tone("status", map[string]string{
			models.Confirmed: "accent", models.InHouse: "positive", models.Departed: "neutral",
			models.Cancelled: "danger", models.NoShow: "warning",
		})
}
