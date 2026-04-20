package main

import (
	"billing-service/internal/client"
	"billing-service/internal/model"
	"billing-service/internal/repository"
	"billing-service/internal/service"
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/jmoiron/sqlx"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	dbURL := getEnv("DATABASE_URL",
		"postgres://billing_user:billing_pass@localhost:5433/billing_db?sslmode=disable")
	inventoryURL := getEnv("INVENTORY_SERVICE_URL", "http://localhost:8081")

	db, err := connectWithRetry(dbURL, 10)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer db.Close()

	if err := runMigrations(db); err != nil {
		log.Fatalf("migrations failed: %v", err)
	}

	inventoryClient := client.NewInventoryClient(inventoryURL)
	invoiceRepo     := repository.NewInvoiceRepository(db)
	invoiceSvc      := service.NewInvoiceService(invoiceRepo, inventoryClient)

	if getEnv("ENV", "development") == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(ginLogger())
	r.Use(cors.New(cors.Config{
		AllowOrigins: []string{"*"},
		AllowMethods: []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders: []string{"Content-Type", "Authorization"},
		MaxAge:       12 * time.Hour,
	}))

	r.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{
			"service":           "billing-service",
			"status":            "healthy",
			"inventory_circuit": inventoryClient.CircuitState(),
		})
	})

	v1 := r.Group("/api/v1")
	g  := v1.Group("/invoices")

	g.POST("", func(c *gin.Context) {
		var body struct {
			Items []model.InvoiceItemInput `json:"items" binding:"required,min=1,dive"`
		}
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
		inv, err := invoiceSvc.Create(c.Request.Context(), model.CreateInvoiceRequest{Items: body.Items})
		if err != nil {
			c.JSON(500, gin.H{"error": "failed to create invoice"})
			return
		}
		c.JSON(201, inv)
	})

	g.GET("", func(c *gin.Context) {
		invoices, err := invoiceSvc.List(c.Request.Context())
		if err != nil {
			c.JSON(500, gin.H{"error": "failed to list invoices"})
			return
		}
		c.JSON(200, invoices)
	})

	g.GET("/:id", func(c *gin.Context) {
		inv, err := invoiceSvc.GetByID(c.Request.Context(), c.Param("id"))
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				c.JSON(404, gin.H{"error": "invoice not found"})
				return
			}
			c.JSON(500, gin.H{"error": "internal server error"})
			return
		}
		c.JSON(200, inv)
	})

	g.DELETE("/:id", func(c *gin.Context) {
		if err := invoiceSvc.Delete(c.Request.Context(), c.Param("id")); err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				c.JSON(404, gin.H{"error": "invoice not found"})
				return
			}
			c.JSON(500, gin.H{"error": "internal server error"})
			return
		}
		c.Status(204)
	})

	g.POST("/:id/print", func(c *gin.Context) {
		result, err := invoiceSvc.Print(c.Request.Context(), c.Param("id"))
		if err != nil {
			switch {
			case errors.Is(err, service.ErrNotOpen):
				c.JSON(409, gin.H{"error": "invoice is already closed and cannot be printed again"})
			case errors.Is(err, repository.ErrNotFound):
				c.JSON(404, gin.H{"error": "invoice not found"})
			default:
				c.JSON(503, gin.H{"error": err.Error(), "retryable": true})
			}
			return
		}
		c.JSON(200, result)
	})

	port := getEnv("PORT", "8082")
	srv  := &http.Server{
		Addr:         ":" + port,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	}

	go func() {
		log.Printf("billing-service starting on :%s", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	log.Println("billing-service stopped")
}

func connectWithRetry(url string, maxAttempts int) (*sqlx.DB, error) {
	for i := 1; i <= maxAttempts; i++ {
		db, err := sqlx.Connect("pgx", url)
		if err == nil {
			db.SetMaxOpenConns(25)
			db.SetMaxIdleConns(5)
			db.SetConnMaxLifetime(5 * time.Minute)
			log.Printf("billing database connected (attempt %d)", i)
			return db, nil
		}
		log.Printf("DB attempt %d/%d: %v", i, maxAttempts, err)
		time.Sleep(time.Duration(i) * time.Second)
	}
	return nil, errors.New("could not connect to database")
}

func runMigrations(db *sqlx.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS invoices (
			id          TEXT        PRIMARY KEY,
			number      SERIAL      UNIQUE NOT NULL,
			status      TEXT        NOT NULL DEFAULT 'open'
			             CHECK (status IN ('open','closed')),
			total_items INTEGER     NOT NULL DEFAULT 0,
			created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE TABLE IF NOT EXISTS invoice_items (
			id           TEXT    PRIMARY KEY,
			invoice_id   TEXT    NOT NULL REFERENCES invoices(id) ON DELETE CASCADE,
			product_id   TEXT    NOT NULL,
			product_code TEXT    NOT NULL,
			product_name TEXT    NOT NULL,
			quantity     INTEGER NOT NULL CHECK (quantity > 0)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_invoice_items_invoice ON invoice_items(invoice_id)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return err
		}
	}
	log.Println("billing migrations applied")
	return nil
}

func ginLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		log.Printf("[billing] %s %s → %d (%s)",
			c.Request.Method, c.Request.URL.Path,
			c.Writer.Status(), time.Since(start))
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
