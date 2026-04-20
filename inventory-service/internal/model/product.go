package model

import "time"

// Product represents an inventory item.
//
// CONCURRENCY DESIGN — optimistic locking via Version field:
//
// When two invoices simultaneously try to deduct from the same product,
// we use a version counter to detect conflicts:
//
//   UPDATE products
//   SET balance = balance - $qty, version = version + 1
//   WHERE id = $id AND version = $expected_version
//
// If zero rows are updated → another transaction changed the row first.
// The caller retries with the updated version.
// This prevents double-deduction without requiring a DB-level lock.
type Product struct {
	ID          string    `db:"id"          json:"id"`
	Code        string    `db:"code"        json:"code"`
	Description string    `db:"description" json:"description"`
	Balance     int       `db:"balance"     json:"balance"`
	Version     int       `db:"version"     json:"version"` // optimistic lock
	CreatedAt   time.Time `db:"created_at"  json:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"  json:"updated_at"`
}

type CreateProductRequest struct {
	Code        string `json:"code"        binding:"required,min=1,max=50"`
	Description string `json:"description" binding:"required,min=1,max=255"`
	Balance     int    `json:"balance"     binding:"required,min=0"`
}

type UpdateProductRequest struct {
	Description string `json:"description" binding:"omitempty,min=1,max=255"`
	Balance     int    `json:"balance"     binding:"omitempty,min=0"`
}

// DeductBalanceRequest is the payload sent by billing-service
// when printing an invoice. Includes idempotency key.
type DeductBalanceRequest struct {
	// IdempotencyKey prevents duplicate deductions if billing retries.
	// billing-service sends invoice_id + product_id as the key.
	IdempotencyKey string `json:"idempotency_key" binding:"required"`
	Quantity       int    `json:"quantity"         binding:"required,min=1"`
}

type DeductBalanceResponse struct {
	ProductID   string `json:"product_id"`
	OldBalance  int    `json:"old_balance"`
	NewBalance  int    `json:"new_balance"`
	Idempotent  bool   `json:"idempotent"` // true = was a duplicate, no-op applied
}
