package handler

import (
	"billing-service/internal/repository"
	"billing-service/internal/service"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

// InvoiceHandler is kept for potential future route splitting.
// Current routes are registered inline in main.go for clarity.
type InvoiceHandler struct {
	svc *service.InvoiceService
}

func NewInvoiceHandler(svc *service.InvoiceService) *InvoiceHandler {
	return &InvoiceHandler{svc: svc}
}

// HandlePrint is a standalone handler used when plugging into an existing router.
// Demonstrates error→HTTP mapping pattern used throughout the project.
//
// ERROR HANDLING STRATEGY:
//   - ErrNotOpen    → 409 Conflict   (business rule: already closed)
//   - ErrNotFound   → 404 Not Found
//   - ErrCircuitOpen → 503 Service Unavailable (inventory is down)
//   - Other errors  → 503 with retryable flag for the frontend
func (h *InvoiceHandler) HandlePrint(c *gin.Context) {
	result, err := h.svc.Print(c.Request.Context(), c.Param("id"))
	if err != nil {
		switch {
		case errors.Is(err, service.ErrNotOpen):
			c.JSON(http.StatusConflict, gin.H{
				"error": "invoice is already closed and cannot be printed again",
			})
		case errors.Is(err, repository.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "invoice not found"})
		default:
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"error":     err.Error(),
				"retryable": true,
			})
		}
		return
	}
	c.JSON(http.StatusOK, result)
}
