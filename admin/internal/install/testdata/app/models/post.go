package models

import "time"

type Post struct {
	ID        int64
	UserID    int64
	Title     string
	Body      string
	Published bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Draft is not a model: it has no ID.
type Draft struct {
	Title string
}
