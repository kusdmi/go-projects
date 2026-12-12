package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"
)

// minSecretLength — для HS256 секрет короче 32 байт легко подобрать.
const minSecretLength = 32

type Config struct {
	GRPCAddr    string
	LogLevel    slog.Level
	PostgresDSN string
	JWTSecret   []byte
	JWTTTL      time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		GRPCAddr:    getEnv("AUTH_GRPC_ADDR", ":9091"),
		PostgresDSN: os.Getenv("POSTGRES_DSN"),
		JWTSecret:   []byte(os.Getenv("JWT_SECRET")),
	}
	if cfg.PostgresDSN == "" {
		return Config{}, errors.New("POSTGRES_DSN is required")
	}
	if len(cfg.JWTSecret) < minSecretLength {
		return Config{}, fmt.Errorf("JWT_SECRET must be at least %d bytes", minSecretLength)
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(getEnv("LOG_LEVEL", "info"))); err != nil {
		return Config{}, fmt.Errorf("parse LOG_LEVEL: %w", err)
	}

	ttl, err := time.ParseDuration(getEnv("JWT_TTL", "24h"))
	if err != nil || ttl <= 0 {
		return Config{}, fmt.Errorf("JWT_TTL must be a positive duration, got %q", getEnv("JWT_TTL", "24h"))
	}
	cfg.JWTTTL = ttl

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
