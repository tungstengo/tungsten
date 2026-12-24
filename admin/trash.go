package admin

import (
	"context"
	"errors"

	"go.laravel.com/db"
	"go.laravel.com/model"
)

type trashingKey struct{}

// Trashing reports whether a model's Deleting hook is only asked whether the
// record may go to the trash of a resource with Meta.SoftDeletes. The record
// stays, and may come back, so what the hook writes to the database is rolled
// back. What it does elsewhere is not: a hook that deletes a file or calls
// another service asks this first.
//
//	func (f *Document) Deleting(ctx context.Context) error {
//		if f.Signed {
//			return auth.Deny("A signed document stays.")
//		}
//		if admin.Trashing(ctx) {
//			return nil
//		}
//		return storage.Delete(ctx, f.Path)
//	}
func Trashing(ctx context.Context) bool {
	is, _ := ctx.Value(trashingKey{}).(bool)
	return is
}

// errAsked rolls back the transaction in which a hook was asked.
var errAsked = errors.New("admin: the hook was only asked")

// mayTrash asks the model's Deleting hook, if it has one, whether the record
// may go, as deleting it would, and keeps nothing but the answer.
func mayTrash[T any](ctx context.Context, m *T) error {
	asked := *m
	hook, ok := any(&asked).(model.DeletingHook)
	if !ok {
		return nil
	}
	err := db.Transaction(context.WithValue(ctx, trashingKey{}, true), func(ctx context.Context) error {
		if err := hook.Deleting(ctx); err != nil {
			return err
		}
		return errAsked
	})
	if errors.Is(err, errAsked) {
		return nil
	}
	return err
}
