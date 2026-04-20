package repository

import (
	"billing-service/internal/model"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

var ErrNotFound = errors.New("invoice not found")

type InvoiceRepository struct {
	db *sqlx.DB
}

func NewInvoiceRepository(db *sqlx.DB) *InvoiceRepository {
	return &InvoiceRepository{db: db}
}

func (r *InvoiceRepository) Create(ctx context.Context, req model.CreateInvoiceRequest) (*model.Invoice, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()

	invoice := model.Invoice{
		ID:        uuid.NewString(),
		Status:    model.StatusOpen,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	err = tx.QueryRowContext(ctx, `
		INSERT INTO invoices (id, status, total_items, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING number`,
		invoice.ID, invoice.Status, len(req.Items),
		invoice.CreatedAt, invoice.UpdatedAt,
	).Scan(&invoice.Number)
	if err != nil {
		return nil, fmt.Errorf("insert invoice: %w", err)
	}

	invoice.Items = make([]model.InvoiceItem, 0, len(req.Items))
	for _, item := range req.Items {
		itemID := uuid.NewString()
		_, err := tx.ExecContext(ctx, `
			INSERT INTO invoice_items
			  (id, invoice_id, product_id, product_code, product_name, quantity)
			VALUES ($1,$2,$3,$4,$5,$6)`,
			itemID, invoice.ID,
			item.ProductID, item.ProductCode, item.ProductName, item.Quantity)
		if err != nil {
			return nil, fmt.Errorf("insert item: %w", err)
		}
		invoice.Items = append(invoice.Items, model.InvoiceItem{
			ID:          itemID,
			InvoiceID:   invoice.ID,
			ProductID:   item.ProductID,
			ProductCode: item.ProductCode,
			ProductName: item.ProductName,
			Quantity:    item.Quantity,
		})
	}

	invoice.TotalItems = len(req.Items)
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}
	return &invoice, nil
}

func (r *InvoiceRepository) GetByID(ctx context.Context, id string) (*model.Invoice, error) {
	var inv model.Invoice
	if err := r.db.GetContext(ctx, &inv,
		`SELECT id, number, status, total_items, created_at, updated_at
		 FROM invoices WHERE id = $1`, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("get invoice: %w", err)
	}

	var items []model.InvoiceItem
	_ = r.db.SelectContext(ctx, &items,
		`SELECT id, invoice_id, product_id, product_code, product_name, quantity
		 FROM invoice_items WHERE invoice_id = $1`, id)
	inv.Items = items
	return &inv, nil
}

func (r *InvoiceRepository) List(ctx context.Context) ([]model.Invoice, error) {
	var invoices []model.Invoice
	if err := r.db.SelectContext(ctx, &invoices,
		`SELECT id, number, status, total_items, created_at, updated_at
		 FROM invoices ORDER BY number DESC`); err != nil {
		return nil, fmt.Errorf("list: %w", err)
	}
	return invoices, nil
}

func (r *InvoiceRepository) Close(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx,
		`UPDATE invoices SET status='closed', updated_at=NOW() WHERE id=$1`, id)
	if err != nil {
		return fmt.Errorf("close: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *InvoiceRepository) Delete(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM invoices WHERE id=$1`, id)
	if err != nil {
		return fmt.Errorf("delete: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
