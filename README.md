# 🧾 Invoice Issuance System

**Go (Gin) · Angular 17 · PostgreSQL · Docker Compose**

Microservices architecture for invoice management with real-time inventory control,
circuit breaker fault handling, optimistic locking concurrency, and idempotency.

---

## Quick Start

```bash
# Start everything (databases + services + frontend)
docker-compose up --build

# Frontend:          http://localhost:4200
# Inventory API:     http://localhost:8081
# Billing API:       http://localhost:8082
# H2 Console:        (not applicable — uses PostgreSQL)
```

**Dev mode (without Docker):**
```bash
# Terminal 1 — Inventory Service
cd inventory-service && go run ./cmd/server

# Terminal 2 — Billing Service
cd billing-service && go run ./cmd/server

# Terminal 3 — Frontend
cd frontend && npm install && npm start
# Opens on http://localhost:4200 with proxy to both services
```

---

## Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                        Browser (Angular)                        │
│                                                                 │
│  /products  ──────────────────────────────────────────────────► │
│  /invoices                                                      │
└───────────────────────┬─────────────────────────────────────────┘
                        │ HTTP
                        ▼
              ┌─────────────────┐
              │   Nginx (prod)  │
              │  or proxy.conf  │  ← dev server proxy
              └────────┬────────┘
           ┌───────────┴───────────┐
           │                       │
           ▼                       ▼
┌──────────────────┐    ┌──────────────────────┐
│ Inventory Service│    │   Billing Service     │
│   :8081          │    │   :8082               │
│                  │◄───│  InventoryClient      │
│ Products CRUD    │    │  + Circuit Breaker    │
│ Deduct Balance   │    │                       │
│ Idempotency Log  │    │  Invoice CRUD         │
└────────┬─────────┘    │  Print Workflow       │
         │              └──────────┬────────────┘
         ▼                         ▼
  ┌────────────┐          ┌────────────────┐
  │ PostgreSQL │          │   PostgreSQL    │
  │ :5432      │          │   :5433        │
  │ products   │          │ invoices       │
  │ deduction_ │          │ invoice_items  │
  │ log        │          └────────────────┘
  └────────────┘
```

---

## Technical Breakdown

### Angular Lifecycle Hooks Used

| Hook | Component | Purpose |
|------|-----------|---------|
| `ngOnInit` | `ProductListComponent` | Triggers `loadProducts()` HTTP call on component mount |
| `ngOnInit` | `InvoiceListComponent` | Triggers `loadInvoices()` on mount |
| `ngOnInit` | `ProductFormComponent` | Patches reactive form with existing data when editing |
| `ngOnInit` | `InvoiceFormComponent` | Loads available products for the dropdown |
| `ngOnDestroy` | All components | Handled automatically via `takeUntilDestroyed()` in Angular 17 — no manual `ngOnDestroy` needed |

**Angular 17 pattern used — `takeUntilDestroyed()`:**
```typescript
// Instead of manually managing a Subject for unsubscription:
this.inventory.products$
  .pipe(takeUntilDestroyed())  // auto-cleans on component destroy
  .subscribe(p => this.products.set(p));
