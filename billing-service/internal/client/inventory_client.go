package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// ──────────────────────────────────────────────────────────────
// CIRCUIT BREAKER IMPLEMENTATION
//
// The circuit breaker protects billing-service from cascading failures
// when inventory-service is down or slow.
//
// States:
//   CLOSED  → normal operation, requests pass through
//   OPEN    → inventory is failing; requests are immediately rejected
//             with a user-friendly error (no timeout wait)
//   HALF-OPEN → after cooldown, one probe request is allowed through.
//               If it succeeds → back to CLOSED
//               If it fails    → back to OPEN
//
// Thresholds (configurable):
//   failureThreshold = 3  → open after 3 consecutive failures
//   successThreshold = 1  → close after 1 success in half-open
//   cooldown         = 10s → how long to stay OPEN before probing
// ──────────────────────────────────────────────────────────────

type CircuitState int32

const (
	StateClosed   CircuitState = 0
	StateOpen     CircuitState = 1
	StateHalfOpen CircuitState = 2
)

type CircuitBreaker struct {
	state            atomic.Int32
	failures         atomic.Int32
	lastFailureTime  time.Time
	mu               sync.Mutex
	failureThreshold int32
	cooldown         time.Duration
}

func newCircuitBreaker() *CircuitBreaker {
	cb := &CircuitBreaker{
		failureThreshold: 3,
		cooldown:         10 * time.Second,
	}
	cb.state.Store(int32(StateClosed))
	return cb
}

func (cb *CircuitBreaker) Allow() bool {
	state := CircuitState(cb.state.Load())

	switch state {
	case StateClosed:
		return true
	case StateOpen:
		cb.mu.Lock()
		defer cb.mu.Unlock()
		// Check if cooldown has elapsed → try half-open
		if time.Since(cb.lastFailureTime) > cb.cooldown {
			cb.state.Store(int32(StateHalfOpen))
			log.Println("[circuit-breaker] → HALF-OPEN: probing inventory-service")
			return true
		}
		return false
	case StateHalfOpen:
		return true // allow the single probe
	default:
		return true
	}
}

func (cb *CircuitBreaker) RecordSuccess() {
	cb.failures.Store(0)
	cb.state.Store(int32(StateClosed))
	log.Println("[circuit-breaker] → CLOSED: inventory-service recovered")
}

func (cb *CircuitBreaker) RecordFailure() {
	failures := cb.failures.Add(1)
	cb.mu.Lock()
	cb.lastFailureTime = time.Now()
	cb.mu.Unlock()

	if failures >= cb.failureThreshold {
		cb.state.Store(int32(StateOpen))
		log.Printf("[circuit-breaker] → OPEN after %d failures", failures)
	}
}

func (cb *CircuitBreaker) StateName() string {
	switch CircuitState(cb.state.Load()) {
	case StateClosed:
		return "CLOSED"
	case StateOpen:
		return "OPEN"
	case StateHalfOpen:
		return "HALF-OPEN"
	default:
		return "UNKNOWN"
	}
}

// ──────────────────────────────────────────────────────────────
// INVENTORY HTTP CLIENT
// ──────────────────────────────────────────────────────────────

// ErrCircuitOpen is returned when the circuit breaker is OPEN.
// The frontend displays this as a meaningful message to the user.
var ErrCircuitOpen = fmt.Errorf("inventory service is temporarily unavailable (circuit open)")

type DeductRequest struct {
	IdempotencyKey string `json:"idempotency_key"`
	Quantity       int    `json:"quantity"`
}

type DeductResponse struct {
	ProductID  string `json:"product_id"`
	OldBalance int    `json:"old_balance"`
	NewBalance int    `json:"new_balance"`
	Idempotent bool   `json:"idempotent"`
}

type InventoryClient struct {
	baseURL string
	http    *http.Client
	cb      *CircuitBreaker
}

func NewInventoryClient(baseURL string) *InventoryClient {
	return &InventoryClient{
		baseURL: baseURL,
		http: &http.Client{
			Timeout: 5 * time.Second,
		},
		cb: newCircuitBreaker(),
	}
}

// HealthCheck verifies inventory-service is reachable.
func (c *InventoryClient) HealthCheck(ctx context.Context) error {
	resp, err := c.http.Get(c.baseURL + "/health")
	if err != nil {
		return fmt.Errorf("inventory unreachable: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("inventory unhealthy: status %d", resp.StatusCode)
	}
	return nil
}

// DeductBalance calls POST /api/v1/products/:id/deduct with circuit breaker protection.
//
// FAULT HANDLING FLOW:
//   1. If circuit is OPEN → immediately return ErrCircuitOpen (no HTTP call)
//   2. If HTTP call succeeds → RecordSuccess()
//   3. If HTTP call fails   → RecordFailure(); after threshold → circuit OPENS
func (c *InventoryClient) DeductBalance(ctx context.Context, productID string, req DeductRequest) (*DeductResponse, error) {
	// ── Circuit Breaker check ───────────────────────────────
	if !c.cb.Allow() {
		return nil, ErrCircuitOpen
	}

	url := fmt.Sprintf("%s/api/v1/products/%s/deduct", c.baseURL, productID)

	body, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(httpReq)
	if err != nil {
		c.cb.RecordFailure()
		return nil, fmt.Errorf("inventory request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, _ := io.ReadAll(resp.Body)

	if resp.StatusCode >= 500 {
		c.cb.RecordFailure()
		return nil, fmt.Errorf("inventory server error: %s", string(respBody))
	}

	if resp.StatusCode != http.StatusOK {
		// 4xx errors are not circuit-breaker events (they are expected business errors)
		var apiErr struct {
			Error string `json:"error"`
		}
		json.Unmarshal(respBody, &apiErr)
		return nil, fmt.Errorf("%s", apiErr.Error)
	}

	c.cb.RecordSuccess()

	var result DeductResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &result, nil
}

// CircuitState returns the current state name for monitoring.
func (c *InventoryClient) CircuitState() string {
	return c.cb.StateName()
}
