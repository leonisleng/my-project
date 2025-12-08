package provider

import (
	"github.com/go-redis/redis/v8"

	"my-project/internal/cache"
	"my-project/internal/config"
)

// NewRedis creates a new Redis client
func NewRedis(cfg *config.Config) (*redis.Client, error) {
	return cache.Init(&cfg.Redis)
}

// NewCache creates a new Cache instance with prefix
func NewCache(prefix string) *cache.Cache {
	return cache.NewCache(prefix)
}

// NewUserCache creates a cache instance for user module
func NewUserCache() *cache.Cache {
	return cache.NewCache("user")
}
