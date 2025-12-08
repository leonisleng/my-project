package cache

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"
	"time"

	"github.com/go-redis/redis/v8"
)

// BloomFilter is a Redis-based bloom filter for cache penetration prevention
// It uses multiple hash functions to check if an element might exist
// False positives are possible, but false negatives are not
type BloomFilter struct {
	client    *redis.Client
	key       string
	size      uint64 // number of bits
	hashCount uint   // number of hash functions
}

// BloomFilterConfig contains bloom filter configuration
type BloomFilterConfig struct {
	// Key is the Redis key for the bloom filter
	Key string
	// Size is the number of bits in the filter (larger = fewer false positives)
	// Recommended: 10 * expected_elements for ~1% false positive rate
	Size uint64
	// HashCount is the number of hash functions
	// Recommended: (size / expected_elements) * ln(2) ≈ 7 for optimal
	HashCount uint
}

// DefaultBloomConfig returns a default bloom filter configuration
// Suitable for ~1 million elements with ~1% false positive rate
func DefaultBloomConfig(key string) BloomFilterConfig {
	return BloomFilterConfig{
		Key:       key,
		Size:      10_000_000, // 10 million bits ≈ 1.25 MB
		HashCount: 7,
	}
}

// NewBloomFilter creates a new Redis-based bloom filter
func NewBloomFilter(client *redis.Client, config BloomFilterConfig) *BloomFilter {
	if config.Size == 0 {
		config.Size = 10_000_000
	}
	if config.HashCount == 0 {
		config.HashCount = 7
	}
	return &BloomFilter{
		client:    client,
		key:       config.Key,
		size:      config.Size,
		hashCount: config.HashCount,
	}
}

// hash generates multiple hash values for the given data
func (bf *BloomFilter) hash(data []byte) []uint64 {
	hashes := make([]uint64, bf.hashCount)

	// Use FNV-1a as base hash
	h1 := fnv.New64a()
	h1.Write(data)
	hash1 := h1.Sum64()

	// Use FNV-1 as second hash
	h2 := fnv.New64()
	h2.Write(data)
	hash2 := h2.Sum64()

	// Generate k hash values using double hashing technique
	// h(i) = h1 + i * h2
	for i := uint(0); i < bf.hashCount; i++ {
		hashes[i] = (hash1 + uint64(i)*hash2) % bf.size
	}

	return hashes
}

// Add adds an element to the bloom filter
func (bf *BloomFilter) Add(ctx context.Context, element string) error {
	hashes := bf.hash([]byte(element))

	pipe := bf.client.Pipeline()
	for _, h := range hashes {
		pipe.SetBit(ctx, bf.key, int64(h), 1)
	}
	_, err := pipe.Exec(ctx)
	return err
}

// AddBatch adds multiple elements to the bloom filter
func (bf *BloomFilter) AddBatch(ctx context.Context, elements []string) error {
	pipe := bf.client.Pipeline()
	for _, element := range elements {
		hashes := bf.hash([]byte(element))
		for _, h := range hashes {
			pipe.SetBit(ctx, bf.key, int64(h), 1)
		}
	}
	_, err := pipe.Exec(ctx)
	return err
}

// Exists checks if an element might exist in the bloom filter
// Returns true if the element might exist (could be false positive)
// Returns false if the element definitely does not exist
func (bf *BloomFilter) Exists(ctx context.Context, element string) (bool, error) {
	hashes := bf.hash([]byte(element))

	pipe := bf.client.Pipeline()
	cmds := make([]*redis.IntCmd, len(hashes))
	for i, h := range hashes {
		cmds[i] = pipe.GetBit(ctx, bf.key, int64(h))
	}
	_, err := pipe.Exec(ctx)
	if err != nil {
		return false, err
	}

	for _, cmd := range cmds {
		if cmd.Val() == 0 {
			return false, nil // Definitely not in the set
		}
	}
	return true, nil // Might be in the set
}

// ExistsBatch checks multiple elements at once
// Returns a map of element -> exists
func (bf *BloomFilter) ExistsBatch(ctx context.Context, elements []string) (map[string]bool, error) {
	result := make(map[string]bool)

	// Prepare all bit checks
	type check struct {
		element string
		cmds    []*redis.IntCmd
	}
	checks := make([]check, len(elements))

	pipe := bf.client.Pipeline()
	for i, element := range elements {
		hashes := bf.hash([]byte(element))
		cmds := make([]*redis.IntCmd, len(hashes))
		for j, h := range hashes {
			cmds[j] = pipe.GetBit(ctx, bf.key, int64(h))
		}
		checks[i] = check{element: element, cmds: cmds}
	}

	_, err := pipe.Exec(ctx)
	if err != nil {
		return nil, err
	}

	// Process results
	for _, c := range checks {
		exists := true
		for _, cmd := range c.cmds {
			if cmd.Val() == 0 {
				exists = false
				break
			}
		}
		result[c.element] = exists
	}

	return result, nil
}

// Reset clears the bloom filter
func (bf *BloomFilter) Reset(ctx context.Context) error {
	return bf.client.Del(ctx, bf.key).Err()
}

// Count returns an estimate of the number of elements in the filter
// This is an approximation based on the number of set bits
func (bf *BloomFilter) Count(ctx context.Context) (uint64, error) {
	setBits, err := bf.client.BitCount(ctx, bf.key, nil).Result()
	if err != nil {
		return 0, err
	}

	if setBits == 0 {
		return 0, nil
	}

	// Estimate using: n ≈ -(m/k) * ln(1 - x/m)
	// where m = size, k = hashCount, x = setBits
	m := float64(bf.size)
	k := float64(bf.hashCount)
	x := float64(setBits)

	// Avoid log(0)
	if x >= m {
		return uint64(m / k), nil
	}

	n := -(m / k) * math.Log(1-x/m)
	return uint64(n), nil
}

// ===== Null Object Cache for Cache Penetration =====

// NullCache stores empty markers for non-existent keys
// This prevents repeated database queries for keys that don't exist
type NullCache struct {
	client *redis.Client
	prefix string
}

// NewNullCache creates a new NullCache
func NewNullCache(client *redis.Client, prefix string) *NullCache {
	if prefix == "" {
		prefix = "null"
	}
	return &NullCache{
		client: client,
		prefix: prefix,
	}
}

// key generates the cache key
func (nc *NullCache) key(k string) string {
	return fmt.Sprintf("%s:%s", nc.prefix, k)
}

// MarkNull marks a key as non-existent
func (nc *NullCache) MarkNull(ctx context.Context, key string, ttlSeconds ...int) error {
	expiration := 60 * time.Second // default 60 seconds
	if len(ttlSeconds) > 0 {
		expiration = time.Duration(ttlSeconds[0]) * time.Second
	}
	return nc.client.Set(ctx, nc.key(key), "NULL", expiration).Err()
}

// IsNull checks if a key is marked as non-existent
func (nc *NullCache) IsNull(ctx context.Context, key string) (bool, error) {
	val, err := nc.client.Get(ctx, nc.key(key)).Result()
	if err == redis.Nil {
		return false, nil // Not marked as null, need to check database
	}
	if err != nil {
		return false, err
	}
	return val == "NULL", nil
}

// Remove removes the null marker (when data is created)
func (nc *NullCache) Remove(ctx context.Context, key string) error {
	return nc.client.Del(ctx, nc.key(key)).Err()
}
