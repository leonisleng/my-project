package idempotent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
)

var (
	// ErrDuplicateRequest is returned when a duplicate request is detected
	ErrDuplicateRequest = errors.New("idempotent: duplicate request detected")
	// ErrRequestInProgress is returned when the same request is still being processed
	ErrRequestInProgress = errors.New("idempotent: request is still being processed")
)

// Status represents the status of an idempotent request
type Status string

const (
	StatusPending   Status = "pending"   // Request is being processed
	StatusCompleted Status = "completed" // Request completed successfully
	StatusFailed    Status = "failed"    // Request failed
)

// Result stores the result of an idempotent operation
type Result struct {
	Status    Status          `json:"status"`
	Data      json.RawMessage `json:"data,omitempty"`
	Error     string          `json:"error,omitempty"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// Handler provides idempotency functionality
type Handler struct {
	client     *redis.Client
	prefix     string
	expiration time.Duration // How long to keep the idempotency record
}

// Option is a function that configures the Handler
type Option func(*Handler)

// WithPrefix sets the key prefix
func WithPrefix(prefix string) Option {
	return func(h *Handler) {
		h.prefix = prefix
	}
}

// WithExpiration sets the expiration time for idempotency records
func WithExpiration(exp time.Duration) Option {
	return func(h *Handler) {
		h.expiration = exp
	}
}

// NewHandler creates a new idempotent Handler
func NewHandler(client *redis.Client, opts ...Option) *Handler {
	h := &Handler{
		client:     client,
		prefix:     "idempotent",
		expiration: 24 * time.Hour, // Default: keep records for 24 hours
	}

	for _, opt := range opts {
		opt(h)
	}

	return h
}

// key generates the Redis key for an idempotency key
func (h *Handler) key(idempotencyKey string) string {
	return fmt.Sprintf("%s:%s", h.prefix, idempotencyKey)
}

// Check checks if a request with the given idempotency key has been processed
// Returns the previous result if found, nil otherwise
func (h *Handler) Check(ctx context.Context, idempotencyKey string) (*Result, error) {
	data, err := h.client.Get(ctx, h.key(idempotencyKey)).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return nil, nil // Key not found, request is new
		}
		return nil, fmt.Errorf("idempotent: failed to check key: %w", err)
	}

	var result Result
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("idempotent: failed to unmarshal result: %w", err)
	}

	return &result, nil
}

// Start marks a request as being processed
// Returns error if the request is already being processed or has been completed
func (h *Handler) Start(ctx context.Context, idempotencyKey string) error {
	result := Result{
		Status:    StatusPending,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	data, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("idempotent: failed to marshal result: %w", err)
	}

	// Use SetNX to ensure atomicity
	success, err := h.client.SetNX(ctx, h.key(idempotencyKey), data, h.expiration).Result()
	if err != nil {
		return fmt.Errorf("idempotent: failed to set key: %w", err)
	}

	if !success {
		// Key already exists, check the status
		existing, err := h.Check(ctx, idempotencyKey)
		if err != nil {
			return err
		}
		if existing != nil {
			switch existing.Status {
			case StatusPending:
				return ErrRequestInProgress
			case StatusCompleted, StatusFailed:
				return ErrDuplicateRequest
			}
		}
	}

	return nil
}

// Complete marks a request as completed with the given result data
func (h *Handler) Complete(ctx context.Context, idempotencyKey string, data any) error {
	jsonData, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("idempotent: failed to marshal data: %w", err)
	}

	result := Result{
		Status:    StatusCompleted,
		Data:      jsonData,
		UpdatedAt: time.Now(),
	}

	return h.update(ctx, idempotencyKey, result)
}

// Fail marks a request as failed with the given error message
func (h *Handler) Fail(ctx context.Context, idempotencyKey string, errMsg string) error {
	result := Result{
		Status:    StatusFailed,
		Error:     errMsg,
		UpdatedAt: time.Now(),
	}

	return h.update(ctx, idempotencyKey, result)
}

// update updates an existing idempotency record
func (h *Handler) update(ctx context.Context, idempotencyKey string, result Result) error {
	// Get existing record to preserve CreatedAt
	existing, err := h.Check(ctx, idempotencyKey)
	if err != nil {
		return err
	}
	if existing != nil {
		result.CreatedAt = existing.CreatedAt
	} else {
		result.CreatedAt = result.UpdatedAt
	}

	data, err := json.Marshal(result)
	if err != nil {
		return fmt.Errorf("idempotent: failed to marshal result: %w", err)
	}

	// Use Set with KEEPTTL to preserve the expiration
	err = h.client.Set(ctx, h.key(idempotencyKey), data, redis.KeepTTL).Err()
	if err != nil {
		return fmt.Errorf("idempotent: failed to update key: %w", err)
	}

	return nil
}

// Delete removes an idempotency record
func (h *Handler) Delete(ctx context.Context, idempotencyKey string) error {
	return h.client.Del(ctx, h.key(idempotencyKey)).Err()
}

// Execute executes a function with idempotency protection
// If the request has been completed before, returns the previous result
// If the request is in progress, returns ErrRequestInProgress
func (h *Handler) Execute(ctx context.Context, idempotencyKey string, fn func() (any, error)) (any, error) {
	// Check if request has been processed before
	existing, err := h.Check(ctx, idempotencyKey)
	if err != nil {
		return nil, err
	}

	if existing != nil {
		switch existing.Status {
		case StatusPending:
			return nil, ErrRequestInProgress
		case StatusCompleted:
			// Return the previous result
			return existing.Data, nil
		case StatusFailed:
			// Previous request failed, but we can return the error info
			return nil, fmt.Errorf("previous request failed: %s", existing.Error)
		}
	}

	// Mark request as in progress
	if err := h.Start(ctx, idempotencyKey); err != nil {
		return nil, err
	}

	// Execute the function
	result, execErr := fn()

	if execErr != nil {
		// Mark as failed
		_ = h.Fail(ctx, idempotencyKey, execErr.Error())
		return nil, execErr
	}

	// Mark as completed
	if err := h.Complete(ctx, idempotencyKey, result); err != nil {
		return nil, err
	}

	return result, nil
}

// ExecuteWithRetry executes a function with idempotency protection
// If the request is in progress, it will retry after waiting
func (h *Handler) ExecuteWithRetry(ctx context.Context, idempotencyKey string, retryInterval time.Duration, maxRetries int, fn func() (any, error)) (any, error) {
	for i := 0; i <= maxRetries; i++ {
		result, err := h.Execute(ctx, idempotencyKey, fn)
		if err == nil {
			return result, nil
		}

		if !errors.Is(err, ErrRequestInProgress) {
			return nil, err
		}

		// Request is in progress, wait and retry
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(retryInterval):
			continue
		}
	}

	return nil, ErrRequestInProgress
}

// GetResult retrieves the result for a given idempotency key
// Unmarshal the data into the provided dest
func (h *Handler) GetResult(ctx context.Context, idempotencyKey string, dest any) error {
	result, err := h.Check(ctx, idempotencyKey)
	if err != nil {
		return err
	}
	if result == nil {
		return redis.Nil
	}

	if result.Status != StatusCompleted {
		return fmt.Errorf("idempotent: request status is %s", result.Status)
	}

	return json.Unmarshal(result.Data, dest)
}
