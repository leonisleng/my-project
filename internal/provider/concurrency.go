package provider

import (
	"time"

	"github.com/go-redis/redis/v8"

	"my-project/internal/idempotent"
	"my-project/internal/lock"
	"my-project/internal/ratelimit"
)

// NewLocker creates a new distributed lock manager
func NewLocker(client *redis.Client) *lock.Locker {
	return lock.NewLocker(client, "lock")
}

// NewIdempotentHandler creates a new idempotent handler
func NewIdempotentHandler(client *redis.Client) *idempotent.Handler {
	return idempotent.NewHandler(
		client,
		idempotent.WithPrefix("idempotent"),
		idempotent.WithExpiration(24*time.Hour),
	)
}

// NewRateLimiter creates a new rate limiter with default config
func NewRateLimiter(client *redis.Client) *ratelimit.Limiter {
	config := ratelimit.DefaultConfig()
	config.Limit = 100
	config.Window = time.Minute
	config.Algorithm = ratelimit.SlidingWindow
	return ratelimit.NewLimiter(client, config)
}