```

---

### RxJS Usage

| Pattern | Where | Purpose |
|---------|-------|---------|
| `BehaviorSubject<T>` | `InventoryService`, `BillingService` | Reactive product/invoice cache — components always see the latest list |
| `Subject<T>` | `BillingService.printEvent$` | Emits when a print completes, so list can update without full reload |
| `catchError` | All service methods | Maps `HttpErrorResponse` to user-friendly `{ message, status }` |
| `tap` | `loadProducts`, `createProduct` | Side-effects: update BehaviorSubject cache after mutations |
| `retry(2)` | `loadProducts` | Auto-retry transient failures (e.g. slow startup) twice |
| `finalize` | `printInvoice` | **Always** clears the loading spinner, whether success or error |
| `takeUntilDestroyed()` | All components | Angular 17 operator — cancels subscriptions when component is destroyed |
| `Observable<T>` | All HTTP calls | All service methods return Observables; components subscribe and handle errors locally |

**RxJS example — print with loading + finalize:**
```typescript
printInvoice(id: string): Observable<PrintInvoiceResponse> {
  this._loading$.next(true);                    // start spinner

  return this.http.post<PrintInvoiceResponse>(`${this.base}/invoices/${id}/print`, {}).pipe(
    tap(result => this.updateCacheOnPrint(id)), // update local state
    finalize(() => this._loading$.next(false)), // ALWAYS stop spinner
    catchError(this.handleError)               // map errors
  );
}
```

---

### Frontend Libraries Used

| Library | Purpose |
|---------|---------|
| `@angular/material` | UI component library — tables, forms, dialogs, buttons, chips, snackbars, progress bars, sidenav |
| `@angular/cdk` | Angular CDK for dialog overlay and accessibility |
| `rxjs ~7.8` | Reactive streams for HTTP calls, state management, and event coordination |
| `@angular/forms` | `ReactiveFormsModule` — `FormGroup`, `FormArray`, `FormBuilder` for type-safe form handling |
| `@angular/router` | Client-side routing with lazy-loaded components (`loadComponent`) |

**Why Angular Material?**
It provides production-ready, accessible components (WCAG compliant) with theming out of the box. The `MatSnackBar` is used as the global notification system; `MatDialog` hosts the product form as a modal; `MatTable` handles sorting and pagination.

---

### Go Dependency Management

Dependencies are managed with **Go Modules** (`go.mod` / `go.sum`).

```bash
# Install all dependencies
go mod download

# Add a new dependency
go get github.com/some/package@v1.2.3

# Remove unused dependencies
go mod tidy
```

**Dependencies per service:**

| Package | Version | Purpose |
|---------|---------|---------|
| `github.com/gin-gonic/gin` | v1.10 | HTTP framework — routing, JSON binding, middleware |
| `github.com/gin-contrib/cors` | v1.7 | CORS middleware for Gin |
| `github.com/jmoiron/sqlx` | v1.4 | Extended `database/sql` with named queries and struct scanning |
| `github.com/jackc/pgx/v5/stdlib` | v5.6 | PostgreSQL driver (registered as `"pgx"`) |
| `github.com/google/uuid` | v1.6 | UUID generation for entity IDs |

---

### Go Framework: Gin

**Gin** was chosen as the HTTP framework for both microservices:

```go
// Route registration
r := gin.New()
r.Use(gin.Recovery())   // panic → 500 JSON (no crash)
r.Use(ginLogger())      // structured request logging
r.Use(cors.New(...))    // CORS headers

v1 := r.Group("/api/v1")
v1.POST("/products", createHandler)
v1.GET("/products/:id", getHandler)
v1.POST("/products/:id/deduct", deductHandler)
```

**Gin-specific features used:**
- `ShouldBindJSON` — validates request body against struct tags (`binding:"required,min=1"`)
- `c.Param("id")` — path variable extraction
- `gin.Recovery()` — wraps panics into structured JSON 500 responses
- `gin.CustomRecovery()` — custom panic handler with logging

---

### Error and Exception Handling in Go

**Three-layer error handling strategy:**

**Layer 1 — Repository sentinel errors:**
```go
// Defined in repository package — never expose raw DB errors
var (
    ErrNotFound          = errors.New("product not found")
    ErrConflictVersion   = errors.New("concurrent modification detected, please retry")
    ErrInsufficientBalance = errors.New("insufficient product balance")
    ErrDuplicateCode     = errors.New("product code already exists")
)
```

**Layer 2 — Service wraps with context:**
```go
// Wraps repository errors with context for logging
func (s *InvoiceService) Print(ctx context.Context, id string) (*PrintResponse, error) {
    invoice, err := s.repo.GetByID(ctx, id)
    if err != nil {
        return nil, err  // sentinel propagates up
    }
    if invoice.Status != StatusOpen {
        return nil, ErrNotOpen  // business rule error
    }
    // ...
}
```

**Layer 3 — Handler maps to HTTP:**
```go
// Handler maps sentinel errors to HTTP status codes
func handlePrint(c *gin.Context) {
    result, err := svc.Print(c.Request.Context(), c.Param("id"))
    if err != nil {
        switch {
        case errors.Is(err, service.ErrNotOpen):
            c.JSON(409, gin.H{"error": "invoice is already closed"})
        case errors.Is(err, repository.ErrNotFound):
            c.JSON(404, gin.H{"error": "invoice not found"})
        default:
            c.JSON(503, gin.H{"error": err.Error(), "retryable": true})
        }
        return
    }
    c.JSON(200, result)
}
```

**Panic recovery** (via `gin.Recovery()`):
```go
// Prevents server crash on unexpected panics
// Returns structured JSON instead of HTML error page
r.Use(gin.CustomRecovery(func(c *gin.Context, recovered interface{}) {
    log.Printf("[PANIC] %v", recovered)
    c.JSON(500, gin.H{"error": "internal server error"})
}))
```

**Graceful shutdown:**
```go
// Wait for OS signal, shutdown with 10s timeout
quit := make(chan os.Signal, 1)
signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
<-quit

ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
defer cancel()
srv.Shutdown(ctx)  // drains in-flight requests before stopping
```

---

### Fault Handling: Circuit Breaker

**Scenario:** Inventory Service goes down while printing an invoice.

**Without circuit breaker:** billing-service hangs for 5s per request, eventually exhausting connection pools and slowing down everything.

**With circuit breaker:**

```
States:  CLOSED ──(3 failures)──► OPEN ──(10s cooldown)──► HALF-OPEN ──(1 success)──► CLOSED

