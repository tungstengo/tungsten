package admin

import (
	"context"
	"slices"

	"go.laravel.com/lang"

	"github.com/tungstengo/tungsten/admin/internal/def"
	"github.com/tungstengo/tungsten/admin/internal/lg"
)

// An app writes its labels in English, in its resources, fields and pages.
// They are said here, on their way to the browser, in the request's language:
// a line in the app's lang/tr.json ("Price": "Fiyat") is all it takes, and a
// text without one stays as written.
//
// Requests may share a definition, such as a field in a package variable, so
// a slice or a map in one is copied before its texts change.

// say puts each text into ctx's language. An empty one stays empty: the
// interface has words of its own for it.
func say(ctx context.Context, texts ...*string) {
	note, only := ctx.(noting)
	for _, t := range texts {
		switch {
		case *t == "":
		case only:
			note.texts[*t] = true
		default:
			*t = lg.Word(ctx, *t)
		}
	}
}

// tell is a sentence of the panel's own for the person in front of it, in
// their language, with the value of each :name filled in. sentences/*.json has it
// in every language the interface speaks, and the app's own lang files may
// word it otherwise. An answer only a request written by hand can get, such as
// one for a malformed body, stays in English and does not come here.
func tell(ctx context.Context, sentence string, pairs ...any) string {
	if len(pairs) == 0 {
		return lg.Word(ctx, sentence)
	}
	return lang.Get(ctx, sentence, pairs...)
}

// sayAll returns a copy of list with each item said by one.
func sayAll[T any](ctx context.Context, list []T, one func(context.Context, *T)) []T {
	out := slices.Clone(list)
	for i := range out {
		one(ctx, &out[i])
	}
	return out
}

// sayOptions leaves the values alone: they are what the record stores.
func sayOptions(ctx context.Context, options []def.Option, byLabel bool) []def.Option {
	out := sayAll(ctx, options, func(ctx context.Context, o *def.Option) { say(ctx, &o.Label) })
	if byLabel {
		def.SortOptions(out, lang.Locale(ctx))
	}
	return out
}

func sayField(ctx context.Context, f *def.Field) {
	// ItemLabel is a sub-field's name, not a text.
	say(ctx, &f.Label, &f.Help, &f.Placeholder, &f.KeyLabel, &f.ValueLabel, &f.AddLabel)
	f.Options = sayOptions(ctx, f.Options, f.ByLabel)
	f.Fields = sayAll(ctx, f.Fields, sayField)
}

func sayColumn(ctx context.Context, c *def.Column) {
	say(ctx, &c.Label, &c.Help)
	if c.Map != nil {
		said := make(map[string]string, len(c.Map))
		for value, label := range c.Map {
			say(ctx, &label)
			said[value] = label
		}
		c.Map = said
	}
}

func sayFilter(ctx context.Context, f *def.Filter) {
	say(ctx, &f.Label, &f.TrueLabel, &f.FalseLabel)
	f.Options = sayOptions(ctx, f.Options, f.ByLabel)
}

func sayTab(ctx context.Context, t *TabSpec) { say(ctx, &t.Label) }

func sayRelation(ctx context.Context, rel *RelationSpec) { say(ctx, &rel.Label) }

// sayConfirm says an action's or a form's question. "default" is not one: it
// asks for the panel's own.
func sayConfirm(ctx context.Context, question *string) {
	if *question != "default" {
		say(ctx, question)
	}
}

func sayPage(ctx context.Context, p *def.Page) { say(ctx, &p.Label, &p.Group, &p.Description) }

func sayBlock(ctx context.Context, b *def.Block) {
	say(ctx, &b.Label, &b.Description, &b.Submit, &b.Empty, &b.Text)
	sayConfirm(ctx, &b.Confirm)
}

func sayAccount(ctx context.Context, a *DemoAccount) { say(ctx, &a.Label) }

func sayWidget(ctx context.Context, w *def.Widget) { say(ctx, &w.Label, &w.Description) }
