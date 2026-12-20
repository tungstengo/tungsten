package panel

import "github.com/tungstengo/tungsten/plugins/calendar"

// Calendar shows the companies on the day each was added, green once
// published: what a viewer may see of them, as on the list.
func Calendar() *calendar.Plugin {
	return calendar.New().
		Show("companies", "created_at").Title("name").
		Tone("published", map[string]string{"true": "positive", "false": "neutral"})
}