CLOSED:    requests pass through normally
OPEN:      requests fail immediately with ErrCircuitOpen (no HTTP call)
HALF-OPEN: one probe request allowed; success → CLOSED; failure → OPEN
```

```go
func (c *InventoryClient) DeductBalance(ctx context.Context, productID string, req DeductRequest) (*DeductResponse, error) {
    if !c.cb.Allow() {
        // Circuit is OPEN — fail fast, no HTTP call
        return nil, ErrCircuitOpen
    }

    resp, err := c.http.Do(httpReq)
    if err != nil {
        c.cb.RecordFailure()  // increment failure counter
        return nil, err
    }

    c.cb.RecordSuccess()  // reset counter, go to CLOSED
    return parseResponse(resp)
}
```

**Frontend response when circuit is open:**
```typescript
// billing.service.ts
if (err.status === 503) {
  message = err.error?.error
    ?? 'Service temporarily unavailable. Please try again in a few seconds.';
}
```
The user sees a snackbar: *"inventory service unavailable (circuit breaker open). Please try again in a few seconds"* — not a generic timeout error.

---

### Concurrency Handling: Optimistic Locking

**Scenario:** Two invoices simultaneously try to deduct the last unit of product X (balance = 1).

**Problem without concurrency control:**
```
Thread A: reads balance = 1, passes check, deducts → balance = 0
Thread B: reads balance = 1 (stale), passes check, deducts → balance = -1 ❌
```

**Solution — optimistic locking with `version` field:**

```go
// Each product row has a version counter
// UPDATE only succeeds if version hasn't changed since we read it

result, err := tx.ExecContext(ctx, `
    UPDATE products
    SET balance = $1, version = version + 1, updated_at = NOW()
    WHERE id = $2 AND version = $3`,   -- ← optimistic lock condition
    newBalance, productID, p.Version)

rows, _ := result.RowsAffected()
if rows == 0 {
    return nil, ErrConflictVersion  // another transaction won → retry
}
```

**Retry loop:** The service retries up to 3 times with exponential backoff (20ms, 40ms, 60ms) before returning `ErrConflictVersion` to the caller.

**Result:** Thread A succeeds. Thread B reads the updated version, detects balance = 0, and returns `ErrInsufficientBalance` — the correct business error.

---

### Idempotency

**Problem:** Billing-service crashes after deducting inventory but before closing the invoice. On retry, inventory would be deducted twice.

**Solution — `deduction_log` table:**

```sql
CREATE TABLE deduction_log (
    idempotency_key TEXT PRIMARY KEY,   -- unique per operation
    product_id      TEXT NOT NULL,
    quantity        INTEGER NOT NULL,
    old_balance     INTEGER NOT NULL,
    new_balance     INTEGER NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL
);
```

**Key format:** `"invoice:{invoiceId}:product:{productId}"`

**Flow:**
```go
// 1. Check if already processed
var cached DeductBalanceResponse
err := db.Get(&cached, `SELECT ... FROM deduction_log WHERE idempotency_key = $1`, key)
if err == nil {
    cached.Idempotent = true
    return &cached, nil  // return cached result, no double-deduction
}

