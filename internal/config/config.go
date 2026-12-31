package config

import (
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	AppEnv  string
	AppName string

	HTTPAddr string
	BaseURL  string

	LogLevel  string
	LogFormat string

	DBDriver          string
	DBDSN             string
	DBMaxOpenConns    int
	DBMaxIdleConns    int
	DBConnMaxLifetime time.Duration
	DBConnMaxIdleTime time.Duration

	CacheDriver        string
	CacheRedisAddr     string
	CacheRedisURL      string
	CacheTTL           time.Duration
	CacheMaxEntries    int
	CacheSweepInterval time.Duration

	WorkerConcurrency  int
	WorkerPollInterval time.Duration
	WorkerStaleLock    time.Duration

	SessionSecret string

	TrustedProxyCIDRs []*net.IPNet

	RateLimitRPS            float64
	RateLimitBurst          int
	RateLimitLoginPerMin    int
	RateLimitRegisterPerMin int

	PasswordHashConcurrency int
	PasswordArgon2MemoryKiB uint32
	PasswordArgon2Time      uint32
	PasswordArgon2Threads   uint8
	PasswordHashBusyTimeout time.Duration

	SessionAbsoluteTTL time.Duration
	SessionSliding     bool
}

func Load() (*Config, error) {
	readEnvFileIfPresent()

	c := &Config{
		AppEnv:                  envOr("APP_ENV", "development"),
		AppName:                 envOr("APP_NAME", "go-web-starter"),
		HTTPAddr:                envOr("HTTP_ADDR", ":8080"),
		BaseURL:                 envOr("BASE_URL", "http://localhost:8080"),
		LogLevel:                envOr("LOG_LEVEL", "info"),
		LogFormat:               envOr("LOG_FORMAT", "json"),
		DBDriver:                envOr("DB_DRIVER", "sqlite"),
		DBDSN:                   envOr("DB_DSN", "file:app.db?_pragma=foreign_keys(1)"),
		DBMaxOpenConns:          envInt("DB_MAX_OPEN_CONNS", 10),
		DBMaxIdleConns:          envInt("DB_MAX_IDLE_CONNS", 5),
		DBConnMaxLifetime:       parseDuration("DB_CONN_MAX_LIFETIME", "30m"),
		DBConnMaxIdleTime:       parseDuration("DB_CONN_MAX_IDLE_TIME", "5m"),
		CacheDriver:             envOr("CACHE_DRIVER", "memory"),
		CacheRedisAddr:          envOr("CACHE_REDIS_ADDR", ""),
		CacheRedisURL:           envOr("CACHE_REDIS_URL", ""),
		CacheTTL:                parseDuration("CACHE_TTL", "15m"),
		CacheMaxEntries:         envInt("CACHE_MAX_ENTRIES", 5000),
		CacheSweepInterval:      parseDuration("CACHE_SWEEP_INTERVAL", "1m"),
		WorkerConcurrency:       envInt("WORKER_CONCURRENCY", 2),
		WorkerPollInterval:      parseDuration("WORKER_POLL_INTERVAL", "2s"),
		WorkerStaleLock:         parseDuration("WORKER_STALE_LOCK", "5m"),
		SessionSecret:           envOr("SESSION_SECRET", "dev-insecure-change-me"),
		RateLimitRPS:            envFloat("RATE_LIMIT_RPS", 10),
		RateLimitBurst:          envInt("RATE_LIMIT_BURST", 20),
		PasswordHashConcurrency: envInt("PASSWORD_HASH_CONCURRENCY", 2),
		PasswordArgon2MemoryKiB: envUint32("PASSWORD_ARGON2_MEMORY_KIB", 19456),
		PasswordArgon2Time:      envUint32("PASSWORD_ARGON2_TIME", 2),
		PasswordArgon2Threads:   uint8(envInt("PASSWORD_ARGON2_THREADS", 1)),
		PasswordHashBusyTimeout: parseDuration("PASSWORD_HASH_BUSY_TIMEOUT", "3s"),
		SessionAbsoluteTTL:      parseDuration("SESSION_ABSOLUTE_TTL", "336h"),
		SessionSliding:          envBool("SESSION_SLIDING", true),
		RateLimitLoginPerMin:    envInt("RATE_LIMIT_LOGIN_PER_MIN", 5),
		RateLimitRegisterPerMin: envInt("RATE_LIMIT_REGISTER_PER_MIN", 5),
	}

	if err := c.parseTrustedProxies(envOr("TRUSTED_PROXY_CIDRS", "127.0.0.0/8,10.0.0.0/8")); err != nil {
		return nil, err
	}

	return c, nil
}

func (c *Config) parseTrustedProxies(raw string) error {
	for part := range strings.SplitSeq(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		_, n, err := net.ParseCIDR(part)
		if err != nil {
			continue
		}
		c.TrustedProxyCIDRs = append(c.TrustedProxyCIDRs, n)
	}
	return nil
}

func envInt(key string, def int) int {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func envUint32(key string, def uint32) uint32 {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def
	}
	n, err := strconv.ParseUint(v, 10, 32)
	if err != nil {
		return def
	}
	return uint32(n)
}

func envFloat(key string, def float64) float64 {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def
	}
	return f
}
