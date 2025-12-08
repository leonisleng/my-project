package ratelimit

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"

	"my-project/pkg/response"
)

// Algorithm represents the rate limiting algorithm
type Algorithm string

const (
	// FixedWindow uses a fixed time window for counting
	FixedWindow Algorithm = "fixed_window"
	// SlidingWindow uses a sliding time window for counting
	SlidingWindow Algorithm = "sliding_window"
	// TokenBucket uses a token bucket algorithm
	TokenBucket Algorithm = "token_bucket"
)

// Config represents rate limiter configuration
type Config struct {
	// Key prefix for Redis keys
	Prefix string
	// Rate limit: number of requests allowed
	Limit int
	// Time window for the rate limit
	Window time.Duration
	// Algorithm to use
	Algorithm Algorithm
	// KeyFunc generates the rate limit key (default: client IP)
	KeyFunc func(c *gin.Context) string
	// SkipFunc returns true to skip rate limiting for certain requests
	SkipFunc func(c *gin.Context) bool
	// ErrorHandler handles rate limit exceeded errors
	ErrorHandler func(c *gin.Context, info *LimitInfo)
}

// LimitInfo contains information about the current rate limit status
type LimitInfo struct {
	Limit      int           // Maximum requests allowed
	Remaining  int           // Remaining requests in current window
	ResetAt    time.Time     // When the rate limit resets
	RetryAfter time.Duration // How long to wait before retrying
}

// Limiter provides rate limiting functionality
type Limiter struct {
	client *redis.Client
	config Config
}

// Client returns the underlying Redis client
func (l *Limiter) Client() *redis.Client {
	return l.client
}

// DefaultConfig returns default rate limiter configuration
func DefaultConfig() Config {
	return Config{
		Prefix:    "ratelimit",
		Limit:     100,
		Window:    time.Minute,
		Algorithm: SlidingWindow,
		KeyFunc: func(c *gin.Context) string {
			return c.ClientIP()
		},
		SkipFunc: nil,
		ErrorHandler: func(c *gin.Context, info *LimitInfo) {
			c.Header("X-RateLimit-Limit", strconv.Itoa(info.Limit))
			c.Header("X-RateLimit-Remaining", strconv.Itoa(info.Remaining))
			c.Header("X-RateLimit-Reset", strconv.FormatInt(info.ResetAt.Unix(), 10))
			c.Header("Retry-After", strconv.Itoa(int(info.RetryAfter.Seconds())))
			response.Error(c, http.StatusTooManyRequests, "Rate limit exceeded")
		},
	}
}

// NewLimiter creates a new rate limiter
func NewLimiter(client *redis.Client, config Config) *Limiter {
	if config.Prefix == "" {
		config.Prefix = "ratelimit"
	}
	if config.Limit <= 0 {
		config.Limit = 100
	}
	if config.Window <= 0 {
		config.Window = time.Minute
	}
	if config.Algorithm == "" {
		config.Algorithm = SlidingWindow
	}
	if config.KeyFunc == nil {
		config.KeyFunc = func(c *gin.Context) string {
			return c.ClientIP()
		}
	}
	if config.ErrorHandler == nil {
		config.ErrorHandler = DefaultConfig().ErrorHandler
	}

	return &Limiter{
		client: client,
		config: config,
	}
}

// key generates the Redis key for rate limiting
func (l *Limiter) key(identifier string) string {
	return fmt.Sprintf("%s:%s", l.config.Prefix, identifier)
}

// Allow checks if the request should be allowed
func (l *Limiter) Allow(ctx context.Context, identifier string) (*LimitInfo, bool, error) {
	switch l.config.Algorithm {
	case FixedWindow:
		return l.allowFixedWindow(ctx, identifier)
	case SlidingWindow:
		return l.allowSlidingWindow(ctx, identifier)
	case TokenBucket:
		return l.allowTokenBucket(ctx, identifier)
	default:
		return l.allowSlidingWindow(ctx, identifier)
	}
}

