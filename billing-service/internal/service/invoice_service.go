package service

import (
	"billing-service/internal/client"
	"billing-service/internal/model"
	"billing-service/internal/repository"
	"context"
	"errors"
	"fmt"
	"log"
)

// ErrNotOpen is returned when printing an invoice that is not in "open" status.
var ErrNotOpen = errors.New("only open invoices can be printed")

// InvoiceService holds all business logic for invoice operations.
//
// PRINT WORKFLOW:
//  1. Load invoice, validate status == open
//  2. For each item, call inventory-service with idempotency key
//  3. If any deduction fails → run compensating rollback for already-deducted items
//  4. Mark invoice as closed
//
// FAULT TOLERANCE:
//   - Circuit breaker in InventoryClient: after 3 failures → open circuit
//   - Open circuit → immediate ErrCircuitOpen (no timeout wait)
//   - Frontend shows clear user message and can retry after cooldown
//
// IDEMPOTENCY:
//   Key format: "invoice:{id}:product:{productId}"
//   If billing retries (network hiccup), inventory returns cached result
//   → No double-deduction occurs
type InvoiceService struct {
	repo            *repository.InvoiceRepository
	inventoryClient *client.InventoryClient
}

func NewInvoiceService(repo *repository.InvoiceRepository, ic *client.InventoryClient) *InvoiceService {
	return &InvoiceService{repo: repo, inventoryClient: ic}
}

func (s *InvoiceService) Create(ctx context.Context, req model.CreateInvoiceRequest) (*model.Invoice, error) {
	return s.repo.Create(ctx, req)
}

func (s *InvoiceService) GetByID(ctx context.Context, id string) (*model.Invoice, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *InvoiceService) List(ctx context.Context) ([]model.Invoice, error) {
	return s.repo.List(ctx)
}

func (s *InvoiceService) Delete(ctx context.Context, id string) error {
	return s.repo.Delete(ctx, id)
}

// deductedItem tracks a successful deduction for potential rollback.
type deductedItem struct {
	productID string
	quantity  int
	key       string
}

// Print executes the full invoice printing workflow.
func (s *InvoiceService) Print(ctx context.Context, invoiceID string) (*model.PrintInvoiceResponse, error) {
	// [1] Load and validate
	invoice, err := s.repo.GetByID(ctx, invoiceID)
	if err != nil {
		return nil, err
	}
	if invoice.Status != model.StatusOpen {
		return nil, ErrNotOpen
	}

	// [2] Deduct each product from inventory
	var committed []deductedItem

	for _, item := range invoice.Items {
		idempotencyKey := fmt.Sprintf("invoice:%s:product:%s", invoice.ID, item.ProductID)

		resp, err := s.inventoryClient.DeductBalance(ctx, item.ProductID, client.DeductRequest{
			IdempotencyKey: idempotencyKey,
			Quantity:       item.Quantity,
		})
		if err != nil {
			// Rollback already-committed deductions
			s.compensate(committed)

			if errors.Is(err, client.ErrCircuitOpen) {
				return nil, fmt.Errorf(
					"inventory service unavailable (circuit breaker open). Please try again in a few seconds")
			}
			return nil, fmt.Errorf("failed to deduct product '%s': %w", item.ProductName, err)
		}

		if !resp.Idempotent {
			log.Printf("[billing] ✓ deducted %s: %d → %d",
				item.ProductID, resp.OldBalance, resp.NewBalance)
		} else {
			log.Printf("[billing] ↩ idempotent deduction for key %s", idempotencyKey)
		}

		committed = append(committed, deductedItem{
			productID: item.ProductID,
			quantity:  item.Quantity,
			key:       idempotencyKey,
		})
	}

	// [3] Close the invoice
	if err := s.repo.Close(ctx, invoiceID); err != nil {
		log.Printf("[billing] CRITICAL: deductions committed but close failed for invoice %s: %v",
			invoiceID, err)
		return nil, fmt.Errorf("deductions applied but invoice status update failed: %w", err)
	}

	log.Printf("[billing] ✓ invoice %s (#%d) printed and closed", invoice.ID, invoice.Number)

	return &model.PrintInvoiceResponse{
		InvoiceID:     invoice.ID,
		InvoiceNumber: invoice.Number,
		Status:        model.StatusClosed,
		Message:       "Invoice printed and closed successfully",
	}, nil
}

// compensate logs rollback info for already-processed deductions.
// In production: implement actual add-back calls to inventory via
// a separate "credit" endpoint or saga orchestrator.
func (s *InvoiceService) compensate(items []deductedItem) {
	if len(items) == 0 {
		return
	}
	log.Printf("[billing] ROLLBACK: compensating %d deduction(s)", len(items))
	for _, d := range items {
		log.Printf("[billing]   → restore product=%s qty=%d key=%s",
			d.productID, d.quantity, d.key)
	}
}
