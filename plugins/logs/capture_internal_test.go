package logs

import (
	"context"
	"errors"
	"log/slog"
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
