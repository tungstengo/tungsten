// Package models holds the dealership's rows. Prices are int64 cents, as
// the panel's Money fields store them, so no price is ever rounded.
package models

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/auth"
)

// User is a member of staff who signs in to the panel.
type User struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	Email         string    `json:"email"`
	Password      string    `json:"-"`
	RememberToken *string   `json:"-"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// User implements auth.Authenticatable for Laravel for Go's sign-in.
func (u User) AuthIdentifier() string { return strconv.FormatInt(u.ID, 10) }

func (u User) AuthPassword() string { return u.Password }

func (u User) AuthRememberToken() string {
	if u.RememberToken == nil {
		return ""
	}
	return *u.RememberToken
}

func CurrentUser(ctx context.Context) *User { return auth.User[User](ctx) }

// Make is a car's maker: Toyota, Volvo...
type Make struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Country   string    `json:"country"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Car statuses: on the lot, held for a buyer, gone.
const (
	Available = "available"
	Reserved  = "reserved"
	Sold      = "sold"
)

// Car is one car on the lot. Published cars show on the public site;
// sold ones stay there a while with a "Sold" mark.
type Car struct {
	ID          int64      `json:"id"`
	MakeID      int64      `json:"make_id"`
	Model       string     `json:"model"`
	Slug        string     `json:"slug"`
	Year        int64      `json:"year"`
	Mileage     int64      `json:"mileage"` // km
	Price       int64      `json:"price"`   // cents
	Fuel        string     `json:"fuel"`
	Gearbox     string     `json:"gearbox"`
	Body        string     `json:"body"`
	Color       string     `json:"color"`
	Status      string     `json:"status"`
	Featured    bool       `json:"featured"`
	Published   bool       `json:"published"`
	Description *string    `json:"description"`
	SoldAt      *time.Time `json:"sold_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// Inquiry statuses.
const (
	InquiryNew      = "new"
	InquiryAnswered = "answered"
)

// Inquiry is a visitor's question about a car, sent from the public site.
type Inquiry struct {
	ID        int64     `json:"id"`
	CarID     int64     `json:"car_id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Phone     *string   `json:"phone"`
	Message   string    `json:"message"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
