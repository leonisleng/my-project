package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"time"

	"github.com/go-redis/redis/v8"
)

// SmartCache is a cache with built-in protection against common issues:
// - Cache penetration (bloom filter + null cache)
// - Cache breakdown (singleflight)
// - Cache avalanche (random TTL jitter)
type SmartCache struct {
	client       *redis.Client
	prefix       string
	singleFlight *SingleFlight
	bloomFilter  *BloomFilter
	nullCache    *NullCache

	// Configuration
	defaultTTL  time.Duration
	ttlJitter   float64 // 0.1 = 10% jitter
	enableBloom bool
	enableNull  bool
	nullTTL     time.Duration
}

// SmartCacheConfig contains smart cache configuration
type SmartCacheConfig struct {
	Prefix      string
	DefaultTTL  time.Duration
	TTLJitter   float64 // Random TTL variation to prevent avalanche (0.0-1.0)
	EnableBloom bool    // Enable bloom filter for penetration prevention
	BloomConfig BloomFilterConfig
	EnableNull  bool          // Enable null cache for penetration prevention
	NullTTL     time.Duration // TTL for null markers
}

// DefaultSmartCacheConfig returns default configuration
func DefaultSmartCacheConfig(prefix string) SmartCacheConfig {
	return SmartCacheConfig{
		Prefix:      prefix,
		DefaultTTL:  10 * time.Minute,
		TTLJitter:   0.1, // 10% random variation
		EnableBloom: false,
		BloomConfig: DefaultBloomConfig(prefix + ":bloom"),
		EnableNull:  true,
		NullTTL:     1 * time.Minute, // Short TTL for null markers
	}
}

// NewSmartCache creates a new smart cache
func NewSmartCache(client *redis.Client, config SmartCacheConfig) *SmartCache {
	sc := &SmartCache{
		client:       client,
		prefix:       config.Prefix,
		singleFlight: NewSingleFlight(),
		defaultTTL:   config.DefaultTTL,
		ttlJitter:    config.TTLJitter,
		enableBloom:  config.EnableBloom,
		enableNull:   config.EnableNull,
		nullTTL:      config.NullTTL,
	}

	if config.EnableBloom {
		sc.bloomFilter = NewBloomFilter(client, config.BloomConfig)
	}

	if config.EnableNull {
		sc.nullCache = NewNullCache(client, config.Prefix+":null")
	}

	return sc
}

// key generates the full cache key
func (sc *SmartCache) key(k string) string {
	return fmt.Sprintf("%s:%s", sc.prefix, k)
}

// jitterTTL adds random jitter to TTL to prevent cache avalanche
func (sc *SmartCache) jitterTTL(ttl time.Duration) time.Duration {
	if sc.ttlJitter <= 0 {
		return ttl
	}
	// Add random jitter: ttl * (1 - jitter/2 + random*jitter)
	jitter := (rand.Float64() - 0.5) * sc.ttlJitter
	return time.Duration(float64(ttl) * (1 + jitter))
}

// Get retrieves a value from cache
// Returns redis.Nil if key doesn't exist
func (sc *SmartCache) Get(ctx context.Context, key string, dest any) error {
	// Check null cache first (if enabled)
	if sc.enableNull && sc.nullCache != nil {
		isNull, err := sc.nullCache.IsNull(ctx, key)
		if err == nil && isNull {
			return redis.Nil // Known non-existent
		}
	}

	data, err := sc.client.Get(ctx, sc.key(key)).Bytes()
	if err != nil {
		return err
	}

	return json.Unmarshal(data, dest)
}

// Set stores a value in cache with TTL
func (sc *SmartCache) Set(ctx context.Context, key string, value any, ttl ...time.Duration) error {
	duration := sc.defaultTTL
	if len(ttl) > 0 {
		duration = ttl[0]
	}

	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("smart cache: failed to marshal value: %w", err)
	}

	// Apply jitter to prevent avalanche
	jitteredTTL := sc.jitterTTL(duration)

	// Add to bloom filter (if enabled)
	if sc.enableBloom && sc.bloomFilter != nil {
		_ = sc.bloomFilter.Add(ctx, key)
	}

	// Remove from null cache (if enabled)
	if sc.enableNull && sc.nullCache != nil {
		_ = sc.nullCache.Remove(ctx, key)
	}

	return sc.client.Set(ctx, sc.key(key), data, jitteredTTL).Err()
}

// Delete removes a key from cache
func (sc *SmartCache) Delete(ctx context.Context, keys ...string) error {
	if len(keys) == 0 {
		return nil
	}

	fullKeys := make([]string, len(keys))
	for i, k := range keys {
		fullKeys[i] = sc.key(k)
	}

	return sc.client.Del(ctx, fullKeys...).Err()
}

