package panel

import (
	"fmt"

	"go.laravel.com/auth"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"github.com/tungstengo/tungsten/admin"

	"hotel/models"
	"hotel/timeline"
)

// Chart is the house at a glance: every room, the weeks ahead, and who has
// which room when.
func Chart() *timeline.Plugin {
	return timeline.New("chart", "Room chart").Group("Front desk").Overnight().
		Can(func(r *web.Request) error { return auth.Allow(admin.CanView("reservations")(r)) }).
		Rows(chartRooms).Bars(chartStays).
		Legend(timeline.Key{Tone: "accent", Label: "Booked"}, timeline.Key{Tone: "positive", Label: "In house"},
			timeline.Key{Tone: "warning", Label: "No-show"}, timeline.Key{Tone: "neutral", Label: "Left"}).
		Moves("reservations", "move", "room_id").
		Adds("reservations", "book", timeline.Fields{From: "arrival", To: "departure"})
}

func chartRooms(r *web.Request) ([]timeline.Row, error) {
	type row struct {
		ID        int64  `db:"id"`
		Number    string `db:"number"`
		State     string `db:"state"`
		InService bool   `db:"in_service"`
		KindID    int64  `db:"kind_id"`
		Kind      string `db:"kind"`
	}
	rooms, err := db.Table("rooms").Join("room_types", "room_types.id", "=", "rooms.room_type_id").WhereEq("rooms.hotel_id", house(r)).
		OrderBy("room_types.position").OrderBy("rooms.id").
		Select("rooms.id", "rooms.number", "rooms.state", "rooms.in_service", "room_types.id as kind_id", "room_types.name as kind").Get[row](r)
	out := make([]timeline.Row, len(rooms))
	for i, m := range rooms {
		out[i] = timeline.Row{ID: m.ID, Title: m.Number, Group: m.Kind, Adds: map[string]string{"room_type_id": fmt.Sprint(m.KindID)}}
		switch {
		case !m.InService:
			out[i].Note, out[i].Tone = "Closed", "danger"
		case m.State == models.RoomToClean:
			out[i].Note, out[i].Tone = "To clean", "warning"
		}
	}
	return out, err
}

// chartStays reads the nights, not the stays' own dates: a guest who moved
// half way has a bar in each of the rooms. Nights that follow each other in
// one room are one bar.
func chartStays(r *web.Request, from, to date.Date) ([]timeline.Bar, error) {
	type row struct {
		ID        int64     `db:"id"`
		Room      int64     `db:"room_id"`
		Night     date.Date `db:"night"`
		Reference string    `db:"reference"`
		Status    string    `db:"status"`
		Guest     string    `db:"guest"`
		Guests    int64     `db:"guests"`
		Owed      int64     `db:"owed"`
	}
	rows, err := db.Table("room_nights").
		Join("reservations", "reservations.id", "=", "room_nights.reservation_id").
		Join("guests", "guests.id", "=", "reservations.guest_id").
		WhereEq("room_nights.hotel_id", house(r)).
		// From the night before: its guest is still there in the morning.
		WhereRaw("room_nights.reservation_id in (select n.reservation_id from room_nights n where n.hotel_id = ? and n.night >= ? and n.night < ?)", house(r), from.AddDays(-1), to).
		OrderBy("reservations.id").OrderBy("room_nights.night").
		Select("reservations.id", "room_nights.room_id", "room_nights.night", "reservations.reference", "reservations.status", "guests.name as guest", "reservations.guests").
		SelectRaw("reservations.total - reservations.paid as owed").
		Get[row](r)
	if err != nil {
		return nil, err
	}
	tones := map[string]string{models.Confirmed: "accent", models.InHouse: "positive", models.NoShow: "warning"}
	out := make([]timeline.Bar, 0, len(rows))
	for _, s := range rows {
		if n := len(out); n > 0 && out[n-1].ID == s.ID && out[n-1].Row == s.Room && out[n-1].To == s.Night {
			out[n-1].To = s.Night.AddDays(1)
			continue
		}
		b := timeline.Bar{ID: s.ID, Row: s.Room, From: s.Night, To: s.Night.AddDays(1), Label: s.Guest, Tone: tones[s.Status],
			Title: fmt.Sprintf("%s, %d guests, %s", s.Reference, s.Guests, labels(statuses)[s.Status]),
			URL:   fmt.Sprintf("/admin/r/reservations/%d", s.ID), Fixed: s.Status != models.Confirmed && s.Status != models.InHouse}
		if s.Owed > 0 && !b.Fixed {
			b.Title += fmt.Sprintf(", €%d.%02d to pay", s.Owed/100, s.Owed%100)
		}
		out = append(out, b)
	}
	return out, nil
}
