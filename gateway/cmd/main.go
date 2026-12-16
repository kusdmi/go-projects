package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"example.com/finance/gateway/internal/client"
	"example.com/finance/gateway/internal/config"
	"example.com/finance/gateway/internal/handler"
)

func main() {
	if err := run(); err != nil {
		slog.Error("gateway stopped with error", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel})))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	client.ConfigureDNS()
	ledger, err := client.NewLedger(cfg.LedgerGRPCAddr, cfg.LedgerTimeout)
	if err != nil {
		return err
	}
	defer ledger.Close()

	auth, err := client.NewAuth(cfg.AuthGRPCAddr, cfg.AuthTimeout)
	if err != nil {
		return err
	}
	defer auth.Close()

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler.NewRouter(ledger, auth, cfg.JWTSecret),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("gateway started", "addr", cfg.HTTPAddr, "ledger", cfg.LedgerGRPCAddr, "auth", cfg.AuthGRPCAddr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		slog.Info("shutting down gateway")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
