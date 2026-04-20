package model

import "time"

type InvoiceStatus string

const (
	StatusOpen   InvoiceStatus = "open"
	StatusClosed InvoiceStatus = "closed"
)

// Invoice is the aggregate root of the billing context.
//
// SEQUENTIAL NUMBERING:
// The Number field is an auto-incremented sequence managed by the DB.
// We use a SERIAL column so numbers are unique and never recycled,
// even after deletes — important for audit trails.
type Invoice struct {
	ID         string        `db:"id"         json:"id"`
	Number     int           `db:"number"     json:"number"`
	Status     InvoiceStatus `db:"status"     json:"status"`
	TotalItems int           `db:"total_items" json:"total_items"`
	CreatedAt  time.Time     `db:"created_at" json:"created_at"`
	UpdatedAt  time.Time     `db:"updated_at" json:"updated_at"`

	// Items loaded via JOIN — not a DB column
	Items []InvoiceItem `db:"-" json:"items,omitempty"`
}

type InvoiceItem struct {
	ID         string  `db:"id"          json:"id"`
	InvoiceID  string  `db:"invoice_id"  json:"invoice_id"`
	ProductID  string  `db:"product_id"  json:"product_id"`
	ProductCode string `db:"product_code" json:"product_code"`
	ProductName string `db:"product_name" json:"product_name"`
	Quantity   int     `db:"quantity"    json:"quantity"`
}

// ── Requests ──────────────────────────────────────────────────

type CreateInvoiceRequest struct {
	Items []InvoiceItemInput `json:"items" binding:"required,min=1,dive"`
}

type InvoiceItemInput struct {
	ProductID   string `json:"product_id"   binding:"required"`
	ProductCode string `json:"product_code" binding:"required"`
	ProductName string `json:"product_name" binding:"required"`
	Quantity    int    `json:"quantity"     binding:"required,min=1"`
}

// PrintInvoiceResponse is returned after a successful print operation.
type PrintInvoiceResponse struct {
	InvoiceID     string        `json:"invoice_id"`
	InvoiceNumber int           `json:"invoice_number"`
	Status        InvoiceStatus `json:"status"`
	Message       string        `json:"message"`
}
