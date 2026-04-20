package middleware

import (
	"log"
	"time"

	"github.com/gin-gonic/gin"
)

// Logger logs method, path, status, and latency for every request.
func Logger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		log.Printf("[inventory] %s %s → %d (%s)",
			c.Request.Method,
			c.Request.URL.Path,
			c.Writer.Status(),
			time.Since(start),
		)
	}
}

// Recovery wraps panic into a 500 JSON response instead of crashing the server.
// This is the primary fault-handling mechanism at the HTTP layer.
func Recovery() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered interface{}) {
		log.Printf("[inventory] PANIC recovered: %v", recovered)
		c.JSON(500, gin.H{
			"error":   "internal server error",
			"message": "an unexpected error occurred in inventory service",
		})
		c.Abort()
	})
}

// HealthCheck provides a /health endpoint used by billing-service
// to verify inventory availability before proceeding.
func HealthCheck(c *gin.Context) {
	c.JSON(200, gin.H{
		"service": "inventory-service",
		"status":  "healthy",
	})
}
