package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"
)

type Config struct {
	GRPCAddr        string
	MetricsAddr     string
	LogLevel        slog.Level
	PostgresDSN     string
	RedisAddr       string
	RedisDB         int
	RedisPassword   string
	ReportCacheTTL  time.Duration
	BudgetsCacheTTL time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		GRPCAddr:      getEnv("LEDGER_GRPC_ADDR", ":9090"),
		MetricsAddr:   getEnv("METRICS_ADDR", ":2112"),
		PostgresDSN:   os.Getenv("POSTGRES_DSN"),
		RedisAddr:     getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword: os.Getenv("REDIS_PASSWORD"),
	}
	if cfg.PostgresDSN == "" {
		return Config{}, errors.New("POSTGRES_DSN is required")
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(getEnv("LOG_LEVEL", "info"))); err != nil {
		return Config{}, fmt.Errorf("parse LOG_LEVEL: %w", err)
	}

	db, err := strconv.Atoi(getEnv("REDIS_DB", "0"))
	if err != nil {
		return Config{}, fmt.Errorf("parse REDIS_DB: %w", err)
	}
	cfg.RedisDB = db

	if cfg.ReportCacheTTL, err = cacheTTL("REPORT_CACHE_TTL"); err != nil {
		return Config{}, err
	}
	if cfg.BudgetsCacheTTL, err = cacheTTL("BUDGETS_CACHE_TTL"); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// cacheTTL читает TTL кеша, по умолчанию 30s. Ноль в Redis означает «хранить вечно», поэтому TTL должен быть положительным.
func cacheTTL(key string) (time.Duration, error) {
	ttl, err := time.ParseDuration(getEnv(key, "30s"))
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	if ttl <= 0 {
		return 0, fmt.Errorf("%s must be positive", key)
	}
	return ttl, nil
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
