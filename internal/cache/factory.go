package cache

import (
	"fmt"

	"github.com/Emmanue707/go-web-starter/internal/config"
)

func NewFromConfig(cfg *config.Config) (Cache, error) {
	switch cfg.CacheDriver {
	case "memory", "":
		return NewMemory(cfg.CacheMaxEntries, cfg.CacheSweepInterval), nil
	case "redis":
		url := cfg.CacheRedisURL
		if url == "" {
			url = cfg.CacheRedisAddr
		}
		if url == "" {
			return nil, fmt.Errorf("CACHE_REDIS_URL required for redis cache")
		}
		return NewRedis(url)
	default:
		return nil, fmt.Errorf("unsupported CACHE_DRIVER %q", cfg.CacheDriver)
	}
}
