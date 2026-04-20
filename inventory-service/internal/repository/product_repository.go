package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"inventory-service/internal/model"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// ErrNotFound is returned when a product does not exist.
var ErrNotFound = errors.New("product not found")

// ErrConflictVersion is returned when optimistic locking detects a concurrent modification.
var ErrConflictVersion = errors.New("concurrent modification detected, please retry")

// ErrInsufficientBalance is returned when the deduction would make balance negative.
var ErrInsufficientBalance = errors.New("insufficient product balance")

// ErrDuplicateCode is returned when a product with the same code already exists.
var ErrDuplicateCode = errors.New("product code already exists")

// ErrDuplicateIdempotency signals a repeated request — return cached result.
var ErrDuplicateIdempotency = errors.New("idempotent duplicate")

type ProductRepository struct {
	db *sqlx.DB
}

func NewProductRepository(db *sqlx.DB) *ProductRepository {
	return &ProductRepository{db: db}
}

// ──────────────────────────────────────────────────────────────
// CRUD
// ──────────────────────────────────────────────────────────────

func (r *ProductRepository) Create(ctx context.Context, req model.CreateProductRequest) (*model.Product, error) {
	p := &model.Product{
		ID:          uuid.NewString(),
		Code:        req.Code,
		Description: req.Description,
		Balance:     req.Balance,
		Version:     1,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	query := `
		INSERT INTO products (id, code, description, balance, version, created_at, updated_at)
		VALUES (:id, :code, :description, :balance, :version, :created_at, :updated_at)
	`

	_, err := r.db.NamedExecContext(ctx, query, p)
	if err != nil {
		if isDuplicateKey(err) {
			return nil, ErrDuplicateCode
		}
		return nil, fmt.Errorf("create product: %w", err)
	}

	return p, nil
}

func (r *ProductRepository) GetByID(ctx context.Context, id string) (*model.Product, error) {
	var p model.Product
	err := r.db.GetContext(ctx, &p,
		`SELECT * FROM products WHERE id = $1`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get product: %w", err)
	}
	return &p, nil
}

func (r *ProductRepository) GetAll(ctx context.Context) ([]model.Product, error) {
	var products []model.Product
	err := r.db.SelectContext(ctx, &products,
		`SELECT * FROM products ORDER BY created_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	return products, nil
}

func (r *ProductRepository) Update(ctx context.Context, id string, req model.UpdateProductRequest) (*model.Product, error) {
	result, err := r.db.ExecContext(ctx, `
		UPDATE products
		SET description = COALESCE(NULLIF($1,''), description),
		    balance     = $2,
		    updated_at  = NOW(),
		    version     = version + 1
		WHERE id = $3`,
		req.Description, req.Balance, id)
	if err != nil {
		return nil, fmt.Errorf("update product: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return nil, ErrNotFound
	}
	return r.GetByID(ctx, id)
}

func (r *ProductRepository) Delete(ctx context.Context, id string) error {
	result, err := r.db.ExecContext(ctx, `DELETE FROM products WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete product: %w", err)
	}
	rows, _ := result.RowsAffected()
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

// ──────────────────────────────────────────────────────────────
// DEDUCT — with optimistic locking + idempotency
// ──────────────────────────────────────────────────────────────

// DeductBalance deducts qty from product balance using optimistic locking.
//
// IDEMPOTENCY:
//   1. We insert into deduction_log (idempotency_key, product_id, quantity, old_balance, new_balance).
//   2. If the idempotency_key already exists, we return the cached result — no double deduction.
//
// OPTIMISTIC CONCURRENCY:
//   The UPDATE uses "WHERE version = current_version".
//   If another transaction updated the row first, 0 rows are affected → retry with new version.
//   We retry up to 3 times before returning ErrConflictVersion.
func (r *ProductRepository) DeductBalance(ctx context.Context, productID string, req model.DeductBalanceRequest) (*model.DeductBalanceResponse, error) {
	// ── Check idempotency first (outside transaction, fast path) ──
	var cached model.DeductBalanceResponse
	err := r.db.GetContext(ctx, &cached, `
		SELECT product_id, old_balance, new_balance
		FROM deduction_log
		WHERE idempotency_key = $1`,
		req.IdempotencyKey)
	if err == nil {
		// Already processed — return cached result, no-op
		cached.Idempotent = true
		return &cached, nil
	}

	const maxRetries = 3

	for attempt := 0; attempt < maxRetries; attempt++ {
		resp, err := r.tryDeduct(ctx, productID, req)
		if err == nil {
			return resp, nil
		}
		if !errors.Is(err, ErrConflictVersion) {
			return nil, err
		}
		// Optimistic conflict — retry
		time.Sleep(time.Duration(attempt+1) * 20 * time.Millisecond)
	}

	return nil, ErrConflictVersion
}

func (r *ProductRepository) tryDeduct(ctx context.Context, productID string, req model.DeductBalanceRequest) (*model.DeductBalanceResponse, error) {
	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	// Lock-free read of current state
	var p model.Product
	if err := tx.GetContext(ctx, &p, `SELECT * FROM products WHERE id = $1`, productID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("read product: %w", err)
	}

	if p.Balance < req.Quantity {
		return nil, ErrInsufficientBalance
	}

	newBalance := p.Balance - req.Quantity

	// Optimistic locking: UPDATE only if version hasn't changed
	result, err := tx.ExecContext(ctx, `
		UPDATE products
		SET balance = $1, version = version + 1, updated_at = NOW()
		WHERE id = $2 AND version = $3`,
		newBalance, productID, p.Version)
	if err != nil {
		return nil, fmt.Errorf("update balance: %w", err)
	}

	rows, _ := result.RowsAffected()
	if rows == 0 {
		// Another transaction updated this row — retry
		return nil, ErrConflictVersion
	}

	// Record idempotency log so duplicate calls return same result
	_, err = tx.ExecContext(ctx, `
		INSERT INTO deduction_log (idempotency_key, product_id, quantity, old_balance, new_balance, created_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
		ON CONFLICT (idempotency_key) DO NOTHING`,
		req.IdempotencyKey, productID, req.Quantity, p.Balance, newBalance)
	if err != nil {
		return nil, fmt.Errorf("log deduction: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit: %w", err)
	}

	return &model.DeductBalanceResponse{
		ProductID:  productID,
		OldBalance: p.Balance,
		NewBalance: newBalance,
		Idempotent: false,
	}, nil
}

// ──────────────────────────────────────────────────────────────
// Helpers
// ──────────────────────────────────────────────────────────────

func isDuplicateKey(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate")
}