// allowFixedWindow implements fixed window rate limiting
func (l *Limiter) allowFixedWindow(ctx context.Context, identifier string) (*LimitInfo, bool, error) {
	key := l.key(identifier)
	windowSeconds := int64(l.config.Window.Seconds())
	currentWindow := time.Now().Unix() / windowSeconds
	windowKey := fmt.Sprintf("%s:%d", key, currentWindow)

	// Lua script for atomic increment and check
	script := redis.NewScript(`
		local current = redis.call("incr", KEYS[1])
		if current == 1 then
			redis.call("expire", KEYS[1], ARGV[1])
		end
		return current
	`)

	count, err := script.Run(ctx, l.client, []string{windowKey}, windowSeconds).Int64()
	if err != nil {
		return nil, false, fmt.Errorf("ratelimit: failed to check rate limit: %w", err)
	}

	resetAt := time.Unix((currentWindow+1)*windowSeconds, 0)
	remaining := l.config.Limit - int(count)
	if remaining < 0 {
		remaining = 0
	}

	info := &LimitInfo{
		Limit:      l.config.Limit,
		Remaining:  remaining,
		ResetAt:    resetAt,
		RetryAfter: time.Until(resetAt),
	}

	return info, count <= int64(l.config.Limit), nil
}

// allowSlidingWindow implements sliding window rate limiting using sorted sets
func (l *Limiter) allowSlidingWindow(ctx context.Context, identifier string) (*LimitInfo, bool, error) {
	key := l.key(identifier)
	now := time.Now()
	windowStart := now.Add(-l.config.Window).UnixMicro()
	nowMicro := now.UnixMicro()

	// Lua script for atomic sliding window check
	script := redis.NewScript(`
		local key = KEYS[1]
		local window_start = tonumber(ARGV[1])
		local now = tonumber(ARGV[2])
		local limit = tonumber(ARGV[3])
		local window_ms = tonumber(ARGV[4])
		
		-- Remove old entries
		redis.call("zremrangebyscore", key, "-inf", window_start)
		
		-- Count current entries
		local count = redis.call("zcard", key)
		
		if count < limit then
			-- Add new entry with current timestamp as score
			redis.call("zadd", key, now, now .. "-" .. math.random())
			-- Set expiry
			redis.call("pexpire", key, window_ms)
			return {count + 1, 1}
		else
			return {count, 0}
		end
	`)

	result, err := script.Run(ctx, l.client, []string{key}, windowStart, nowMicro, l.config.Limit, int64(l.config.Window/time.Millisecond)).Slice()
	if err != nil {
		return nil, false, fmt.Errorf("ratelimit: failed to check rate limit: %w", err)
	}

	count := result[0].(int64)
	allowed := result[1].(int64) == 1

	remaining := l.config.Limit - int(count)
	if remaining < 0 {
		remaining = 0
	}

	info := &LimitInfo{
		Limit:      l.config.Limit,
		Remaining:  remaining,
		ResetAt:    now.Add(l.config.Window),
		RetryAfter: l.config.Window / time.Duration(l.config.Limit),
	}

	return info, allowed, nil
}

