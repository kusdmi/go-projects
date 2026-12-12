package config

import (
	"fmt"
	"log/slog"
	"os"
	"time"
)

type Config struct {
	HTTPAddr       string
	LedgerGRPCAddr string
	LedgerTimeout  time.Duration
	LogLevel       slog.Level
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:       getEnv("HTTP_ADDR", ":8080"),
		LedgerGRPCAddr: getEnv("LEDGER_GRPC_ADDR", "localhost:9090"),
	}

	timeout, err := time.ParseDuration(getEnv("LEDGER_TIMEOUT", "5s"))
	if err != nil || timeout <= 0 {
		return Config{}, fmt.Errorf("LEDGER_TIMEOUT must be a positive duration, got %q", getEnv("LEDGER_TIMEOUT", "5s"))
	}
	cfg.LedgerTimeout = timeout

	if err := cfg.LogLevel.UnmarshalText([]byte(getEnv("LOG_LEVEL", "info"))); err != nil {
		return Config{}, fmt.Errorf("parse LOG_LEVEL: %w", err)
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
