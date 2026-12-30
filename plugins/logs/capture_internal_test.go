package logs

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"math"
	"reflect"
	"strings"
	"testing"
)

// The handler keeps records at or above its level, with the logger's
// and the record's fields flattened into dotted keys.
func TestCapture(t *testing.T) {
	b := newBuffer(10)
	logger := slog.New(&capture{level: slog.LevelWarn, buffer: b, host: "web-1"})
	ctx := context.Background()
	logger.InfoContext(ctx, "A page was served.")
	logger.WarnContext(ctx, "The mail provider is slow.", "ms", 2300)
	logger.With("order", 42).WithGroup("payment").ErrorContext(ctx, "The card was declined.", "err", errors.New("card_declined"), slog.Group("card", "brand", "visa"))

	got, dropped := b.take()
	if dropped != 0 || len(got) != 2 {
		t.Fatalf("kept %d (dropped %d), want 2", len(got), dropped)
	}
	if got[0].level != "WARN" || !reflect.DeepEqual(got[0].context, map[string]any{"ms": int64(2300)}) {
		t.Errorf("warning = %+v", got[0])
	}
	want := map[string]any{"order": int64(42), "payment.err": "card_declined", "payment.card.brand": "visa"}
	if got[1].level != "ERROR" || got[1].host != "web-1" || !reflect.DeepEqual(got[1].context, want) {
		t.Errorf("error = %+v, want context %v", got[1], want)
	}
}

// What a visitor typed may hold bytes that a database refuses, and an app
// may log a field of any size: neither may take the rest of the log along.
func TestValuesAreStorable(t *testing.T) {
	v := entry{level: "ERROR", message: "no plan \x00\xff!", host: "web\x00", context: map[string]any{"body": strings.Repeat("é", maxContext), "zero": "\x00"}}.values()
	if v["message"] != "no plan \uFFFD\uFFFD!" || v["host"] != "web\uFFFD" {
		t.Errorf("message %q, host %q", v["message"], v["host"])
	}
	ctx, _ := v["context"].(string)
	if !strings.HasPrefix(ctx, `{"cut":"{\"body\":\"éé`) || len(ctx) > maxContext || strings.ContainsRune(ctx, 0) {
		t.Errorf("a context of %d bytes: %.60s", len(ctx), ctx)
	}
	small := entry{context: map[string]any{"ms": 2300}}.values()
	if small["context"] != `{"ms":2300}` {
		t.Errorf("a small context = %v", small["context"])
	}
}

type loggedUser struct {
	Email    string
	Password string `json:"-"`
	Tags     []string
}

type panics struct{}

func (panics) MarshalJSON() ([]byte, error) { panic("no plan") }

// What a model keeps out of its JSON stays out of the table, as it does out of
// the app's own JSON log.
func TestAFieldKeptOutOfJSONIsNotKept(t *testing.T) {
	var own bytes.Buffer
	b := newBuffer(10)
	logger := slog.New(slog.NewMultiHandler(slog.NewJSONHandler(&own, nil), &capture{level: slog.LevelWarn, buffer: b}))
	ada := loggedUser{"ada@example.com", "$2a$12$hash", []string{"vip"}}
	logger.With("by", ada).Error("The card was declined.", "user", &ada, "users", []loggedUser{ada}, slog.Group("order", "buyer", ada))
	ada.Tags[0] = "changed"

	got, _ := b.take()
	kept, _ := got[0].values()["context"].(string)
	const user = `{"Email":"ada@example.com","Tags":["vip"]}`
	if want := `{"by":` + user + `,"order.buyer":` + user + `,"user":` + user + `,"users":[` + user + `]}`; kept != want {
		t.Errorf("context = %s, want %s", kept, want)
	}
	if strings.Contains(own.String(), "$2a$12$hash") {
		t.Error("the app's own log has the password too")
	}
}

// A value that cannot be written as JSON says so, and leaves the other fields.
func TestAValueThatIsNotJSONKeepsTheRest(t *testing.T) {
	b := newBuffer(10)
	slog.New(&capture{level: slog.LevelWarn, buffer: b}).Error("The ratio is off.",
		"ratio", math.Inf(1), "half", 0.5, "done", func() {}, "plan", panics{}, "none", nil, "order", 42, "err", errors.New("division"))
	got, _ := b.take()
	kept, _ := got[0].values()["context"].(string)
	for _, want := range []string{`"ratio":"!ERROR: `, `"half":0.5`, `"done":"!ERROR: `, `"plan":"!PANIC: no plan"`, `"none":null`, `"order":42`, `"err":"division"`} {
		if !strings.Contains(kept, want) {
			t.Errorf("context = %s, want %s in it", kept, want)
		}
	}
}

// Past its size the buffer drops the oldest and counts them.
func TestBufferDropsTheOldest(t *testing.T) {
	b := newBuffer(2)
	for _, m := range []string{"a", "b", "c"} {
		b.add(entry{message: m})
	}
	got, dropped := b.take()
	if dropped != 1 || len(got) != 2 || got[0].message != "b" {
		t.Fatalf("got %v, dropped %d", got, dropped)
	}
}

// slog lets an app log between the four levels and above them. Each record is
// kept under the one its JSON log names, which the filter and the Errors tab
// ask for.
func TestALevelOfTheAppsOwnIsFound(t *testing.T) {
	b := newBuffer(10)
	h := &capture{level: slog.LevelDebug - 4, buffer: b}
	for level, want := range map[slog.Level]string{
		slog.LevelDebug - 4: "DEBUG", slog.LevelDebug + 1: "DEBUG", slog.LevelInfo + 2: "INFO", slog.LevelWarn + 1: "WARN", slog.LevelError: "ERROR", slog.LevelError + 4: "ERROR",
	} {
		slog.New(h).Log(context.Background(), level, "The ledger is corrupt.")
		got, _ := b.take()
		if len(got) != 1 || got[0].level != want {
			t.Errorf("%v is kept as %+v, want %s", level, got, want)
		}
	}
}
