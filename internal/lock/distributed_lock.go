package lock

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"
)

var (
	// ErrLockNotAcquired is returned when the lock cannot be acquired
	ErrLockNotAcquired = errors.New("lock: failed to acquire lock")
	// ErrLockNotHeld is returned when trying to release a lock that is not held
	ErrLockNotHeld = errors.New("lock: lock not held")
)

// DistributedLock represents a Redis-based distributed lock
type DistributedLock struct {
	client     *redis.Client
	key        string
	value      string // unique value to identify the lock holder
	expiration time.Duration
}

// Locker provides distributed lock functionality
type Locker struct {
	client *redis.Client
	prefix string
}

// NewLocker creates a new Locker instance
func NewLocker(client *redis.Client, prefix string) *Locker {
	if prefix == "" {
		prefix = "lock"
	}
	return &Locker{
		client: client,
		prefix: prefix,
	}
}

// NewLock creates a new distributed lock for the given resource
func (l *Locker) NewLock(resource string, expiration time.Duration) *DistributedLock {
	return &DistributedLock{
		client:     l.client,
		key:        fmt.Sprintf("%s:%s", l.prefix, resource),
		value:      uuid.New().String(),
		expiration: expiration,
	}
}

// Acquire tries to acquire the lock
// Returns true if the lock was acquired, false otherwise
func (dl *DistributedLock) Acquire(ctx context.Context) (bool, error) {
	result, err := dl.client.SetNX(ctx, dl.key, dl.value, dl.expiration).Result()
	if err != nil {
		return false, fmt.Errorf("lock: failed to set lock: %w", err)
	}
	return result, nil
}

// AcquireWithRetry tries to acquire the lock with retry
func (dl *DistributedLock) AcquireWithRetry(ctx context.Context, retryInterval time.Duration, maxRetries int) (bool, error) {
	for i := 0; i < maxRetries; i++ {
		acquired, err := dl.Acquire(ctx)
		if err != nil {
			return false, err
		}
		if acquired {
			return true, nil
		}

		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(retryInterval):
			continue
		}
	}
	return false, nil
}

// Release releases the lock
// Only releases if the lock is held by this instance (same value)
func (dl *DistributedLock) Release(ctx context.Context) (bool, error) {
	// Lua script to ensure atomic check-and-delete
	// Only delete if the value matches (we still hold the lock)
	script := redis.NewScript(`
		if redis.call("get", KEYS[1]) == ARGV[1] then
			return redis.call("del", KEYS[1])
		else
			return 0
		end
	`)

	result, err := script.Run(ctx, dl.client, []string{dl.key}, dl.value).Int64()
	if err != nil {
		return false, fmt.Errorf("lock: failed to release lock: %w", err)
	}
	return result == 1, nil
}

// Extend extends the lock expiration
// Only extends if the lock is still held by this instance
func (dl *DistributedLock) Extend(ctx context.Context, expiration time.Duration) (bool, error) {
	script := redis.NewScript(`
		if redis.call("get", KEYS[1]) == ARGV[1] then
			return redis.call("pexpire", KEYS[1], ARGV[2])
		else
			return 0
		end
	`)

	result, err := script.Run(ctx, dl.client, []string{dl.key}, dl.value, int64(expiration/time.Millisecond)).Int64()
	if err != nil {
		return false, fmt.Errorf("lock: failed to extend lock: %w", err)
	}
	dl.expiration = expiration
	return result == 1, nil
}

// TTL returns the remaining time to live of the lock
func (dl *DistributedLock) TTL(ctx context.Context) (time.Duration, error) {
	return dl.client.TTL(ctx, dl.key).Result()
}

// WithLock executes a function with a lock
// Automatically acquires and releases the lock
func (l *Locker) WithLock(ctx context.Context, resource string, expiration time.Duration, fn func() error) error {
	lock := l.NewLock(resource, expiration)

	acquired, err := lock.Acquire(ctx)
	if err != nil {
		return err
	}
	if !acquired {
		return ErrLockNotAcquired
	}

	defer func() {
		// Release lock regardless of function result
		_, _ = lock.Release(ctx)
	}()

	return fn()
}

// WithLockRetry executes a function with a lock, with retry
func (l *Locker) WithLockRetry(ctx context.Context, resource string, expiration time.Duration, retryInterval time.Duration, maxRetries int, fn func() error) error {
	lock := l.NewLock(resource, expiration)

	acquired, err := lock.AcquireWithRetry(ctx, retryInterval, maxRetries)
	if err != nil {
		return err
	}
	if !acquired {
		return ErrLockNotAcquired
	}

	defer func() {
		_, _ = lock.Release(ctx)
	}()

	return fn()
}

// TryLock tries to acquire a lock and returns immediately
// Returns the lock if acquired, nil otherwise
func (l *Locker) TryLock(ctx context.Context, resource string, expiration time.Duration) (*DistributedLock, error) {
	lock := l.NewLock(resource, expiration)

	acquired, err := lock.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, nil
	}

	return lock, nil
}

// MustLock acquires a lock or returns an error
func (l *Locker) MustLock(ctx context.Context, resource string, expiration time.Duration) (*DistributedLock, error) {
	lock, err := l.TryLock(ctx, resource, expiration)
	if err != nil {
		return nil, err
	}
	if lock == nil {
		return nil, ErrLockNotAcquired
	}
	return lock, nil
}

// IsLocked checks if a resource is currently locked
func (l *Locker) IsLocked(ctx context.Context, resource string) (bool, error) {
	key := fmt.Sprintf("%s:%s", l.prefix, resource)
	result, err := l.client.Exists(ctx, key).Result()
	if err != nil {
		return false, fmt.Errorf("lock: failed to check lock: %w", err)
	}
	return result > 0, nil
}
