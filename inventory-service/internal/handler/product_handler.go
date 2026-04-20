package handler

import (
	"errors"
	"inventory-service/internal/model"
	"inventory-service/internal/repository"
	"net/http"

	"github.com/gin-gonic/gin"
)

// ──────────────────────────────────────────────────────────────
// ERROR HANDLING STRATEGY
// ──────────────────────────────────────────────────────────────
//
// All handlers follow a single pattern:
//   1. Bind & validate input → 400 on failure
//   2. Call service/repository
//   3. Map sentinel errors to HTTP status codes
//   4. Wrap unknown errors as 500 with a safe message
//
// Sentinel errors (defined in repository) are never exposed raw.
// The client receives a structured JSON error: { "error": "..." }

type ProductHandler struct {
	repo *repository.ProductRepository
}

func NewProductHandler(repo *repository.ProductRepository) *ProductHandler {
	return &ProductHandler{repo: repo}
}

func (h *ProductHandler) RegisterRoutes(r *gin.RouterGroup) {
	g := r.Group("/products")
	g.POST("", h.Create)
	g.GET("", h.List)
	g.GET("/:id", h.GetByID)
	g.PUT("/:id", h.Update)
	g.DELETE("/:id", h.Delete)
	g.POST("/:id/deduct", h.DeductBalance)
}

// Create godoc
// POST /api/v1/products
func (h *ProductHandler) Create(c *gin.Context) {
	var req model.CreateProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	product, err := h.repo.Create(c.Request.Context(), req)
	if err != nil {
		h.handleRepoError(c, err)
		return
	}

	c.JSON(http.StatusCreated, product)
}

// List godoc
// GET /api/v1/products
func (h *ProductHandler) List(c *gin.Context) {
	products, err := h.repo.GetAll(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list products"})
		return
	}
	c.JSON(http.StatusOK, products)
}

// GetByID godoc
// GET /api/v1/products/:id
func (h *ProductHandler) GetByID(c *gin.Context) {
	product, err := h.repo.GetByID(c.Request.Context(), c.Param("id"))
	if err != nil {
		h.handleRepoError(c, err)
		return
	}
	c.JSON(http.StatusOK, product)
}

// Update godoc
// PUT /api/v1/products/:id
func (h *ProductHandler) Update(c *gin.Context) {
	var req model.UpdateProductRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	product, err := h.repo.Update(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		h.handleRepoError(c, err)
		return
	}
	c.JSON(http.StatusOK, product)
}

// Delete godoc
// DELETE /api/v1/products/:id
func (h *ProductHandler) Delete(c *gin.Context) {
	if err := h.repo.Delete(c.Request.Context(), c.Param("id")); err != nil {
		h.handleRepoError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// DeductBalance godoc
// POST /api/v1/products/:id/deduct
//
// Called by billing-service when printing an invoice.
// Implements idempotency: billing sends a unique key per deduction.
// If the same key is received again (billing retry), we return the
// cached result without modifying the balance again.
func (h *ProductHandler) DeductBalance(c *gin.Context) {
	var req model.DeductBalanceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	resp, err := h.repo.DeductBalance(c.Request.Context(), c.Param("id"), req)
	if err != nil {
		h.handleRepoError(c, err)
		return
	}

	c.JSON(http.StatusOK, resp)
}

// ──────────────────────────────────────────────────────────────
// Error → HTTP mapping
// ──────────────────────────────────────────────────────────────

func (h *ProductHandler) handleRepoError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "product not found"})
	case errors.Is(err, repository.ErrDuplicateCode):
		c.JSON(http.StatusConflict, gin.H{"error": "product code already exists"})
	case errors.Is(err, repository.ErrInsufficientBalance):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "insufficient product balance"})
	case errors.Is(err, repository.ErrConflictVersion):
		c.JSON(http.StatusConflict, gin.H{"error": "concurrent modification conflict, please retry"})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
	}
}
