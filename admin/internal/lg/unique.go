package lg

import "go.laravel.com/db"

// IsUniqueViolation reports whether a write broke a unique index, on any of
// the drivers.
func IsUniqueViolation(err error) bool { return db.IsUniqueViolation(err) }
