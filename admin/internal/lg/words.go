package lg

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/lang"
)

// Words keeps an app's translations between requests while it is developed.
//
// In debug mode Laravel for Go looks through the app's lang folder for changes
// on every lang.Get, half a millisecond or so, and a page of the panel asks
// for hundreds of labels. With Words the folder is looked through once for a
// request, and an edit still shows on the next one. Outside debug mode the
// files are read once anyway, and Words stays out of the way.
type Words struct {
	mu    sync.Mutex
	stamp string
	known *sync.Map
}

type wordsKey struct{}

// word is a text in one language.
type word struct{ locale, text string }

// With returns ctx with the words known so far, or with none when the lang
// folder has changed since.
func (w *Words) With(ctx context.Context) context.Context {
	app := config.From(ctx).App
	if !app.Debug {
		return ctx
	}
	stamp := langStamp(filepath.Join(app.BasePath, "lang"))
	w.mu.Lock()
	if w.known == nil || w.stamp != stamp {
		w.stamp, w.known = stamp, &sync.Map{}
	}
	known := w.known
	w.mu.Unlock()
	return context.WithValue(ctx, wordsKey{}, known)
}

// Word is lang.Get for a text without placeholders, from the words ctx has
// when it has any.
func Word(ctx context.Context, text string) string {
	known, ok := ctx.Value(wordsKey{}).(*sync.Map)
	if !ok {
		return lang.Get(ctx, text)
	}
	key := word{lang.Locale(ctx), text}
	if said, ok := known.Load(key); ok {
		return said.(string)
	}
	said := lang.Get(ctx, text)
	known.Store(key, said)
	return said
}

// langStamp describes the translation files in dir, so that a change to one
// changes it. It is "" without any.
func langStamp(dir string) string {
	files, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var stamp strings.Builder
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".json") {
			continue
		}
		if info, err := f.Info(); err == nil {
			fmt.Fprintf(&stamp, "%s %d %s\n", f.Name(), info.Size(), info.ModTime().Format(time.RFC3339Nano))
		}
	}
	return stamp.String()
}
