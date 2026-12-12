package config

import (
	"fmt"
	"log/slog"
	"os"
)

type Config struct {
	HTTPAddr       string
	LedgerGRPCAddr string
	LogLevel       slog.Level
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:       getEnv("HTTP_ADDR", ":8080"),
		LedgerGRPCAddr: getEnv("LEDGER_GRPC_ADDR", "localhost:9090"),
	}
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
