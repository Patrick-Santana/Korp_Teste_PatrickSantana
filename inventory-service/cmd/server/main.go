package main

import (
	"context"
	"inventory-service/internal/handler"
	"inventory-service/internal/middleware"
	"inventory-service/internal/repository"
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

// ──────────────────────────────────────────────────────────────
// DEPENDENCY MANAGEMENT
//
// This project uses Go modules (go.mod / go.sum) for all dependencies.
// External packages used:
//   - github.com/gin-gonic/gin        → HTTP framework (routing, binding, JSON)
//   - github.com/gin-contrib/cors     → CORS middleware for gin
//   - github.com/jmoiron/sqlx         → Extended database/sql with named queries
//   - github.com/jackc/pgx/v5/stdlib  → PostgreSQL driver (registered as "pgx")
//   - github.com/google/uuid          → UUID generation for entity IDs
//
// Run `go mod tidy` to install all dependencies.
// ──────────────────────────────────────────────────────────────

func main() {
	// ── Database connection ────────────────────────────────────
	dbURL := getEnv("DATABASE_URL", "postgres://inventory_user:inventory_pass@localhost:5432/inventory_db?sslmode=disable")

	db, err := connectWithRetry(dbURL, 10)
	if err != nil {
		log.Fatalf("failed to connect to database: %v", err)
	}
	defer db.Close()

	if err := runMigrations(db); err != nil {
		log.Fatalf("migrations failed: %v", err)
	}

	// ── Dependencies ───────────────────────────────────────────
	productRepo := repository.NewProductRepository(db)
	productHandler := handler.NewProductHandler(productRepo)

	// ── Router ─────────────────────────────────────────────────
	if getEnv("ENV", "development") == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.Use(middleware.Recovery())
	r.Use(middleware.Logger())
	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"*"},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: false,
		MaxAge:           12 * time.Hour,
	}))

	// Health check (used by billing-service circuit breaker)
	r.GET("/health", middleware.HealthCheck)

	// API v1
	v1 := r.Group("/api/v1")
	productHandler.RegisterRoutes(v1)

	// ── Server with graceful shutdown ──────────────────────────
	port := getEnv("PORT", "8081")
	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Printf("inventory-service starting on :%s", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	// Wait for OS signal, then graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("inventory-service shutting down...")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
}

// connectWithRetry retries the DB connection with exponential-ish backoff.
// Needed because the DB container may not be ready immediately on startup.
func connectWithRetry(url string, maxAttempts int) (*sqlx.DB, error) {
	for i := 1; i <= maxAttempts; i++ {
		db, err := sqlx.Connect("pgx", url)
		if err == nil {
			db.SetMaxOpenConns(25)
			db.SetMaxIdleConns(5)
			db.SetConnMaxLifetime(5 * time.Minute)
			log.Printf("database connected (attempt %d)", i)
			return db, nil
		}
		log.Printf("DB connection attempt %d/%d failed: %v", i, maxAttempts, err)
		time.Sleep(time.Duration(i) * time.Second)
	}
	return nil, os.ErrDeadlineExceeded
}

// runMigrations creates tables if they do not exist.
// In production, use a proper migration tool (golang-migrate).
func runMigrations(db *sqlx.DB) error {
	migrations := []string{
		`CREATE TABLE IF NOT EXISTS products (
			id          TEXT        PRIMARY KEY,
			code        TEXT        NOT NULL UNIQUE,
			description TEXT        NOT NULL,
			balance     INTEGER     NOT NULL DEFAULT 0 CHECK (balance >= 0),
			version     INTEGER     NOT NULL DEFAULT 1,
			created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		// idempotency log: ensures deduction_key is never processed twice
		`CREATE TABLE IF NOT EXISTS deduction_log (
			idempotency_key TEXT        PRIMARY KEY,
			product_id      TEXT        NOT NULL REFERENCES products(id),
			quantity        INTEGER     NOT NULL,
			old_balance     INTEGER     NOT NULL,
			new_balance     INTEGER     NOT NULL,
			created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)`,
		`CREATE INDEX IF NOT EXISTS idx_deduction_log_product ON deduction_log(product_id)`,
	}

	for _, m := range migrations {
		if _, err := db.Exec(m); err != nil {
			return err
		}
	}
	log.Println("migrations applied")
	return nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
