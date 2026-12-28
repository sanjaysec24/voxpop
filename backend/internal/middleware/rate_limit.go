package middleware

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type rateLimitEntry struct {
	count     int
	expiresAt time.Time
}

// RateLimiter provides simple per-IP fixed-window rate limiting.
type RateLimiter struct {
	mu      sync.Mutex
	entries map[string]*rateLimitEntry
	limit   int
	window  time.Duration
}

// NewRateLimiter creates a per-IP rate limiter allowing up to `limit` requests per `window`.
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		entries: make(map[string]*rateLimitEntry),
		limit:   limit,
		window:  window,
	}
}

// Middleware enforces the rate limit per client IP.
func (rl *RateLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if rl.limit <= 0 || rl.window <= 0 {
			c.Next()
			return
		}

		ip := c.ClientIP()
		now := time.Now()

		rl.mu.Lock()
		entry, exists := rl.entries[ip]
		if !exists || now.After(entry.expiresAt) {
			rl.entries[ip] = &rateLimitEntry{
				count:     1,
				expiresAt: now.Add(rl.window),
			}
			// Periodically prune expired entries to bound memory usage.
			if len(rl.entries) > 1000 {
				for k, v := range rl.entries {
					if now.After(v.expiresAt) {
						delete(rl.entries, k)
					}
				}
			}
			rl.mu.Unlock()
			c.Next()
			return
		}

		if entry.count >= rl.limit {
			rl.mu.Unlock()
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"success": false,
				"message": "Too many authentication requests. Please try again later.",
			})
			return
		}

		entry.count++
		rl.mu.Unlock()
		c.Next()
	}
}
