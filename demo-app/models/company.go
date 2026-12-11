package models

import "time"

type Category struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Color     *string   `json:"color"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Amenity struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Company struct {
	ID          int64      `json:"id"`
	CategoryID  int64      `json:"category_id"`
	Name        string     `json:"name"`
	City        string     `json:"city"`
	Phone       string     `json:"phone"`
	Published   bool       `json:"published" db:",default"`
	Logo        *string    `json:"logo"`
	Slug        *string    `json:"slug"`
	PriceLevel  *string    `json:"price_level"`
	Tags        *string    `json:"tags"`
	Description *string    `json:"description"`
	Delivery    bool       `json:"delivery" db:",default"`
	DeliveryKm  *int64     `json:"delivery_km"`
	Employees   *int64     `json:"employees"`
	Hours       *string    `json:"hours"`
	Photos      *string    `json:"photos"`
	Campaign    *string    `json:"campaign"`
	Branches    *string    `json:"branches"`
	MinOrder    *int64     `json:"min_order"` // cents
	OpensAt     *string    `json:"opens_at"`
	Payments    *string    `json:"payments"` // JSON array
	DeletedAt   *time.Time `json:"deleted_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}
