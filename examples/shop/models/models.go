// Package models holds the shop's database rows. Amounts are int64 cents:
// the panel's Money fields store minor units, so no price is ever rounded
// by floating point.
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
	Role          string    `json:"role"` // "manager" or "clerk"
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

// Staff roles: managers do everything, clerks handle orders and stock but
// change no prices and refund nothing.
const (
	RoleManager = "manager"
	RoleClerk   = "clerk"
)

func CurrentUser(ctx context.Context) *User { return auth.User[User](ctx) }

// IsManager reports whether the signed-in user is a manager.
func IsManager(ctx context.Context) bool {
	u := CurrentUser(ctx)
	return u != nil && u.Role == RoleManager
}

type Category struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Product statuses.
const (
	ProductDraft    = "draft"
	ProductActive   = "active"
	ProductArchived = "archived"
)

type Product struct {
	ID          int64      `json:"id"`
	CategoryID  int64      `json:"category_id"`
	Name        string     `json:"name"`
	SKU         string     `json:"sku"`
	Price       int64      `json:"price"` // cents
	Stock       int64      `json:"stock"`
	Status      string     `json:"status"`
	Featured    bool       `json:"featured" db:",default"`
	Tags        *string    `json:"tags"`
	Description *string    `json:"description"`
	DeletedAt   *time.Time `json:"deleted_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type Customer struct {
	ID         int64     `json:"id"`
	Name       string    `json:"name"`
	Email      string    `json:"email"`
	Phone      *string   `json:"phone"`
	City       string    `json:"city"`
	Newsletter bool      `json:"newsletter" db:",default"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// Order statuses, in the order an order moves through them.
const (
	OrderPending   = "pending"
	OrderPaid      = "paid"
	OrderShipped   = "shipped"
	OrderDelivered = "delivered"
	OrderCancelled = "cancelled"
	OrderRefunded  = "refunded"
)

// Revenue is what counts as sold: paid and on its way or delivered.
var Revenue = []any{OrderPaid, OrderShipped, OrderDelivered}

type Order struct {
	ID            int64      `json:"id"`
	Number        string     `json:"number"`
	CustomerID    int64      `json:"customer_id"`
	Status        string     `json:"status"`
	Total         int64      `json:"total"` // cents
	PaymentMethod string     `json:"payment_method"`
	Coupon        *string    `json:"coupon"`
	Address       *string    `json:"address"` // KeyValue JSON
	Notes         *string    `json:"notes"`
	PlacedAt      time.Time  `json:"placed_at"`
	ShippedAt     *time.Time `json:"shipped_at"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type OrderItem struct {
	ID        int64     `json:"id"`
	OrderID   int64     `json:"order_id"`
	ProductID int64     `json:"product_id"`
	Quantity  int64     `json:"quantity"`
	UnitPrice int64     `json:"unit_price"` // cents, the price when ordered
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Coupon struct {
	ID         int64      `json:"id"`
	Code       string     `json:"code"`
	Percent    int64      `json:"percent"`
	MinOrder   *int64     `json:"min_order"` // cents
	ValidUntil *time.Time `json:"valid_until"`
	Active     bool       `json:"active" db:",default"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}