// 2. Process and log atomically
tx.ExecContext(`UPDATE products SET balance = $1 WHERE id = $2 AND version = $3`, ...)
tx.ExecContext(`INSERT INTO deduction_log ... ON CONFLICT (idempotency_key) DO NOTHING`, ...)
tx.Commit()
```

If billing retries the same print operation, inventory returns the same result without touching the balance again.

---

## API Reference

### Inventory Service (`:8081`)

```
GET    /health
GET    /api/v1/products
POST   /api/v1/products         { code, description, balance }
GET    /api/v1/products/:id
PUT    /api/v1/products/:id     { description, balance }
DELETE /api/v1/products/:id
POST   /api/v1/products/:id/deduct  { idempotency_key, quantity }
```

### Billing Service (`:8082`)

```
GET    /health                        → includes inventory_circuit state
GET    /api/v1/invoices
POST   /api/v1/invoices               { items: [{product_id, product_code, product_name, quantity}] }
GET    /api/v1/invoices/:id
DELETE /api/v1/invoices/:id
POST   /api/v1/invoices/:id/print     → deducts inventory + closes invoice
```

---

## Simulating Fault Scenarios

### Circuit Breaker Demo

```bash
# 1. Start the system
docker-compose up --build

# 2. Stop inventory-service to simulate failure
docker-compose stop inventory-service

# 3. Try to print an invoice in the UI
# → After 3 attempts, circuit opens
# → User sees: "inventory service unavailable (circuit breaker open)"

# 4. Check circuit state
curl http://localhost:8082/health
# → { "inventory_circuit": "OPEN" }

# 5. Restart inventory-service
docker-compose start inventory-service

# 6. Wait ~10 seconds (cooldown), try print again
# → Circuit probes, succeeds, goes back to CLOSED
```

### Concurrency Demo

```bash
# Send two simultaneous deduction requests for the same product
# (product balance = 1)

PRODUCT_ID="<your-product-uuid>"
KEY1="test:concurrent:1"
KEY2="test:concurrent:2"

curl -X POST http://localhost:8081/api/v1/products/$PRODUCT_ID/deduct \
  -H "Content-Type: application/json" \
  -d '{"idempotency_key":"'$KEY1'","quantity":1}' &

curl -X POST http://localhost:8081/api/v1/products/$PRODUCT_ID/deduct \
  -H "Content-Type: application/json" \
  -d '{"idempotency_key":"'$KEY2'","quantity":1}' &

wait
# One returns 200 OK (balance → 0)
# One returns 422 Unprocessable Entity (insufficient balance)
```

---

## File Structure

```
invoice-system/
├── docker-compose.yml
├── inventory-service/
│   ├── go.mod
│   ├── Dockerfile
│   └── internal/
│       ├── model/product.go        ← entities + request/response types
│       ├── repository/             ← DB queries, optimistic lock, idempotency
│       ├── handler/                ← HTTP handlers, error→status mapping
│       └── middleware/             ← logger, recovery, health check
│   └── cmd/server/main.go         ← wiring, migrations, graceful shutdown
│
├── billing-service/
│   ├── go.mod
│   ├── Dockerfile
│   └── internal/
│       ├── model/invoice.go
│       ├── repository/             ← invoice DB queries
│       ├── service/invoice_service.go ← print workflow + rollback
│       ├── client/inventory_client.go ← circuit breaker implementation
│       └── handler/
│   └── cmd/server/main.go
│
└── frontend/
    ├── angular.json
    ├── proxy.conf.json             ← dev proxy to both services
    ├── nginx.conf                  ← prod reverse proxy + SPA routing
    ├── Dockerfile
    └── src/app/
        ├── core/
        │   ├── models/index.ts      ← TypeScript interfaces
        │   ├── services/
        │   │   ├── inventory.service.ts  ← BehaviorSubject cache + RxJS
        │   │   ├── billing.service.ts    ← print flow + finalize
        │   │   └── notification.service.ts ← Material snackbar wrapper
        │   └── interceptors/
        │       └── error.interceptor.ts  ← global HTTP error handler
        └── features/
            ├── products/
            │   ├── product-list/    ← ngOnInit, takeUntilDestroyed, signals
            │   └── product-form/    ← dialog form, ngOnInit patch
            └── invoices/
                ├── invoice-list/    ← print button, per-row loading state
                └── invoice-form/    ← FormArray for dynamic product rows
```