// allowTokenBucket implements token bucket rate limiting
func (l *Limiter) allowTokenBucket(ctx context.Context, identifier string) (*LimitInfo, bool, error) {
	key := l.key(identifier)
	now := time.Now().UnixMicro()
	refillRate := float64(l.config.Limit) / float64(l.config.Window/time.Second) // tokens per second

	// Lua script for token bucket algorithm
	script := redis.NewScript(`
		local key = KEYS[1]
		local now = tonumber(ARGV[1])
		local capacity = tonumber(ARGV[2])
		local refill_rate = tonumber(ARGV[3])
		local window_ms = tonumber(ARGV[4])
		
		-- Get current bucket state
		local bucket = redis.call("hmget", key, "tokens", "last_update")
		local tokens = tonumber(bucket[1])
		local last_update = tonumber(bucket[2])
		
		-- Initialize if not exists
		if not tokens then
			tokens = capacity
			last_update = now
		end
		
		-- Calculate tokens to add based on time elapsed
		local elapsed = (now - last_update) / 1000000.0 -- convert to seconds
		tokens = math.min(capacity, tokens + elapsed * refill_rate)
		
		local allowed = 0
		if tokens >= 1 then
			tokens = tokens - 1
			allowed = 1
		end
		
		-- Update bucket state
		redis.call("hmset", key, "tokens", tokens, "last_update", now)
		redis.call("pexpire", key, window_ms)
		
		return {math.floor(tokens), allowed}
	`)

	result, err := script.Run(ctx, l.client, []string{key}, now, l.config.Limit, refillRate, int64(l.config.Window/time.Millisecond)*2).Slice()
	if err != nil {
		return nil, false, fmt.Errorf("ratelimit: failed to check rate limit: %w", err)
	}

	remaining := int(result[0].(int64))
	allowed := result[1].(int64) == 1

	// Calculate retry after based on refill rate
	var retryAfter time.Duration
	if !allowed {
		retryAfter = time.Duration(float64(time.Second) / refillRate)
	}

	info := &LimitInfo{
		Limit:      l.config.Limit,
		Remaining:  remaining,
		ResetAt:    time.Now().Add(l.config.Window),
		RetryAfter: retryAfter,
	}

	return info, allowed, nil
}

// Middleware returns a Gin middleware for rate limiting
func (l *Limiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Check if we should skip rate limiting
		if l.config.SkipFunc != nil && l.config.SkipFunc(c) {
			c.Next()
			return
		}

		// Get the rate limit key
		key := l.config.KeyFunc(c)

		// Check rate limit
		info, allowed, err := l.Allow(c.Request.Context(), key)
		if err != nil {
			// On error, allow the request but log it
			c.Next()
			return
		}

		// Set rate limit headers
		c.Header("X-RateLimit-Limit", strconv.Itoa(info.Limit))
		c.Header("X-RateLimit-Remaining", strconv.Itoa(info.Remaining))
		c.Header("X-RateLimit-Reset", strconv.FormatInt(info.ResetAt.Unix(), 10))

		if !allowed {
			l.config.ErrorHandler(c, info)
			c.Abort()
			return
		}

		c.Next()
	}
}

// MiddlewareWithConfig creates a middleware with custom configuration
func MiddlewareWithConfig(client *redis.Client, config Config) gin.HandlerFunc {
	limiter := NewLimiter(client, config)
	return limiter.Middleware()
}

// IPRateLimiter creates a rate limiter based on client IP
func IPRateLimiter(client *redis.Client, limit int, window time.Duration) gin.HandlerFunc {
	config := DefaultConfig()
	config.Limit = limit
	config.Window = window
	return NewLimiter(client, config).Middleware()
}

// UserRateLimiter creates a rate limiter based on user ID
// userIDFunc should return the user ID from the context
func UserRateLimiter(client *redis.Client, limit int, window time.Duration, userIDFunc func(c *gin.Context) string) gin.HandlerFunc {
	config := DefaultConfig()
	config.Prefix = "ratelimit:user"
	config.Limit = limit
	config.Window = window
	config.KeyFunc = userIDFunc
	return NewLimiter(client, config).Middleware()
}

// EndpointRateLimiter creates a rate limiter based on endpoint + client IP
func EndpointRateLimiter(client *redis.Client, limit int, window time.Duration) gin.HandlerFunc {
	config := DefaultConfig()
	config.Prefix = "ratelimit:endpoint"
	config.Limit = limit
	config.Window = window
	config.KeyFunc = func(c *gin.Context) string {
		return fmt.Sprintf("%s:%s:%s", c.Request.Method, c.FullPath(), c.ClientIP())
	}
	return NewLimiter(client, config).Middleware()
}
