package logs

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"go.laravel.com/db"
)

// entry is one record as the table keeps it.
type entry struct {
	level   string
	message string
	context map[string]any
	host    string
	at      time.Time
}

func (e entry) values() db.Values {
	var ctx any
	if len(e.context) > 0 {
		if b, err := json.Marshal(e.context); err == nil {
			if len(b) > maxContext {
				b, _ = json.Marshal(map[string]string{"cut": truncate(string(b), maxContext/2)})
			}
			ctx = string(b)
		}
	}
	host := any(nil)
	if e.host != "" {
		host = storable(e.host)
	}
	return db.Values{"level": storable(e.level), "message": truncate(storable(e.message), 4000), "context": ctx, "host": host, "logged_at": e.at}
}

// maxContext is how many bytes of a record's fields are kept.
const maxContext = 64 << 10

// storable is s without what a database refuses in a text: bytes that are
// not UTF-8 and, in PostgreSQL, the zero byte. A visitor's input may hold
// them, and would take everything written with it out of the log.
func storable(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "\uFFFD")
}

// buffer holds records between flushes, at most size; past it the oldest
// are dropped and counted.
type buffer struct {
	mu      sync.Mutex
	size    int
	entries []entry
	dropped int
}

func newBuffer(size int) *buffer { return &buffer{size: size} }

func (b *buffer) add(e entry) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.entries) >= b.size {
		b.entries = b.entries[1:]
		b.dropped++
	}
	b.entries = append(b.entries, e)
}

func (b *buffer) take() ([]entry, int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out, dropped := b.entries, b.dropped
	b.entries, b.dropped = nil, 0
	return out, dropped
}

// capture is the slog handler that copies records at or above level into
// the buffer. It never writes anywhere itself, so logging stays as fast
// as it was and cannot loop through the database.
type capture struct {
	level  slog.Level
	buffer *buffer
	host   string
	attrs  []slog.Attr
	groups []string
}

func (c *capture) Enabled(_ context.Context, l slog.Level) bool { return l >= c.level }

func (c *capture) Handle(_ context.Context, r slog.Record) error {
	fields := map[string]any{}
	prefix := strings.Join(c.groups, ".")
	// The logger's own fields carry the groups open when they were added.
	for _, a := range c.attrs {
		addAttr(fields, "", a)
	}
	r.Attrs(func(a slog.Attr) bool {
		addAttr(fields, prefix, a)
		return true
	})
	// The plugin's own failure to write is the app's log's to say: kept
	// here, it would be written, fail and be kept again.
	if fields["tick"] == flushTick {
		return nil
	}
	at := r.Time
	if at.IsZero() {
		at = time.Now()
	}
	c.buffer.add(entry{level: levelName(r.Level), message: r.Message, context: fields, host: c.host, at: at.UTC()})
	return nil
}

// levelName is the level's name as the app's own JSON log and the list's
// filter have it: slog writes one between or above the four as "WARN+1" or
// "ERROR+4", which no filter and no tab would find.
func levelName(l slog.Level) string {
	switch {
	case l >= slog.LevelError:
		return "ERROR"
	case l >= slog.LevelWarn:
		return "WARN"
	case l >= slog.LevelInfo:
		return "INFO"
	}
	return "DEBUG"
}

func (c *capture) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := *c
	prefix := strings.Join(c.groups, ".")
	for _, a := range attrs {
		next.attrs = append(append([]slog.Attr{}, next.attrs...), slog.Attr{Key: join(prefix, a.Key), Value: a.Value})
	}
	return &next
}

func (c *capture) WithGroup(name string) slog.Handler {
	if name == "" {
		return c
	}
	next := *c
	next.groups = append(append([]string{}, c.groups...), name)
	return &next
}

// addAttr flattens groups into dotted keys: {"request": {"id": 1}} is
// "request.id": 1.
func addAttr(into map[string]any, prefix string, a slog.Attr) {
	v := a.Value.Resolve()
	key := join(prefix, a.Key)
	if v.Kind() == slog.KindGroup {
		for _, g := range v.Group() {
			addAttr(into, key, g)
		}
		return
	}
	if a.Key == "" {
		return
	}
	switch v.Kind() {
	case slog.KindAny, slog.KindFloat64, slog.KindTime:
		into[key] = asJSON(v.Any())
	default:
		into[key] = v.Any()
	}
}

// asJSON is a field's value as the app's own JSON log has it: what a type
// leaves out of its JSON, such as a password tagged json:"-", is left out of
// the table too. It is written here and not at the flush, as the app may
// change the value once it is logged. A value that JSON has no word for says
// so by itself, and takes no other field along.
func asJSON(v any) (out any) {
	// A method of the app's that panics must not take down what it logs.
	defer func() {
		if p := recover(); p != nil {
			out = fmt.Sprintf("!PANIC: %v", p)
		}
	}()
	if err, ok := v.(error); ok {
		return err.Error()
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "!ERROR: " + err.Error()
	}
	return json.RawMessage(b)
}

func join(prefix, key string) string {
	if prefix == "" {
		return key
	}
	if key == "" {
		return prefix
	}
	return prefix + "." + key
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + "…"
}