// GetOrLoad gets a value from cache, or loads it using the provided function
// This method handles:
// - SingleFlight: prevents multiple simultaneous loads for the same key
// - Bloom filter: prevents loading known non-existent keys
// - Null cache: caches non-existent results
func (sc *SmartCache) GetOrLoad(ctx context.Context, key string, dest any, loader func() (any, error), ttl ...time.Duration) error {
	// Try to get from cache first
	err := sc.Get(ctx, key, dest)
	if err == nil {
		return nil // Cache hit
	}

	if !errors.Is(err, redis.Nil) {
		return err // Redis error
	}

	// Check bloom filter (if enabled) - might not exist
	if sc.enableBloom && sc.bloomFilter != nil {
		exists, err := sc.bloomFilter.Exists(ctx, key)
		if err == nil && !exists {
			return redis.Nil // Definitely doesn't exist
		}
	}

	// Check null cache (if enabled)
	if sc.enableNull && sc.nullCache != nil {
		isNull, err := sc.nullCache.IsNull(ctx, key)
		if err == nil && isNull {
			return redis.Nil // Known non-existent
		}
	}

	// Use singleflight to prevent cache breakdown
	result, loadErr, _ := sc.singleFlight.Do(key, func() (any, error) {
		// Double check cache (another goroutine might have loaded it)
		if err := sc.Get(ctx, key, dest); err == nil {
			return nil, nil // Already loaded
		}

		// Load from source
		data, err := loader()
		if err != nil {
			return nil, err
		}

		if data == nil {
			// Data doesn't exist, mark as null (if enabled)
			if sc.enableNull && sc.nullCache != nil {
				_ = sc.nullCache.MarkNull(ctx, key, int(sc.nullTTL.Seconds()))
			}
			return nil, redis.Nil
		}

		// Cache the result
		duration := sc.defaultTTL
		if len(ttl) > 0 {
			duration = ttl[0]
		}
		if err := sc.Set(ctx, key, data, duration); err != nil {
			return data, err
		}

		return data, nil
	})

	if loadErr != nil {
		return loadErr
	}

	if result == nil {
		return nil // Already unmarshaled in the check above
	}

	// Unmarshal the result into dest
	jsonData, err := json.Marshal(result)
	if err != nil {
		return err
	}
	return json.Unmarshal(jsonData, dest)
}

// GetOrLoadTyped is a type-safe version of GetOrLoad using generics
func GetOrLoadTyped[T any](ctx context.Context, sc *SmartCache, key string, loader func() (*T, error), ttl ...time.Duration) (*T, error) {
	var result T

	err := sc.GetOrLoad(ctx, key, &result, func() (any, error) {
		return loader()
	}, ttl...)

	if err != nil {
		return nil, err
	}

	return &result, nil
}

// MGet retrieves multiple values from cache
func (sc *SmartCache) MGet(ctx context.Context, keys []string, dest map[string]any) error {
	if len(keys) == 0 {
		return nil
	}

	fullKeys := make([]string, len(keys))
	for i, k := range keys {
		fullKeys[i] = sc.key(k)
	}

	values, err := sc.client.MGet(ctx, fullKeys...).Result()
	if err != nil {
		return err
	}

	for i, val := range values {
		if val != nil {
			str, ok := val.(string)
			if ok {
				var data any
				if err := json.Unmarshal([]byte(str), &data); err == nil {
					dest[keys[i]] = data
				}
			}
		}
	}

	return nil
}

// MSet stores multiple values in cache
func (sc *SmartCache) MSet(ctx context.Context, items map[string]any, ttl ...time.Duration) error {
	if len(items) == 0 {
		return nil
	}

	duration := sc.defaultTTL
	if len(ttl) > 0 {
		duration = ttl[0]
	}

	pipe := sc.client.Pipeline()
	for k, v := range items {
		data, err := json.Marshal(v)
		if err != nil {
			continue
		}
		jitteredTTL := sc.jitterTTL(duration)
		pipe.Set(ctx, sc.key(k), data, jitteredTTL)

		// Add to bloom filter
		if sc.enableBloom && sc.bloomFilter != nil {
			_ = sc.bloomFilter.Add(ctx, k)
		}
	}

	_, err := pipe.Exec(ctx)
	return err
}

// Invalidate invalidates cache and related protections for a key
func (sc *SmartCache) Invalidate(ctx context.Context, key string) error {
	// Delete from cache
	if err := sc.Delete(ctx, key); err != nil {
		return err
	}

	// Remove from null cache
	if sc.enableNull && sc.nullCache != nil {
		_ = sc.nullCache.Remove(ctx, key)
	}

	// Note: We don't remove from bloom filter as it doesn't support removal
	// The bloom filter will have a false positive, but that's acceptable

	return nil
}

// WarmUp pre-loads data into cache
// loader should return a map of key -> value
func (sc *SmartCache) WarmUp(ctx context.Context, loader func() (map[string]any, error), ttl ...time.Duration) error {
	items, err := loader()
	if err != nil {
		return err
	}

	return sc.MSet(ctx, items, ttl...)
}

// AddToBloom adds keys to bloom filter without caching values
// Useful for initializing bloom filter with existing database keys
func (sc *SmartCache) AddToBloom(ctx context.Context, keys []string) error {
	if !sc.enableBloom || sc.bloomFilter == nil {
		return nil
	}
	return sc.bloomFilter.AddBatch(ctx, keys)
}

// Stats returns cache statistics
func (sc *SmartCache) Stats() map[string]any {
	stats := map[string]any{
		"singleflight_inflight": sc.singleFlight.Stats(),
		"bloom_enabled":         sc.enableBloom,
		"null_enabled":          sc.enableNull,
	}
	return stats
}
