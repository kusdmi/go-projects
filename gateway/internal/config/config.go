package config

import (
	"fmt"
	"log/slog"
	"os"
	"time"
)

// minSecretLength — для HS256 секрет короче 32 байт легко подобрать.
const minSecretLength = 32

type Config struct {
	HTTPAddr       string
	LedgerGRPCAddr string
	LedgerTimeout  time.Duration
	AuthGRPCAddr   string
	AuthTimeout    time.Duration
	JWTSecret      []byte
	LogLevel       slog.Level
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:       getEnv("HTTP_ADDR", ":8080"),
		LedgerGRPCAddr: getEnv("LEDGER_GRPC_ADDR", "localhost:9090"),
		AuthGRPCAddr:   getEnv("AUTH_GRPC_ADDR", "localhost:9091"),
		JWTSecret:      []byte(os.Getenv("JWT_SECRET")),
	}
	if len(cfg.JWTSecret) < minSecretLength {
		return Config{}, fmt.Errorf("JWT_SECRET must be at least %d bytes", minSecretLength)
	}

	var err error
	if cfg.LedgerTimeout, err = positiveDuration("LEDGER_TIMEOUT", "5s"); err != nil {
		return Config{}, err
	}
	if cfg.AuthTimeout, err = positiveDuration("AUTH_TIMEOUT", "5s"); err != nil {
		return Config{}, err
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(getEnv("LOG_LEVEL", "info"))); err != nil {
		return Config{}, fmt.Errorf("parse LOG_LEVEL: %w", err)
	}
	return cfg, nil
}

func positiveDuration(key, fallback string) (time.Duration, error) {
	value := getEnv(key, fallback)
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration, got %q", key, value)
	}
	return d, nil
}

func getEnv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}
