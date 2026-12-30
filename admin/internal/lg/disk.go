package lg

import (
	"context"
	"fmt"

	"go.laravel.com/storage"
)

// Disk is the disk named name, or the app's default disk for "": a field
// that names no disk uses the default, and storage.Use("") would panic.
func Disk(ctx context.Context, name string) *storage.Disk {
	if name == "" {
		return storage.From(ctx)
	}
	return storage.Use(name)
}

// DeleteFile deletes a file from the disk named name. A disk the app no
// longer has is an error, where the storage package panics.
func DeleteFile(ctx context.Context, name, path string) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("deleting %s: %v", path, p)
		}
	}()
	return Disk(ctx, name).Delete(ctx, path)
}
